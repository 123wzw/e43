import { openDB } from 'idb'

const DB_NAME = 'distributed-sql-offline'
const DB_VERSION = 1
const STORE_CHANGES = 'pending_changes'
const STORE_TABLES = 'tables'
const STORE_DATA = 'data'

let db = null

export async function initOfflineStorage() {
  db = await openDB(DB_NAME, DB_VERSION, {
    upgrade(db) {
      if (!db.objectStoreNames.contains(STORE_CHANGES)) {
        const changeStore = db.createObjectStore(STORE_CHANGES, { keyPath: 'id' })
        changeStore.createIndex('timestamp', 'timestamp')
        changeStore.createIndex('synced', 'synced')
      }
      if (!db.objectStoreNames.contains(STORE_TABLES)) {
        db.createObjectStore(STORE_TABLES, { keyPath: 'name' })
      }
      if (!db.objectStoreNames.contains(STORE_DATA)) {
        const dataStore = db.createObjectStore(STORE_DATA, { keyPath: 'row_id' })
        dataStore.createIndex('table', 'table')
      }
    },
  })
}

export function isOnline() {
  return navigator.onLine
}

export async function savePendingChange(operation, table, values, pkField, pkValue) {
  const change = {
    id: `${Date.now()}-${Math.random().toString(36).substr(2, 9)}`,
    operation,
    table,
    values,
    pkField,
    pkValue,
    timestamp: Date.now(),
    synced: false,
  }
  await db.put(STORE_CHANGES, change)
  return change
}

export async function getPendingChanges() {
  return db.getAllFromIndex(STORE_CHANGES, 'synced', false)
}

export async function markChangeSynced(changeId) {
  const change = await db.get(STORE_CHANGES, changeId)
  if (change) {
    change.synced = true
    await db.put(STORE_CHANGES, change)
  }
}

export async function clearSyncedChanges() {
  const tx = db.transaction(STORE_CHANGES, 'readwrite')
  const index = tx.store.index('synced')
  const syncedKeys = await index.getAllKeys(true)
  for (const key of syncedKeys) {
    await tx.store.delete(key)
  }
  await tx.done
}

export async function saveTableSchema(tableName, columns) {
  await db.put(STORE_TABLES, { name: tableName, columns })
}

export async function getTableSchemas() {
  return db.getAll(STORE_TABLES)
}

export async function saveTableRow(tableName, rowId, data) {
  await db.put(STORE_DATA, { row_id: rowId, table: tableName, data, timestamp: Date.now() })
}

export async function getTableData(tableName) {
  const index = db.transaction(STORE_DATA).store.index('table')
  const rows = await index.getAll(tableName)
  return rows.map(r => r.data)
}

export async function deleteTableRow(rowId) {
  await db.delete(STORE_DATA, rowId)
}

export async function getAllData() {
  return db.getAll(STORE_DATA)
}

export async function clearOfflineData() {
  const tx = db.transaction([STORE_CHANGES, STORE_TABLES, STORE_DATA], 'readwrite')
  await tx.objectStore(STORE_CHANGES).clear()
  await tx.objectStore(STORE_TABLES).clear()
  await tx.objectStore(STORE_DATA).clear()
  await tx.done
}

export async function getOfflineStatus() {
  const pendingCount = await db.countFromIndex(STORE_CHANGES, 'synced', false)
  const tables = await getTableSchemas()
  const totalRows = await db.count(STORE_DATA)
  
  return {
    online: isOnline(),
    pendingChanges: pendingCount,
    tables: tables.length,
    totalRows,
  }
}
