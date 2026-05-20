package merkle

import (
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/distributed-sql/db/internal/database"
)

const (
	DefaultShardSize = 100
	DefaultUpdateInterval = 5 * time.Minute
)

type TableMerkleInfo struct {
	TableName   string     `json:"table_name"`
	RootHash    string     `json:"root_hash"`
	ShardCount  int        `json:"shard_count"`
	ShardHashes []string   `json:"shard_hashes"`
	UpdatedAt   int64      `json:"updated_at"`
}

type ShardData struct {
	ShardIndex int                      `json:"shard_index"`
	Rows       []map[string]interface{} `json:"rows"`
	Hash       string                   `json:"hash"`
}

type MerkleManager struct {
	db             *database.Database
	shardSize      int
	updateInterval time.Duration
	tableInfo      map[string]*TableMerkleInfo
	mu             sync.RWMutex
	stopChan       chan struct{}
}

func NewMerkleManager(db *database.Database) *MerkleManager {
	return &MerkleManager{
		db:             db,
		shardSize:      DefaultShardSize,
		updateInterval: DefaultUpdateInterval,
		tableInfo:      make(map[string]*TableMerkleInfo),
		stopChan:       make(chan struct{}),
	}
}

func (m *MerkleManager) SetShardSize(size int) {
	if size > 0 {
		m.shardSize = size
	}
}

func (m *MerkleManager) SetUpdateInterval(interval time.Duration) {
	if interval > 0 {
		m.updateInterval = interval
	}
}

func (m *MerkleManager) Start() {
	go func() {
		ticker := time.NewTicker(m.updateInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				m.UpdateAllTables()
			case <-m.stopChan:
				return
			}
		}
	}()
}

func (m *MerkleManager) Stop() {
	close(m.stopChan)
}

func (m *MerkleManager) UpdateAllTables() {
	tables, err := m.listTables()
	if err != nil {
		return
	}

	for _, table := range tables {
		m.UpdateTable(table)
	}
}

func (m *MerkleManager) UpdateTable(tableName string) error {
	info, err := m.ComputeTableMerkle(tableName)
	if err != nil {
		return err
	}

	m.mu.Lock()
	m.tableInfo[tableName] = info
	m.mu.Unlock()

	return nil
}

func (m *MerkleManager) ComputeTableMerkle(tableName string) (*TableMerkleInfo, error) {
	shardDataList, err := m.GetTableShards(tableName)
	if err != nil {
		return nil, err
	}

	shardHashes := make([]string, len(shardDataList))
	for i, shard := range shardDataList {
		shardHashes[i] = shard.Hash
	}

	tree := NewMerkleTree(shardHashes)

	return &TableMerkleInfo{
		TableName:   tableName,
		RootHash:    tree.RootHash(),
		ShardCount:  len(shardHashes),
		ShardHashes: shardHashes,
		UpdatedAt:   time.Now().UnixNano(),
	}, nil
}

func (m *MerkleManager) GetTableShards(tableName string) ([]ShardData, error) {
	data, err := m.db.Query(fmt.Sprintf("SELECT * FROM %s ORDER BY rowid", tableName))
	if err != nil {
		return nil, err
	}

	if len(data) == 0 {
		return []ShardData{}, nil
	}

	var shards []ShardData
	for i := 0; i < len(data); i += m.shardSize {
		end := i + m.shardSize
		if end > len(data) {
			end = len(data)
		}

		shardRows := data[i:end]
		sortedRows := sortRows(shardRows)

		shardData, _ := json.Marshal(sortedRows)
		shardHash := hashData(string(shardData))

		shards = append(shards, ShardData{
			ShardIndex: i / m.shardSize,
			Rows:       shardRows,
			Hash:       shardHash,
		})
	}

	return shards, nil
}

func sortRows(rows []map[string]interface{}) []map[string]interface{} {
	if len(rows) == 0 {
		return rows
	}

	var firstKey string
	for k := range rows[0] {
		firstKey = k
		break
	}

	sort.Slice(rows, func(i, j int) bool {
		return fmt.Sprintf("%v", rows[i][firstKey]) < fmt.Sprintf("%v", rows[j][firstKey])
	})

	return rows
}

func (m *MerkleManager) GetTableMerkleInfo(tableName string) (*TableMerkleInfo, error) {
	m.mu.RLock()
	info, exists := m.tableInfo[tableName]
	m.mu.RUnlock()

	if exists {
		return info, nil
	}

	return m.ComputeTableMerkle(tableName)
}

func (m *MerkleManager) GetAllTableMerkleInfo() (map[string]*TableMerkleInfo, error) {
	tables, err := m.listTables()
	if err != nil {
		return nil, err
	}

	result := make(map[string]*TableMerkleInfo)
	for _, table := range tables {
		info, err := m.GetTableMerkleInfo(table)
		if err != nil {
			continue
		}
		result[table] = info
	}

	return result, nil
}

func (m *MerkleManager) GetShard(tableName string, shardIndex int) (*ShardData, error) {
	shards, err := m.GetTableShards(tableName)
	if err != nil {
		return nil, err
	}

	if shardIndex < 0 || shardIndex >= len(shards) {
		return nil, fmt.Errorf("shard index out of bounds")
	}

	return &shards[shardIndex], nil
}

func (m *MerkleManager) GetRootHash(tableName string) (string, error) {
	info, err := m.GetTableMerkleInfo(tableName)
	if err != nil {
		return "", err
	}
	return info.RootHash, nil
}

func (m *MerkleManager) FindDiffShards(localInfo, remoteInfo *TableMerkleInfo) []int {
	if localInfo == nil || remoteInfo == nil {
		return nil
	}

	if localInfo.RootHash == remoteInfo.RootHash {
		return nil
	}

	minShards := localInfo.ShardCount
	if remoteInfo.ShardCount < minShards {
		minShards = remoteInfo.ShardCount
	}

	var diffs []int
	for i := 0; i < minShards; i++ {
		if localInfo.ShardHashes[i] != remoteInfo.ShardHashes[i] {
			diffs = append(diffs, i)
		}
	}

	if localInfo.ShardCount != remoteInfo.ShardCount {
		for i := minShards; i < localInfo.ShardCount; i++ {
			diffs = append(diffs, i)
		}
		for i := minShards; i < remoteInfo.ShardCount; i++ {
			diffs = append(diffs, i)
		}
	}

	return diffs
}

func (m *MerkleManager) VerifyTable(tableName string, expectedRootHash string) (bool, []int, error) {
	info, err := m.ComputeTableMerkle(tableName)
	if err != nil {
		return false, nil, err
	}

	if info.RootHash == expectedRootHash {
		return true, nil, nil
	}

	localShards, err := m.GetTableShards(tableName)
	if err != nil {
		return false, nil, err
	}

	localHashes := make([]string, len(localShards))
	for i, s := range localShards {
		localHashes[i] = s.Hash
	}

	tree := NewMerkleTree(localHashes)

	var diffs []int
	for i, shard := range localShards {
		if i < len(info.ShardHashes) && shard.Hash != info.ShardHashes[i] {
			diffs = append(diffs, i)
		}
	}

	_ = tree
	return false, diffs, nil
}

func (m *MerkleManager) listTables() ([]string, error) {
	results, err := m.db.Query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE '_%'")
	if err != nil {
		return nil, err
	}

	tables := make([]string, 0, len(results))
	for _, row := range results {
		if name, ok := row["name"].(string); ok {
			tables = append(tables, name)
		}
	}
	return tables, nil
}

func (m *MerkleManager) GetShardSize() int {
	return m.shardSize
}
