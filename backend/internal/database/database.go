package database

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"

	"github.com/distributed-sql/db/internal/crdt"
	_ "modernc.org/sqlite"
)

type Database struct {
	db     *sql.DB
	nodeID string
	mu     sync.RWMutex
}

func NewDatabase(path, nodeID string) (*Database, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}

	d := &Database{
		db:     db,
		nodeID: nodeID,
	}

	if err := d.initSchema(); err != nil {
		return nil, err
	}

	return d, nil
}

func (d *Database) initSchema() error {
	schemas := []string{
		`CREATE TABLE IF NOT EXISTS _crdt_rows (
			row_id TEXT PRIMARY KEY,
			table_name TEXT NOT NULL,
			versions TEXT NOT NULL,
			last_merge INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS _change_log (
			id TEXT PRIMARY KEY,
			node_id TEXT NOT NULL,
			table_name TEXT NOT NULL,
			row_id TEXT NOT NULL,
			operation TEXT NOT NULL,
			values TEXT NOT NULL,
			timestamp INTEGER NOT NULL,
			deleted INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS _table_schema (
			table_name TEXT PRIMARY KEY,
			columns TEXT NOT NULL,
			pk_field TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_change_log_ts ON _change_log(timestamp)`,
		`CREATE INDEX IF NOT EXISTS idx_crdt_table ON _crdt_rows(table_name)`,
	}

	for _, s := range schemas {
		if _, err := d.db.Exec(s); err != nil {
			return err
		}
	}

	return nil
}

func (d *Database) CreateTable(tableName string, columns map[string]string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	colDefs := ""
	pkField := ""
	i := 0
	for name, typ := range columns {
		if i > 0 {
			colDefs += ", "
		}
		colDefs += fmt.Sprintf("%s %s", name, typ)
		if strings.Contains(strings.ToUpper(typ), "PRIMARY KEY") {
			pkField = name
		}
		i++
	}

	if pkField == "" && len(columns) > 0 {
		for name := range columns {
			pkField = name
			break
		}
	}

	createSQL := fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (%s)", tableName, colDefs)
	if _, err := d.db.Exec(createSQL); err != nil {
		return err
	}

	columnsJSON, _ := json.Marshal(columns)
	_, err := d.db.Exec(`INSERT OR REPLACE INTO _table_schema (table_name, columns, pk_field) VALUES (?, ?, ?)`,
		tableName, string(columnsJSON), pkField)
	return err
}

func (d *Database) GetTableSchema(tableName string) (map[string]string, error) {
	var columnsJSON string
	err := d.db.QueryRow(`SELECT columns FROM _table_schema WHERE table_name = ?`, tableName).Scan(&columnsJSON)
	if err != nil {
		return nil, err
	}

	var columns map[string]string
	if err := json.Unmarshal([]byte(columnsJSON), &columns); err != nil {
		return nil, err
	}
	return columns, nil
}

func (d *Database) GetTablePK(tableName string) (string, error) {
	var pkField string
	err := d.db.QueryRow(`SELECT pk_field FROM _table_schema WHERE table_name = ?`, tableName).Scan(&pkField)
	if err != nil {
		return "", err
	}
	return pkField, nil
}

func (d *Database) Insert(tableName string, values map[string]interface{}, pkField string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	pkValue := values[pkField]
	rowID := crdt.GenerateRowID(tableName, pkValue)

	var existingVersions string
	err := d.db.QueryRow(`SELECT versions FROM _crdt_rows WHERE row_id = ?`, rowID).Scan(&existingVersions)

	var row *crdt.CRDTRow
	if err == sql.ErrNoRows {
		row = crdt.NewCRDTRow(tableName, rowID)
	} else if err != nil {
		return err
	} else {
		if err := json.Unmarshal([]byte(existingVersions), &row); err != nil {
			return err
		}
	}

	row.AddVersion(d.nodeID, values, false)
	versionsJSON, _ := json.Marshal(row)

	tx, err := d.db.Begin()
	if err != nil {
		return err
	}

	_, err = tx.Exec(`INSERT OR REPLACE INTO _crdt_rows (row_id, table_name, versions, last_merge) VALUES (?, ?, ?, ?)`,
		rowID, tableName, string(versionsJSON), row.LastMerge)
	if err != nil {
		tx.Rollback()
		return err
	}

	resolved, deleted := row.Resolve()
	if !deleted {
		placeholders := ""
		colNames := ""
		var vals []interface{}
		i := 0
		for k, v := range resolved {
			if i > 0 {
				colNames += ", "
				placeholders += ", "
			}
			colNames += k
			placeholders += "?"
			vals = append(vals, v)
			i++
		}
		upsertSQL := fmt.Sprintf("INSERT OR REPLACE INTO %s (%s) VALUES (%s)", tableName, colNames, placeholders)
		_, err = tx.Exec(upsertSQL, vals...)
		if err != nil {
			tx.Rollback()
			return err
		}
	} else {
		_, err = tx.Exec(fmt.Sprintf("DELETE FROM %s WHERE %s = ?", tableName, pkField), pkValue)
		if err != nil {
			tx.Rollback()
			return err
		}
	}

	changeLog := crdt.ChangeLog{
		ID:        rowID + "-" + d.nodeID,
		NodeID:    d.nodeID,
		Table:     tableName,
		RowID:     rowID,
		Operation: "INSERT",
		Values:    values,
		Timestamp: row.Versions[len(row.Versions)-1].Timestamp,
		Deleted:   false,
	}
	changeLogJSON, _ := json.Marshal(changeLog.Values)
	_, err = tx.Exec(`INSERT INTO _change_log (id, node_id, table_name, row_id, operation, values, timestamp, deleted) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		changeLog.ID, changeLog.NodeID, changeLog.Table, changeLog.RowID,
		changeLog.Operation, string(changeLogJSON), changeLog.Timestamp, 0)
	if err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}

func (d *Database) Update(tableName string, values map[string]interface{}, pkField string, pkValue interface{}) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	rowID := crdt.GenerateRowID(tableName, pkValue)

	var existingVersions string
	err := d.db.QueryRow(`SELECT versions FROM _crdt_rows WHERE row_id = ?`, rowID).Scan(&existingVersions)
	if err != nil {
		return err
	}

	var row *crdt.CRDTRow
	if err := json.Unmarshal([]byte(existingVersions), &row); err != nil {
		return err
	}

	row.AddVersion(d.nodeID, values, false)
	versionsJSON, _ := json.Marshal(row)

	tx, err := d.db.Begin()
	if err != nil {
		return err
	}

	_, err = tx.Exec(`UPDATE _crdt_rows SET versions = ?, last_merge = ? WHERE row_id = ?`,
		string(versionsJSON), row.LastMerge, rowID)
	if err != nil {
		tx.Rollback()
		return err
	}

	resolved, _ := row.Resolve()
	setClause := ""
	var vals []interface{}
	i := 0
	for k, v := range resolved {
		if i > 0 {
			setClause += ", "
		}
		setClause += fmt.Sprintf("%s = ?", k)
		vals = append(vals, v)
		i++
	}
	vals = append(vals, pkValue)
	updateSQL := fmt.Sprintf("UPDATE %s SET %s WHERE %s = ?", tableName, setClause, pkField)
	_, err = tx.Exec(updateSQL, vals...)
	if err != nil {
		tx.Rollback()
		return err
	}

	changeLog := crdt.ChangeLog{
		ID:        rowID + "-" + d.nodeID + "-u",
		NodeID:    d.nodeID,
		Table:     tableName,
		RowID:     rowID,
		Operation: "UPDATE",
		Values:    values,
		Timestamp: row.Versions[len(row.Versions)-1].Timestamp,
		Deleted:   false,
	}
	changeLogJSON, _ := json.Marshal(changeLog.Values)
	_, err = tx.Exec(`INSERT INTO _change_log (id, node_id, table_name, row_id, operation, values, timestamp, deleted) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		changeLog.ID, changeLog.NodeID, changeLog.Table, changeLog.RowID,
		changeLog.Operation, string(changeLogJSON), changeLog.Timestamp, 0)
	if err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}

func (d *Database) Delete(tableName string, pkField string, pkValue interface{}) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	rowID := crdt.GenerateRowID(tableName, pkValue)

	var existingVersions string
	err := d.db.QueryRow(`SELECT versions FROM _crdt_rows WHERE row_id = ?`, rowID).Scan(&existingVersions)
	if err != nil {
		return err
	}

	var row *crdt.CRDTRow
	if err := json.Unmarshal([]byte(existingVersions), &row); err != nil {
		return err
	}

	row.AddVersion(d.nodeID, map[string]interface{}{pkField: pkValue}, true)
	versionsJSON, _ := json.Marshal(row)

	tx, err := d.db.Begin()
	if err != nil {
		return err
	}

	_, err = tx.Exec(`UPDATE _crdt_rows SET versions = ?, last_merge = ? WHERE row_id = ?`,
		string(versionsJSON), row.LastMerge, rowID)
	if err != nil {
		tx.Rollback()
		return err
	}

	_, err = tx.Exec(fmt.Sprintf("DELETE FROM %s WHERE %s = ?", tableName, pkField), pkValue)
	if err != nil {
		tx.Rollback()
		return err
	}

	changeLog := crdt.ChangeLog{
		ID:        rowID + "-" + d.nodeID + "-d",
		NodeID:    d.nodeID,
		Table:     tableName,
		RowID:     rowID,
		Operation: "DELETE",
		Values:    map[string]interface{}{pkField: pkValue},
		Timestamp: row.Versions[len(row.Versions)-1].Timestamp,
		Deleted:   true,
	}
	changeLogJSON, _ := json.Marshal(changeLog.Values)
	_, err = tx.Exec(`INSERT INTO _change_log (id, node_id, table_name, row_id, operation, values, timestamp, deleted) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		changeLog.ID, changeLog.NodeID, changeLog.Table, changeLog.RowID,
		changeLog.Operation, string(changeLogJSON), changeLog.Timestamp, 1)
	if err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}

func (d *Database) Query(query string, args ...interface{}) ([]map[string]interface{}, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	var result []map[string]interface{}
	for rows.Next() {
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range columns {
			valuePtrs[i] = &values[i]
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, err
		}

		row := make(map[string]interface{})
		for i, col := range columns {
			row[col] = values[i]
		}
		result = append(result, row)
	}

	return result, nil
}

func (d *Database) Exec(query string, args ...interface{}) (sql.Result, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.db.Exec(query, args...)
}

func (d *Database) GetCRDTRow(rowID string) (*crdt.CRDTRow, error) {
	var versionsJSON string
	err := d.db.QueryRow(`SELECT versions FROM _crdt_rows WHERE row_id = ?`, rowID).Scan(&versionsJSON)
	if err != nil {
		return nil, err
	}

	var row crdt.CRDTRow
	if err := json.Unmarshal([]byte(versionsJSON), &row); err != nil {
		return nil, err
	}
	return &row, nil
}

func (d *Database) GetAllCRDTRows(tableName string) ([]*crdt.CRDTRow, error) {
	rows, err := d.db.Query(`SELECT versions FROM _crdt_rows WHERE table_name = ?`, tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []*crdt.CRDTRow
	for rows.Next() {
		var versionsJSON string
		if err := rows.Scan(&versionsJSON); err != nil {
			return nil, err
		}

		var row crdt.CRDTRow
		if err := json.Unmarshal([]byte(versionsJSON), &row); err != nil {
			return nil, err
		}
		result = append(result, &row)
	}
	return result, nil
}

func (d *Database) GetChangeLogs(since int64) ([]crdt.ChangeLog, error) {
	rows, err := d.db.Query(`SELECT id, node_id, table_name, row_id, operation, values, timestamp, deleted FROM _change_log WHERE timestamp > ? ORDER BY timestamp`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []crdt.ChangeLog
	for rows.Next() {
		var cl crdt.ChangeLog
		var valuesJSON string
		var deleted int
		if err := rows.Scan(&cl.ID, &cl.NodeID, &cl.Table, &cl.RowID, &cl.Operation, &valuesJSON, &cl.Timestamp, &deleted); err != nil {
			return nil, err
		}
		cl.Deleted = deleted == 1
		json.Unmarshal([]byte(valuesJSON), &cl.Values)
		result = append(result, cl)
	}
	return result, nil
}

func (d *Database) ApplyChangeLog(cl crdt.ChangeLog) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	var existingVersions string
	err := d.db.QueryRow(`SELECT versions FROM _crdt_rows WHERE row_id = ?`, cl.RowID).Scan(&existingVersions)

	var row *crdt.CRDTRow
	if err == sql.ErrNoRows {
		row = crdt.NewCRDTRow(cl.Table, cl.RowID)
	} else if err != nil {
		return err
	} else {
		if err := json.Unmarshal([]byte(existingVersions), &row); err != nil {
			return err
		}
	}

	row.Versions = append(row.Versions, crdt.RowVersion{
		NodeID:    cl.NodeID,
		Timestamp: cl.Timestamp,
		Values:    cl.Values,
		Deleted:   cl.Deleted,
	})

	versionsJSON, _ := json.Marshal(row)
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}

	_, err = tx.Exec(`INSERT OR REPLACE INTO _crdt_rows (row_id, table_name, versions, last_merge) VALUES (?, ?, ?, ?)`,
		cl.RowID, cl.Table, string(versionsJSON), row.LastMerge)
	if err != nil {
		tx.Rollback()
		return err
	}

	resolved, deleted := row.Resolve()
	pkField, err := d.GetTablePK(cl.Table)
	if err != nil {
		tx.Rollback()
		return err
	}
	if pkField == "" {
		schema, err := d.GetTableSchema(cl.Table)
		if err != nil {
			tx.Rollback()
			return err
		}
		for k := range schema {
			pkField = k
			break
		}
	}
	pkValue := resolved[pkField]

	if !deleted {
		var rowExists bool
		err = tx.QueryRow(fmt.Sprintf("SELECT EXISTS(SELECT 1 FROM %s WHERE %s = ?)", cl.Table, pkField), pkValue).Scan(&rowExists)
		if err != nil {
			tx.Rollback()
			return err
		}

		if rowExists {
			setClause := ""
			var vals []interface{}
			i := 0
			for k, v := range resolved {
				if k == pkField {
					continue
				}
				if i > 0 {
					setClause += ", "
				}
				setClause += fmt.Sprintf("%s = ?", k)
				vals = append(vals, v)
				i++
			}
			vals = append(vals, pkValue)
			updateSQL := fmt.Sprintf("UPDATE %s SET %s WHERE %s = ?", cl.Table, setClause, pkField)
			_, err = tx.Exec(updateSQL, vals...)
		} else {
			schema, err := d.GetTableSchema(cl.Table)
			if err != nil {
				tx.Rollback()
				return err
			}

			colNames := ""
			placeholders := ""
			var vals []interface{}
			i := 0
			for col := range schema {
				if i > 0 {
					colNames += ", "
					placeholders += ", "
				}
				colNames += col
				placeholders += "?"
				if val, ok := resolved[col]; ok {
					vals = append(vals, val)
				} else {
					vals = append(vals, nil)
				}
				i++
			}
			insertSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", cl.Table, colNames, placeholders)
			_, err = tx.Exec(insertSQL, vals...)
		}
	} else {
		_, err = tx.Exec(fmt.Sprintf("DELETE FROM %s WHERE %s = ?", cl.Table, pkField), pkValue)
	}
	if err != nil {
		tx.Rollback()
		return err
	}

	changeLogJSON, _ := json.Marshal(cl.Values)
	_, err = tx.Exec(`INSERT OR IGNORE INTO _change_log (id, node_id, table_name, row_id, operation, values, timestamp, deleted) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		cl.ID, cl.NodeID, cl.Table, cl.RowID, cl.Operation, string(changeLogJSON), cl.Timestamp, 0)
	if err != nil {
		tx.Rollback()
		return err
	}

	log.Printf("Applied change log: %s %s from node %s", cl.Operation, cl.RowID, cl.NodeID)
	return tx.Commit()
}

func (d *Database) GetNodeID() string {
	return d.nodeID
}

func (d *Database) Close() error {
	return d.db.Close()
}
