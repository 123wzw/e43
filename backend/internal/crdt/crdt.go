package crdt

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"time"
)

type RowVersion struct {
	NodeID    string                 `json:"node_id"`
	Timestamp int64                  `json:"timestamp"`
	Values    map[string]interface{} `json:"values"`
	Deleted   bool                   `json:"deleted"`
}

type CRDTRow struct {
	RowID     string       `json:"row_id"`
	Table     string       `json:"table"`
	Versions  []RowVersion `json:"versions"`
	LastMerge int64        `json:"last_merge"`
}

func NewCRDTRow(table, rowID string) *CRDTRow {
	return &CRDTRow{
		RowID:    rowID,
		Table:    table,
		Versions: []RowVersion{},
	}
}

func (r *CRDTRow) AddVersion(nodeID string, values map[string]interface{}, deleted bool) {
	version := RowVersion{
		NodeID:    nodeID,
		Timestamp: time.Now().UnixNano(),
		Values:    values,
		Deleted:   deleted,
	}
	r.Versions = append(r.Versions, version)
}

func (r *CRDTRow) Merge(other *CRDTRow) {
	seen := make(map[string]bool)
	for _, v := range r.Versions {
		key := v.NodeID + "-" + string(rune(v.Timestamp))
		seen[key] = true
	}

	for _, v := range other.Versions {
		key := v.NodeID + "-" + string(rune(v.Timestamp))
		if !seen[key] {
			r.Versions = append(r.Versions, v)
		}
	}

	sort.Slice(r.Versions, func(i, j int) bool {
		return r.Versions[i].Timestamp < r.Versions[j].Timestamp
	})

	r.LastMerge = time.Now().UnixNano()
}

func (r *CRDTRow) Resolve() (map[string]interface{}, bool) {
	if len(r.Versions) == 0 {
		return nil, false
	}

	latest := r.Versions[0]
	for _, v := range r.Versions[1:] {
		if v.Timestamp > latest.Timestamp {
			latest = v
		}
	}

	result := make(map[string]interface{})
	fieldTimestamps := make(map[string]int64)

	for _, v := range r.Versions {
		for field, value := range v.Values {
			if ts, ok := fieldTimestamps[field]; !ok || v.Timestamp > ts {
				result[field] = value
				fieldTimestamps[field] = v.Timestamp
			}
		}
	}

	return result, latest.Deleted
}

func (r *CRDTRow) GetConflicts() []string {
	if len(r.Versions) <= 1 {
		return nil
	}

	fieldNodes := make(map[string]map[string]bool)
	for _, v := range r.Versions {
		for field := range v.Values {
			if _, ok := fieldNodes[field]; !ok {
				fieldNodes[field] = make(map[string]bool)
			}
			fieldNodes[field][v.NodeID] = true
		}
	}

	var conflicts []string
	for field, nodes := range fieldNodes {
		if len(nodes) > 1 {
			conflicts = append(conflicts, field)
		}
	}
	return conflicts
}

func GenerateRowID(table string, pk interface{}) string {
	data, _ := json.Marshal(map[string]interface{}{
		"table": table,
		"pk":    pk,
	})
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

type ChangeLog struct {
	ID        string                 `json:"id"`
	NodeID    string                 `json:"node_id"`
	Table     string                 `json:"table"`
	RowID     string                 `json:"row_id"`
	Operation string                 `json:"operation"`
	Values    map[string]interface{} `json:"values"`
	Timestamp int64                  `json:"timestamp"`
	Deleted   bool                   `json:"deleted"`
}
