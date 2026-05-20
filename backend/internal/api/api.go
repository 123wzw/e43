package api

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/distributed-sql/db/internal/crdt"
	"github.com/distributed-sql/db/internal/database"
	"github.com/distributed-sql/db/internal/merkle"
	"github.com/distributed-sql/db/internal/sync"
	"github.com/gorilla/mux"
)

type API struct {
	db         *database.Database
	syncMgr    *sync.SyncManager
	merkleMgr  *merkle.MerkleManager
	router     *mux.Router
}

type SQLRequest struct {
	Query string                 `json:"query"`
	Args  []interface{}          `json:"args,omitempty"`
}

type SQLResponse struct {
	Results  []map[string]interface{} `json:"results,omitempty"`
	Error    string                   `json:"error,omitempty"`
	Affected int64                    `json:"affected,omitempty"`
}

type TableRequest struct {
	TableName string            `json:"table_name"`
	Columns   map[string]string `json:"columns"`
}

type InsertRequest struct {
	Table   string                 `json:"table"`
	Values  map[string]interface{} `json:"values"`
	PKField string                 `json:"pk_field"`
}

type UpdateRequest struct {
	Table   string                 `json:"table"`
	Values  map[string]interface{} `json:"values"`
	PKField string                 `json:"pk_field"`
	PKValue interface{}            `json:"pk_value"`
}

type DeleteRequest struct {
	Table   string      `json:"table"`
	PKField string      `json:"pk_field"`
	PKValue interface{} `json:"pk_value"`
}

func NewAPI(db *database.Database, syncMgr *sync.SyncManager, merkleMgr *merkle.MerkleManager) *API {
	api := &API{
		db:        db,
		syncMgr:   syncMgr,
		merkleMgr: merkleMgr,
		router:    mux.NewRouter(),
	}
	api.setupRoutes()
	return api
}

func (a *API) setupRoutes() {
	a.router.HandleFunc("/api/sql", a.HandleSQL).Methods("POST")
	a.router.HandleFunc("/api/tables", a.HandleCreateTable).Methods("POST")
	a.router.HandleFunc("/api/tables", a.HandleListTables).Methods("GET")
	a.router.HandleFunc("/api/tables/{table}", a.HandleDescribeTable).Methods("GET")
	a.router.HandleFunc("/api/insert", a.HandleInsert).Methods("POST")
	a.router.HandleFunc("/api/update", a.HandleUpdate).Methods("PUT")
	a.router.HandleFunc("/api/delete", a.HandleDelete).Methods("DELETE")
	a.router.HandleFunc("/api/data/{table}", a.HandleGetTableData).Methods("GET")
	a.router.HandleFunc("/api/crdt/{table}/{row_id}", a.HandleGetCRDTRow).Methods("GET")
	a.router.HandleFunc("/api/status", a.HandleStatus).Methods("GET")
	a.router.HandleFunc("/api/sync", a.syncMgr.HandleSyncRequest).Methods("POST")
	a.router.HandleFunc("/api/sync/now", a.HandleForceSync).Methods("POST")
	a.router.HandleFunc("/api/peers", a.HandleAddPeer).Methods("POST")
	a.router.HandleFunc("/api/peers", a.HandleGetPeers).Methods("GET")
	a.router.HandleFunc("/api/changelog", a.HandleGetChangeLog).Methods("GET")

	a.router.HandleFunc("/api/merkle/{table}", a.HandleGetMerkleInfo).Methods("GET")
	a.router.HandleFunc("/api/merkle", a.HandleGetAllMerkleInfo).Methods("GET")
	a.router.HandleFunc("/api/merkle/{table}/shard/{index}", a.HandleGetShard).Methods("GET")
	a.router.HandleFunc("/api/merkle/{table}/diff", a.HandleFindDiffShards).Methods("POST")
	a.router.HandleFunc("/api/merkle/{table}/update", a.HandleUpdateMerkle).Methods("POST")
	a.router.HandleFunc("/api/merkle/verify", a.HandleVerifyData).Methods("POST")
	a.router.HandleFunc("/api/sync/merkle", a.syncMgr.HandleMerkleSyncRequest).Methods("POST")
}

func (a *API) Router() http.Handler {
	return a.router
}

func (a *API) HandleSQL(w http.ResponseWriter, r *http.Request) {
	var req SQLRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	queryUpper := strings.ToUpper(strings.TrimSpace(req.Query))
	if strings.HasPrefix(queryUpper, "SELECT") {
		results, err := a.db.Query(req.Query, req.Args...)
		if err != nil {
			sendError(w, err)
			return
		}
		sendJSON(w, SQLResponse{Results: results})
	} else {
		result, err := a.db.Exec(req.Query, req.Args...)
		if err != nil {
			sendError(w, err)
			return
		}
		affected, _ := result.RowsAffected()
		sendJSON(w, SQLResponse{Affected: affected})
	}
}

func (a *API) HandleCreateTable(w http.ResponseWriter, r *http.Request) {
	var req TableRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := a.db.CreateTable(req.TableName, req.Columns); err != nil {
		sendError(w, err)
		return
	}

	sendJSON(w, map[string]string{"status": "ok", "table": req.TableName})
}

func (a *API) HandleListTables(w http.ResponseWriter, r *http.Request) {
	results, err := a.db.Query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE '_%'")
	if err != nil {
		sendError(w, err)
		return
	}

	tables := make([]string, 0, len(results))
	for _, row := range results {
		if name, ok := row["name"].(string); ok {
			tables = append(tables, name)
		}
	}

	sendJSON(w, map[string]interface{}{"tables": tables})
}

func (a *API) HandleDescribeTable(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	tableName := vars["table"]

	schema, err := a.db.GetTableSchema(tableName)
	if err != nil {
		sendError(w, err)
		return
	}

	sendJSON(w, map[string]interface{}{
		"table":   tableName,
		"columns": schema,
	})
}

func (a *API) HandleInsert(w http.ResponseWriter, r *http.Request) {
	var req InsertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := a.db.Insert(req.Table, req.Values, req.PKField); err != nil {
		sendError(w, err)
		return
	}

	sendJSON(w, map[string]string{"status": "ok"})
}

func (a *API) HandleUpdate(w http.ResponseWriter, r *http.Request) {
	var req UpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := a.db.Update(req.Table, req.Values, req.PKField, req.PKValue); err != nil {
		sendError(w, err)
		return
	}

	sendJSON(w, map[string]string{"status": "ok"})
}

func (a *API) HandleDelete(w http.ResponseWriter, r *http.Request) {
	var req DeleteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := a.db.Delete(req.Table, req.PKField, req.PKValue); err != nil {
		sendError(w, err)
		return
	}

	sendJSON(w, map[string]string{"status": "ok"})
}

func (a *API) HandleGetTableData(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	tableName := vars["table"]

	results, err := a.db.Query("SELECT * FROM " + tableName)
	if err != nil {
		sendError(w, err)
		return
	}

	sendJSON(w, map[string]interface{}{
		"data":  results,
		"count": len(results),
	})
}

func (a *API) HandleGetCRDTRow(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	rowID := vars["row_id"]

	row, err := a.db.GetCRDTRow(rowID)
	if err != nil {
		sendError(w, err)
		return
	}

	conflicts := row.GetConflicts()
	resolved, deleted := row.Resolve()

	sendJSON(w, map[string]interface{}{
		"row":       row,
		"resolved":  resolved,
		"deleted":   deleted,
		"conflicts": conflicts,
		"versions":  len(row.Versions),
	})
}

func (a *API) HandleStatus(w http.ResponseWriter, r *http.Request) {
	status := a.syncMgr.GetStatus()
	sendJSON(w, status)
}

func (a *API) HandleForceSync(w http.ResponseWriter, r *http.Request) {
	if err := a.syncMgr.SyncWithPeers(); err != nil {
		sendError(w, err)
		return
	}
	sendJSON(w, map[string]string{"status": "syncing"})
}

func (a *API) HandleAddPeer(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Peer string `json:"peer"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	a.syncMgr.AddPeer(body.Peer)
	sendJSON(w, map[string]string{"status": "ok", "peer": body.Peer})
}

func (a *API) HandleGetPeers(w http.ResponseWriter, r *http.Request) {
	peers := a.syncMgr.GetPeers()
	sendJSON(w, map[string]interface{}{"peers": peers})
}

func (a *API) HandleGetChangeLog(w http.ResponseWriter, r *http.Request) {
	since := int64(0)
	if sinceStr := r.URL.Query().Get("since"); sinceStr != "" {
		if val, err := parseTimestamp(sinceStr); err == nil {
			since = val
		}
	}

	logs, err := a.db.GetChangeLogs(since)
	if err != nil {
		sendError(w, err)
		return
	}

	sendJSON(w, map[string]interface{}{
		"logs":  logs,
		"count": len(logs),
	})
}

func (a *API) HandleGetMerkleInfo(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	tableName := vars["table"]

	info, err := a.merkleMgr.GetTableMerkleInfo(tableName)
	if err != nil {
		sendError(w, err)
		return
	}

	sendJSON(w, info)
}

func (a *API) HandleGetAllMerkleInfo(w http.ResponseWriter, r *http.Request) {
	info, err := a.merkleMgr.GetAllTableMerkleInfo()
	if err != nil {
		sendError(w, err)
		return
	}

	sendJSON(w, info)
}

func (a *API) HandleGetShard(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	tableName := vars["table"]
	indexStr := vars["index"]

	var shardIndex int
	if _, err := json.Unmarshal([]byte(indexStr), &shardIndex); err != nil {
		http.Error(w, "Invalid shard index", http.StatusBadRequest)
		return
	}

	shard, err := a.merkleMgr.GetShard(tableName, shardIndex)
	if err != nil {
		sendError(w, err)
		return
	}

	sendJSON(w, shard)
}

type DiffRequest struct {
	RemoteRootHash   string   `json:"remote_root_hash"`
	RemoteShardCount int      `json:"remote_shard_count"`
	RemoteShardHashes []string `json:"remote_shard_hashes"`
}

func (a *API) HandleFindDiffShards(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	tableName := vars["table"]

	var req DiffRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	localInfo, err := a.merkleMgr.GetTableMerkleInfo(tableName)
	if err != nil {
		sendError(w, err)
		return
	}

	remoteInfo := &merkle.TableMerkleInfo{
		TableName:   tableName,
		RootHash:    req.RemoteRootHash,
		ShardCount:  req.RemoteShardCount,
		ShardHashes: req.RemoteShardHashes,
	}

	diffShards := a.merkleMgr.FindDiffShards(localInfo, remoteInfo)

	sendJSON(w, map[string]interface{}{
		"diff_shards":  diffShards,
		"local_info":   localInfo,
		"remote_info":  remoteInfo,
		"needs_sync":   len(diffShards) > 0,
	})
}

func (a *API) HandleUpdateMerkle(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	tableName := vars["table"]

	if err := a.merkleMgr.UpdateTable(tableName); err != nil {
		sendError(w, err)
		return
	}

	info, err := a.merkleMgr.GetTableMerkleInfo(tableName)
	if err != nil {
		sendError(w, err)
		return
	}

	sendJSON(w, info)
}

type VerifyRequest struct {
	Table         string `json:"table"`
	ExpectedHash  string `json:"expected_hash"`
}

func (a *API) HandleVerifyData(w http.ResponseWriter, r *http.Request) {
	var req VerifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	match, diffShards, err := a.merkleMgr.VerifyTable(req.Table, req.ExpectedHash)
	if err != nil {
		sendError(w, err)
		return
	}

	sendJSON(w, map[string]interface{}{
		"match":       match,
		"diff_shards": diffShards,
		"table":       req.Table,
	})
}

func sendJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	json.NewEncoder(w).Encode(data)
}

func sendError(w http.ResponseWriter, err error) {
	log.Printf("API Error: %v", err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)
	json.NewEncoder(w).Encode(SQLResponse{Error: err.Error()})
}

func parseTimestamp(s string) (int64, error) {
	var ts int64
	_, err := json.Unmarshal([]byte(s), &ts)
	return ts, err
}
