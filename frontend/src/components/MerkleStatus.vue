<template>
  <div class="merkle-status">
    <el-card class="merkle-card">
      <template #header>
        <div class="card-header">
          <span>Merkle 数据一致性校验</span>
          <el-button-group>
            <el-button size="small" @click="loadMerkleInfo" :loading="loading">
              <el-icon><Refresh /></el-icon>
              刷新
            </el-button>
            <el-button size="small" type="primary" @click="verifyAll" :loading="verifying">
              <el-icon><Check /></el-icon>
              全部校验
            </el-button>
          </el-button-group>
        </div>
      </template>

      <div v-if="Object.keys(merkleInfo).length === 0" class="empty-state">
        <el-empty description="暂无 Merkle 数据" />
      </div>

      <div v-else class="table-list">
        <div
          v-for="(info, tableName) in merkleInfo"
          :key="tableName"
          class="table-merkle-item"
        >
          <div class="table-header">
            <span class="table-name">{{ tableName }}</span>
            <el-tag
              :type="getTableStatus(tableName)"
              size="small"
            >
              {{ getTableStatusText(tableName) }}
            </el-tag>
          </div>

          <div class="table-details">
            <div class="detail-row">
              <span class="label">根哈希:</span>
              <span class="value hash">{{ info.root_hash || info.rootHash }}</span>
            </div>
            <div class="detail-row">
              <span class="label">分片数:</span>
              <span class="value">{{ info.shard_count || info.shardCount }}</span>
            </div>
            <div class="detail-row">
              <span class="label">更新时间:</span>
              <span class="value">{{ formatTime(info.updated_at || info.updatedAt) }}</span>
            </div>
            <div v-if="merkleDiffs[tableName] && merkleDiffs[tableName].length > 0" class="detail-row">
              <span class="label">不一致分片:</span>
              <span class="value diff">{{ merkleDiffs[tableName].join(', ') }}</span>
            </div>
          </div>

          <div class="table-actions">
            <el-button size="small" @click="verifyTable(tableName)">
              校验一致性
            </el-button>
            <el-button
              size="small"
              type="primary"
              @click="syncTable(tableName)"
              :disabled="!hasDiff(tableName)"
            >
              快速同步
            </el-button>
            <el-button size="small" @click="updateMerkle(tableName)">
              更新哈希
            </el-button>
          </div>

          <el-progress
            v-if="syncProgress[tableName]"
            :percentage="syncProgress[tableName]"
            :status="syncProgress[tableName] === 100 ? 'success' : ''"
            class="sync-progress"
          />
        </div>
      </div>
    </el-card>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useDatabaseStore } from '../stores/database'
import { Refresh, Check } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'

const dbStore = useDatabaseStore()

const loading = ref(false)
const verifying = ref(false)
const merkleInfo = ref({})
const merkleDiffs = ref({})
const syncProgress = ref({})

async function loadMerkleInfo() {
  if (!dbStore.online) {
    ElMessage.warning('离线状态下无法加载 Merkle 信息')
    return
  }
  loading.value = true
  try {
    await dbStore.loadMerkleInfo()
    merkleInfo.value = { ...dbStore.merkleInfo }
    merkleDiffs.value = { ...dbStore.merkleDiffs }
  } finally {
    loading.value = false
  }
}

async function verifyTable(tableName) {
  if (!dbStore.online) {
    ElMessage.warning('离线状态下无法校验')
    return
  }
  try {
    await dbStore.loadTableData(tableName)
    const result = await dbStore.verifyTableWithMerkle(tableName)
    merkleDiffs.value[tableName] = result.diffs
    if (result.match) {
      ElMessage.success(`${tableName} 数据一致`)
    } else {
      ElMessage.warning(`${tableName} 发现 ${result.diffs.length} 个不一致分片`)
    }
  } catch (error) {
    ElMessage.error(`校验失败: ${error.message}`)
  }
}

async function syncTable(tableName) {
  if (!dbStore.online) {
    ElMessage.warning('离线状态下无法同步')
    return
  }
  syncProgress.value[tableName] = 0
  try {
    const result = await dbStore.syncTableWithMerkle(tableName, (current, total) => {
      syncProgress.value[tableName] = Math.round((current / total) * 100)
    })
    if (result.needFullSync) {
      ElMessage.info('需要完全同步，正在重新加载数据...')
      await dbStore.loadTableData(tableName)
    } else {
      ElMessage.success(`同步完成，更新 ${result.synced} 行数据`)
    }
    merkleDiffs.value[tableName] = []
  } catch (error) {
    ElMessage.error(`同步失败: ${error.message}`)
  } finally {
    setTimeout(() => {
      syncProgress.value[tableName] = null
    }, 1000)
  }
}

async function updateMerkle(tableName) {
  if (!dbStore.online) {
    ElMessage.warning('离线状态下无法更新')
    return
  }
  try {
    await dbStore.updateTableMerkle(tableName)
    merkleInfo.value = { ...dbStore.merkleInfo }
    ElMessage.success('Merkle 哈希已更新')
  } catch (error) {
    ElMessage.error(`更新失败: ${error.message}`)
  }
}

async function verifyAll() {
  if (!dbStore.online) {
    ElMessage.warning('离线状态下无法校验')
    return
  }
  verifying.value = true
  try {
    const results = await dbStore.fullMerkleVerification()
    merkleDiffs.value = {}
    for (const [table, result] of Object.entries(results)) {
      merkleDiffs.value[table] = result.diffs || []
    }
    const totalDiffs = Object.values(results).filter(r => !r.match).length
    if (totalDiffs === 0) {
      ElMessage.success('所有表数据一致')
    } else {
      ElMessage.warning(`${totalDiffs} 个表存在不一致`)
    }
  } catch (error) {
    ElMessage.error(`校验失败: ${error.message}`)
  } finally {
    verifying.value = false
  }
}

function getTableStatus(tableName) {
  const diffs = merkleDiffs.value[tableName]
  if (diffs === undefined) return 'info'
  if (diffs.length === 0) return 'success'
  return 'warning'
}

function getTableStatusText(tableName) {
  const diffs = merkleDiffs.value[tableName]
  if (diffs === undefined) return '未校验'
  if (diffs.length === 0) return '一致'
  return `不一致 (${diffs.length}个分片)`
}

function hasDiff(tableName) {
  const diffs = merkleDiffs.value[tableName]
  return diffs && diffs.length > 0
}

function formatTime(timestamp) {
  if (!timestamp) return '-'
  const date = new Date(timestamp / 1000000)
  return date.toLocaleString()
}

onMounted(() => {
  if (dbStore.online) {
    loadMerkleInfo()
  }
})
</script>

<style scoped>
.merkle-status {
  width: 100%;
}

.merkle-card {
  width: 100%;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.empty-state {
  padding: 40px 0;
}

.table-list {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.table-merkle-item {
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 8px;
  padding: 16px;
  background: var(--el-bg-color-page);
}

.table-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 12px;
}

.table-name {
  font-size: 16px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.table-details {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 12px;
}

.detail-row {
  display: flex;
  gap: 8px;
  font-size: 13px;
}

.detail-row .label {
  color: var(--el-text-color-secondary);
  min-width: 80px;
}

.detail-row .value {
  color: var(--el-text-color-primary);
  font-family: monospace;
}

.detail-row .value.hash {
  font-size: 12px;
  color: var(--el-text-color-regular);
}

.detail-row .value.diff {
  color: var(--el-color-warning);
}

.table-actions {
  display: flex;
  gap: 8px;
}

.sync-progress {
  margin-top: 12px;
}
</style>
