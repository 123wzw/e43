import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { executeSQL, listTables, getTableData, insertRow, updateRow, deleteRow, syncPendingChanges, getStatus, getChangeLog, createTable, getAllMerkleInfo, getMerkleInfo, findDiffShards, updateMerkle, getShard } from '../utils/api'
import { isOnline, getOfflineStatus, getPendingChanges, saveTableRow } from '../utils/offline'
import { TableMerkleManager } from '../utils/merkle'

export const useDatabaseStore = defineStore('database', () => {
  const tables = ref([])
  const currentTable = ref(null)
  const tableData = ref([])
  const queryResults = ref(null)
  const queryError = ref(null)
  const isExecuting = ref(false)
  const online = ref(navigator.onLine)
  const pendingChanges = ref([])
  const syncStatus = ref(null)
  const changeLogs = ref([])
  const syncProgress = ref(null)

  const offlineStatus = ref({
    pendingChanges: 0,
    tables: 0,
    totalRows: 0,
  })

  const merkleInfo = ref({})
  const merkleDiffs = ref({})
  const merkleSyncing = ref(false)
  const merkleManager = new TableMerkleManager(100)

  const hasPendingChanges = computed(() => pendingChanges.value.length > 0)

  async function loadTables() {
    try {
      const result = await listTables()
      tables.value = result.tables || []
    } catch (error) {
      console.error('Failed to load tables:', error)
    }
  }

  async function loadTableData(tableName) {
    try {
      currentTable.value = tableName
      const result = await getTableData(tableName)
      tableData.value = result.data || []
      return result
    } catch (error) {
      console.error('Failed to load table data:', error)
      throw error
    }
  }

  async function runQuery(query) {
    isExecuting.value = true
    queryError.value = null
    queryResults.value = null
    try {
      const result = await executeSQL(query)
      if (result.error) {
        queryError.value = result.error
      } else {
        queryResults.value = result.results || result
      }
      return result
    } catch (error) {
      queryError.value = error.message
      throw error
    } finally {
      isExecuting.value = false
    }
  }

  async function insert(table, values, pkField) {
    const result = await insertRow(table, values, pkField)
    if (currentTable.value === table) {
      await loadTableData(table)
    }
    return result
  }

  async function update(table, values, pkField, pkValue) {
    const result = await updateRow(table, values, pkField, pkValue)
    if (currentTable.value === table) {
      await loadTableData(table)
    }
    return result
  }

  async function remove(table, pkField, pkValue) {
    const result = await deleteRow(table, pkField, pkValue)
    if (currentTable.value === table) {
      await loadTableData(table)
    }
    return result
  }

  async function createNewTable(tableName, columns) {
    const result = await createTable(tableName, columns)
    await loadTables()
    return result
  }

  async function syncNow() {
    if (!online.value) {
      throw new Error('当前离线，无法同步')
    }
    
    syncProgress.value = { current: 0, total: 0 }
    
    const result = await syncPendingChanges((current, total) => {
      syncProgress.value = { current, total }
    })
    
    syncProgress.value = null
    await loadPendingChanges()
    await loadStatus()
    return result
  }

  async function loadPendingChanges() {
    pendingChanges.value = await getPendingChanges()
    offlineStatus.value = await getOfflineStatus()
  }

  async function loadStatus() {
    try {
      if (online.value) {
        syncStatus.value = await getStatus()
      }
    } catch (error) {
      console.error('Failed to load status:', error)
    }
  }

  async function loadChangeLogs() {
    try {
      if (online.value) {
        const result = await getChangeLog()
        changeLogs.value = result.logs || []
      }
    } catch (error) {
      console.error('Failed to load change logs:', error)
    }
  }

  function setOnline(status) {
    online.value = status
  }

  async function loadMerkleInfo() {
    if (!online.value) return
    try {
      merkleInfo.value = await getAllMerkleInfo()
    } catch (error) {
      console.error('Failed to load merkle info:', error)
    }
  }

  async function loadTableMerkleInfo(tableName) {
    if (!online.value) return null
    try {
      const info = await getMerkleInfo(tableName)
      merkleInfo.value[tableName] = info
      return info
    } catch (error) {
      console.error('Failed to load table merkle info:', error)
      return null
    }
  }

  async function verifyTableWithMerkle(tableName) {
    if (!online.value) return { match: false, diffs: [] }
    try {
      const localData = tableData.value
      const localInfo = merkleManager.computeTableMerkle(tableName, localData)
      const remoteInfo = await loadTableMerkleInfo(tableName)
      
      if (!remoteInfo) {
        return { match: false, diffs: [] }
      }

      const diffs = merkleManager.findDiffShards(localInfo, remoteInfo)
      merkleDiffs.value[tableName] = diffs

      return {
        match: diffs.length === 0,
        diffs,
        localInfo,
        remoteInfo
      }
    } catch (error) {
      console.error('Failed to verify table:', error)
      return { match: false, diffs: [] }
    }
  }

  async function syncTableWithMerkle(tableName, onProgress) {
    if (!online.value) return { synced: 0, needFullSync: false }
    merkleSyncing.value = true

    try {
      const localData = tableData.value
      const localInfo = merkleManager.computeTableMerkle(tableName, localData)
      const remoteInfo = await loadTableMerkleInfo(tableName)

      if (!remoteInfo) {
        return { synced: 0, needFullSync: true }
      }

      if (localInfo.rootHash === remoteInfo.rootHash) {
        return { synced: 0, needFullSync: false }
      }

      const diffs = merkleManager.findDiffShards(localInfo, remoteInfo)
      let synced = 0

      for (let i = 0; i < diffs.length; i++) {
        const shardIndex = diffs[i]
        try {
          const shard = await getShard(tableName, shardIndex)
          if (shard && shard.rows) {
            for (const row of shard.rows) {
              await saveTableRow(tableName, `${tableName}-${row.id || row.ID}`, row)
            }
            synced += shard.rows.length
          }
        } catch (error) {
          console.error(`Failed to sync shard ${shardIndex}:`, error)
        }
        if (onProgress) {
          onProgress(i + 1, diffs.length)
        }
      }

      await loadTableData(tableName)
      return { synced, needFullSync: false, diffs }
    } catch (error) {
      console.error('Failed to sync with merkle:', error)
      return { synced: 0, needFullSync: true }
    } finally {
      merkleSyncing.value = false
    }
  }

  async function updateTableMerkle(tableName) {
    if (!online.value) return null
    try {
      const info = await updateMerkle(tableName)
      merkleInfo.value[tableName] = info
      return info
    } catch (error) {
      console.error('Failed to update merkle:', error)
      return null
    }
  }

  async function fullMerkleVerification() {
    if (!online.value) return {}
    const results = {}
    for (const table of tables.value) {
      await loadTableData(table)
      results[table] = await verifyTableWithMerkle(table)
    }
    return results
  }

  return {
    tables,
    currentTable,
    tableData,
    queryResults,
    queryError,
    isExecuting,
    online,
    pendingChanges,
    syncStatus,
    changeLogs,
    offlineStatus,
    syncProgress,
    merkleInfo,
    merkleDiffs,
    merkleSyncing,
    hasPendingChanges,
    loadTables,
    loadTableData,
    runQuery,
    insert,
    update,
    remove,
    createNewTable,
    syncNow,
    loadPendingChanges,
    loadStatus,
    loadChangeLogs,
    setOnline,
    loadMerkleInfo,
    loadTableMerkleInfo,
    verifyTableWithMerkle,
    syncTableWithMerkle,
    updateTableMerkle,
    fullMerkleVerification,
  }
})
