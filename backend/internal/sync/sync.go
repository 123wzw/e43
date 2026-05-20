package sync

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/distributed-sql/db/internal/crdt"
	"github.com/distributed-sql/db/internal/database"
	"github.com/distributed-sql/db/internal/merkle"
)

type SyncManager struct {
	db           *database.Database
	merkleMgr    *merkle.MerkleManager
	nodeID       string
	peers        []string
	lastSync     int64
	mu           sync.Mutex
	httpClient   *http.Client
	syncInterval time.Duration
	useMerkle    bool
}

type SyncRequest struct {
	NodeID string             `json:"node_id"`
	Since  int64              `json:"since"`
	Logs   []crdt.ChangeLog   `json:"logs"`
}

type SyncResponse struct {
	Logs   []crdt.ChangeLog `json:"logs"`
	Status string           `json:"status"`
}

type MerkleSyncRequest struct {
	NodeID         string                `json:"node_id"`
	TableMerkleMap map[string]*merkle.TableMerkleInfo `json:"table_merkle_map"`
}

type MerkleSyncResponse struct {
	Status        string                                   `json:"status"`
	DiffTables    map[string][]int                         `json:"diff_tables"`
	NeedFullSync  bool                                     `json:"need_full_sync"`
	ShardDataMap  map[string]map[int]*merkle.ShardData     `json:"shard_data_map"`
}

func NewSyncManager(db *database.Database, nodeID string, peers []string) *SyncManager {
	merkleMgr := merkle.NewMerkleManager(db)
	return &SyncManager{
		db:           db,
		merkleMgr:    merkleMgr,
		nodeID:       nodeID,
		peers:        peers,
		lastSync:     0,
		httpClient:   &http.Client{Timeout: 30 * time.Second},
		syncInterval: 5 * time.Second,
		useMerkle:    true,
	}
}

func (sm *SyncManager) SetMerkleManager(mm *merkle.MerkleManager) {
	sm.merkleMgr = mm
}

func (sm *SyncManager) SetUseMerkle(use bool) {
	sm.useMerkle = use
}

func (sm *SyncManager) Start() {
	go func() {
		ticker := time.NewTicker(sm.syncInterval)
		defer ticker.Stop()

		for range ticker.C {
			if err := sm.SyncWithPeers(); err != nil {
				log.Printf("Sync error: %v", err)
			}
		}
	}()

	if sm.useMerkle {
		go func() {
			merkleTicker := time.NewTicker(merkle.DefaultUpdateInterval)
			defer merkleTicker.Stop()
			for range merkleTicker.C {
				sm.merkleMgr.UpdateAllTables()
			}
		}()
	}
}

func (sm *SyncManager) SyncWithPeers() error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if sm.useMerkle && len(sm.peers) > 0 {
		sm.merkleMgr.UpdateAllTables()
		for _, peer := range sm.peers {
			if err := sm.merkleSyncWithPeer(peer); err != nil {
				log.Printf("Merkle sync with peer %s failed: %v, falling back to full sync", peer, err)
				sm.fullSyncWithPeer(peer)
			}
		}
		return nil
	}

	localLogs, err := sm.db.GetChangeLogs(sm.lastSync)
	if err != nil {
		return fmt.Errorf("get local logs: %w", err)
	}

	for _, peer := range sm.peers {
		if err := sm.syncWithPeer(peer, localLogs); err != nil {
			log.Printf("Failed to sync with peer %s: %v", peer, err)
		}
	}

	if len(localLogs) > 0 {
		sm.lastSync = localLogs[len(localLogs)-1].Timestamp
	}

	return nil
}

func (sm *SyncManager) merkleSyncWithPeer(peer string) error {
	localMerkleMap, err := sm.merkleMgr.GetAllTableMerkleInfo()
	if err != nil {
		return err
	}

	req := MerkleSyncRequest{
		NodeID:         sm.nodeID,
		TableMerkleMap: localMerkleMap,
	}

	reqBody, _ := json.Marshal(req)
	resp, err := sm.httpClient.Post(peer+"/sync/merkle", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := ioutil.ReadAll(resp.Body)
		return fmt.Errorf("peer returned %d: %s", resp.StatusCode, string(body))
	}

	var merkleResp MerkleSyncResponse
	if err := json.NewDecoder(resp.Body).Decode(&merkleResp); err != nil {
		return err
	}

	if merkleResp.NeedFullSync {
		return sm.fullSyncWithPeer(peer)
	}

	sm.applyMerkleSync(merkleResp)
	log.Printf("Merkle sync with %s complete", peer)
	return nil
}

func (sm *SyncManager) applyMerkleSync(resp MerkleSyncResponse) {
	for tableName, shardMap := range resp.ShardDataMap {
		for _, shard := range shardMap {
			for _, row := range shard.Rows {
				sm.applyRow(tableName, row)
			}
		}
	}
}

func (sm *SyncManager) applyRow(tableName string, row map[string]interface{}) {
	pkField, err := sm.db.GetTablePK(tableName)
	if err != nil {
		return
	}

	pkValue, exists := row[pkField]
	if !exists {
		return
	}

	existsCheck, _ := sm.db.Query(fmt.Sprintf("SELECT 1 FROM %s WHERE %s = ?", tableName, pkField), pkValue)

	if len(existsCheck) > 0 {
		updates := make(map[string]interface{})
		for k, v := range row {
			if k != pkField {
				updates[k] = v
			}
		}
		if len(updates) > 0 {
			sm.db.Update(tableName, pkField, pkValue, updates)
		}
	} else {
		sm.db.Insert(tableName, row, pkField)
	}
}

func (sm *SyncManager) fullSyncWithPeer(peer string) error {
	localLogs, err := sm.db.GetChangeLogs(sm.lastSync)
	if err != nil {
		return err
	}

	return sm.syncWithPeer(peer, localLogs)
}

func (sm *SyncManager) syncWithPeer(peer string, localLogs []crdt.ChangeLog) error {
	req := SyncRequest{
		NodeID: sm.nodeID,
		Since:  sm.lastSync,
		Logs:   localLogs,
	}

	reqBody, _ := json.Marshal(req)
	resp, err := sm.httpClient.Post(peer+"/sync", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := ioutil.ReadAll(resp.Body)
		return fmt.Errorf("peer returned %d: %s", resp.StatusCode, string(body))
	}

	var syncResp SyncResponse
	if err := json.NewDecoder(resp.Body).Decode(&syncResp); err != nil {
		return err
	}

	for _, log := range syncResp.Logs {
		if log.NodeID == sm.nodeID {
			continue
		}
		if err := sm.db.ApplyChangeLog(log); err != nil {
			log.Printf("Failed to apply change log %s: %v", log.ID, err)
		}
	}

	if len(syncResp.Logs) > 0 {
		sm.lastSync = syncResp.Logs[len(syncResp.Logs)-1].Timestamp
	}

	log.Printf("Synced with %s: received %d logs", peer, len(syncResp.Logs))
	return nil
}

func (sm *SyncManager) HandleSyncRequest(w http.ResponseWriter, r *http.Request) {
	var req SyncRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	for _, log := range req.Logs {
		if log.NodeID == sm.nodeID {
			continue
		}
		if err := sm.db.ApplyChangeLog(log); err != nil {
			log.Printf("Failed to apply incoming log %s: %v", log.ID, err)
		}
	}

	localLogs, err := sm.db.GetChangeLogs(req.Since)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	resp := SyncResponse{
		Logs:   localLogs,
		Status: "ok",
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (sm *SyncManager) HandleMerkleSyncRequest(w http.ResponseWriter, r *http.Request) {
	var req MerkleSyncRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	localMerkleMap, err := sm.merkleMgr.GetAllTableMerkleInfo()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	resp := MerkleSyncResponse{
		Status:       "ok",
		DiffTables:   make(map[string][]int),
		ShardDataMap: make(map[string]map[int]*merkle.ShardData),
	}

	for tableName, localInfo := range localMerkleMap {
		remoteInfo, exists := req.TableMerkleMap[tableName]
		if !exists {
			resp.DiffTables[tableName] = []int{-1}
			resp.ShardDataMap[tableName] = make(map[int]*merkle.ShardData)
			shards, _ := sm.merkleMgr.GetTableShards(tableName)
			for _, shard := range shards {
				resp.ShardDataMap[tableName][shard.ShardIndex] = &shard
			}
			continue
		}

		diffShards := sm.merkleMgr.FindDiffShards(localInfo, remoteInfo)
		if len(diffShards) > 0 {
			resp.DiffTables[tableName] = diffShards
			resp.ShardDataMap[tableName] = make(map[int]*merkle.ShardData)
			for _, idx := range diffShards {
				shard, err := sm.merkleMgr.GetShard(tableName, idx)
				if err == nil {
					resp.ShardDataMap[tableName][idx] = shard
				}
			}
		}
	}

	for tableName, remoteInfo := range req.TableMerkleMap {
		if _, exists := localMerkleMap[tableName]; !exists {
			resp.NeedFullSync = true
			break
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (sm *SyncManager) AddPeer(peer string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.peers = append(sm.peers, peer)
}

func (sm *SyncManager) GetPeers() []string {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	return sm.peers
}

func (sm *SyncManager) GetStatus() map[string]interface{} {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	logs, _ := sm.db.GetChangeLogs(0)
	merkleInfo, _ := sm.merkleMgr.GetAllTableMerkleInfo()

	return map[string]interface{}{
		"node_id":     sm.nodeID,
		"peers":       sm.peers,
		"last_sync":   sm.lastSync,
		"total_logs":  len(logs),
		"syncing":     true,
		"use_merkle":  sm.useMerkle,
		"merkle_info": merkleInfo,
	}
}
