import axios from 'axios'
import { isOnline, savePendingChange, getPendingChanges, markChangeSynced, saveTableSchema, saveTableRow, deleteTableRow, getTableData as getTableDataOffline, getTableSchemas } from './offline'

const api = axios.create({
  baseURL: '/api',
  timeout: 10000,
})

export async function executeSQL(query, args = []) {
  if (!isOnline()) {
    throw new Error('离线状态下无法执行 SQL 查询')
  }
  const response = await api.post('/sql', { query, args })
  return response.data
}

export async function createTable(tableName, columns) {
  if (!isOnline()) {
    await saveTableSchema(tableName, columns)
    return { status: 'ok', table: tableName, offline: true }
  }
  const response = await api.post('/tables', { table_name: tableName, columns })
  await saveTableSchema(tableName, columns)
  return response.data
}

export async function listTables() {
  if (!isOnline()) {
    const tables = await getTableSchemas()
    return { tables: tables.map(t => t.name) }
  }
  const response = await api.get('/tables')
  return response.data
}

export async function describeTable(tableName) {
  const response = await api.get(`/tables/${tableName}`)
  return response.data
}

export async function insertRow(table, values, pkField) {
  if (!isOnline()) {
    await savePendingChange('INSERT', table, values, pkField, values[pkField])
    return { status: 'ok', offline: true }
  }
  const response = await api.post('/insert', { table, values, pk_field: pkField })
  return response.data
}

export async function updateRow(table, values, pkField, pkValue) {
  if (!isOnline()) {
    await savePendingChange('UPDATE', table, values, pkField, pkValue)
    return { status: 'ok', offline: true }
  }
  const response = await api.put('/update', { table, values, pk_field: pkField, pk_value: pkValue })
  return response.data
}

export async function deleteRow(table, pkField, pkValue) {
  if (!isOnline()) {
    await savePendingChange('DELETE', table, {}, pkField, pkValue)
    return { status: 'ok', offline: true }
  }
  const response = await api.delete('/delete', { data: { table, pk_field: pkField, pk_value: pkValue } })
  return response.data
}

export async function getTableData(tableName) {
  if (!isOnline()) {
    const data = await getTableDataOffline(tableName)
    return { data, count: data.length, offline: true }
  }
  const response = await api.get(`/data/${tableName}`)
  for (const row of response.data.data) {
    const rowId = generateRowId(tableName, row.id || row.ID || row.Id)
    await saveTableRow(tableName, rowId, row)
  }
  return response.data
}



function generateRowId(table, pk) {
  return `${table}-${pk}`
}

export async function getCRDTRow(tableName, rowId) {
  const response = await api.get(`/crdt/${tableName}/${rowId}`)
  return response.data
}

export async function getStatus() {
  const response = await api.get('/status')
  return response.data
}

export async function forceSync() {
  const response = await api.post('/sync/now')
  return response.data
}

export async function addPeer(peer) {
  const response = await api.post('/peers', { peer })
  return response.data
}

export async function getPeers() {
  const response = await api.get('/peers')
  return response.data
}

export async function getChangeLog(since = 0) {
  const response = await api.get(`/changelog?since=${since}`)
  return response.data
}

function sleep(ms) {
  return new Promise(resolve => setTimeout(resolve, ms))
}

export async function syncPendingChanges(onProgress) {
  if (!isOnline()) {
    return { synced: 0, total: 0 }
  }

  const pending = await getPendingChanges()
  let synced = 0
  const batchSize = 5

  for (let i = 0; i < pending.length; i += batchSize) {
    const batch = pending.slice(i, i + batchSize)
    
    for (const change of batch) {
      try {
        if (change.operation === 'INSERT') {
          await api.post('/insert', {
            table: change.table,
            values: change.values,
            pk_field: change.pkField,
          })
        } else if (change.operation === 'UPDATE') {
          await api.put('/update', {
            table: change.table,
            values: change.values,
            pk_field: change.pkField,
            pk_value: change.pkValue,
          })
        } else if (change.operation === 'DELETE') {
          await api.delete('/delete', {
            data: {
              table: change.table,
              pk_field: change.pkField,
              pk_value: change.pkValue,
            },
          })
        }
        await markChangeSynced(change.id)
        synced++
        
        if (onProgress) {
          onProgress(synced, pending.length)
        }
      } catch (error) {
        console.error('Failed to sync change:', change.id, error)
      }
    }
    
    if (i + batchSize < pending.length) {
      await sleep(10)
    }
  }

  return { synced, total: pending.length }
}

export async function getMerkleInfo(tableName) {
  const response = await api.get(`/merkle/${tableName}`)
  return response.data
}

export async function getAllMerkleInfo() {
  const response = await api.get('/merkle')
  return response.data
}

export async function getShard(tableName, shardIndex) {
  const response = await api.get(`/merkle/${tableName}/shard/${shardIndex}`)
  return response.data
}

export async function findDiffShards(tableName, remoteInfo) {
  const response = await api.post(`/merkle/${tableName}/diff`, {
    remote_root_hash: remoteInfo.rootHash,
    remote_shard_count: remoteInfo.shardCount,
    remote_shard_hashes: remoteInfo.shardHashes
  })
  return response.data
}

export async function updateMerkle(tableName) {
  const response = await api.post(`/merkle/${tableName}/update`)
  return response.data
}

export async function verifyTable(tableName, expectedHash) {
  const response = await api.post('/merkle/verify', {
    table: tableName,
    expected_hash: expectedHash
  })
  return response.data
}

export async function merkleSyncWithNode(peerUrl, tableMerkleMap) {
  const response = await axios.post(`${peerUrl}/sync/merkle`, {
    node_id: 'frontend',
    table_merkle_map: tableMerkleMap
  })
  return response.data
}

export default api
