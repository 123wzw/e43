<template>
  <div class="sync-status-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span><el-icon><Connection /></el-icon> 同步状态</span>
          <div>
            <el-button @click="refreshStatus" :loading="loading">
              <el-icon><Refresh /></el-icon> 刷新
            </el-button>
            <el-button 
              type="primary" 
              @click="handleSync" 
              :loading="syncing"
              :disabled="!store.online || store.pendingChanges.length === 0"
            >
              <el-icon><Upload /></el-icon> 同步所有更改
            </el-button>
          </div>
        </div>
      </template>

      <el-row :gutter="24">
        <el-col :span="8">
          <el-card class="status-card" shadow="hover">
            <div class="status-item">
              <div class="status-label">连接状态</div>
              <div class="status-value">
                <el-tag :type="store.online ? 'success' : 'danger'" size="large">
                  {{ store.online ? '已连接' : '已断开' }}
                </el-tag>
              </div>
            </div>
          </el-card>
        </el-col>
        <el-col :span="8">
          <el-card class="status-card" shadow="hover">
            <div class="status-item">
              <div class="status-label">待同步更改</div>
              <div class="status-value">
                <el-tag :type="store.pendingChanges.length > 0 ? 'warning' : 'success'" size="large">
                  {{ store.pendingChanges.length }} 条
                </el-tag>
              </div>
            </div>
          </el-card>
        </el-col>
        <el-col :span="8">
          <el-card class="status-card" shadow="hover">
            <div class="status-item">
              <div class="status-label">本地缓存</div>
              <div class="status-value">
                <el-tag type="info" size="large">
                  {{ store.offlineStatus.totalRows }} 行数据
                </el-tag>
              </div>
            </div>
          </el-card>
        </el-col>
      </el-row>

      <el-divider />

      <div v-if="store.syncStatus" class="server-status">
        <h4>服务器状态</h4>
        <el-descriptions :column="3" border>
          <el-descriptions-item label="节点 ID">
            {{ store.syncStatus.node_id }}
          </el-descriptions-item>
          <el-descriptions-item label="同步状态">
            <el-tag :type="store.syncStatus.syncing ? 'success' : 'info'">
              {{ store.syncStatus.syncing ? '同步中' : '已停止' }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="总变更数">
            {{ store.syncStatus.total_logs }}
          </el-descriptions-item>
          <el-descriptions-item label="连接节点">
            {{ store.syncStatus.peers?.length || 0 }} 个
          </el-descriptions-item>
        </el-descriptions>
      </div>
    </el-card>

    <el-card>
      <template #header>
        <span><el-icon><Clock /></el-icon> 待同步的更改</span>
      </template>
      
      <el-table 
        :data="store.pendingChanges" 
        border 
        stripe 
        v-loading="loading"
      >
        <el-table-column label="操作" width="100">
          <template #default="scope">
            <el-tag 
              :type="getOperationType(scope.row.operation)" 
              size="small"
            >
              {{ scope.row.operation }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="table" label="表名" width="150" />
        <el-table-column prop="pkValue" label="主键值" width="150">
          <template #default="scope">
            {{ formatValue(scope.row.pkValue) }}
          </template>
        </el-table-column>
        <el-table-column label="数据">
          <template #default="scope">
            <code class="values-preview">{{ formatValues(scope.row.values) }}</code>
          </template>
        </el-table-column>
        <el-table-column label="时间" width="180">
          <template #default="scope">
            {{ formatTime(scope.row.timestamp) }}
          </template>
        </el-table-column>
      </el-table>

      <el-empty v-if="store.pendingChanges.length === 0" description="没有待同步的更改" />
    </el-card>

    <el-card>
      <template #header>
        <span><el-icon><List /></el-icon> 变更日志</span>
      </template>
      
      <el-table 
        :data="store.changeLogs" 
        border 
        stripe 
        v-loading="loading"
        max-height="400"
      >
        <el-table-column label="操作" width="100">
          <template #default="scope">
            <el-tag 
              :type="getOperationType(scope.row.operation)" 
              size="small"
            >
              {{ scope.row.operation }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="table" label="表名" width="150" />
        <el-table-column prop="node_id" label="节点" width="150" />
        <el-table-column label="数据">
          <template #default="scope">
            <code class="values-preview">{{ formatValues(scope.row.values) }}</code>
          </template>
        </el-table-column>
        <el-table-column label="时间" width="180">
          <template #default="scope">
            {{ formatTime(scope.row.timestamp / 1000000) }}
          </template>
        </el-table-column>
      </el-table>

      <el-empty v-if="store.changeLogs.length === 0" description="暂无变更日志" />
    </el-card>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useDatabaseStore } from '../stores/database'
import { ElMessage } from 'element-plus'
import { Connection, Refresh, Upload, Clock, List } from '@element-plus/icons-vue'

const store = useDatabaseStore()
const loading = ref(false)
const syncing = ref(false)

async function refreshStatus() {
  loading.value = true
  try {
    await store.loadPendingChanges()
    if (store.online) {
      await store.loadStatus()
      await store.loadChangeLogs()
    }
  } catch (error) {
    ElMessage.error('刷新失败: ' + error.message)
  } finally {
    loading.value = false
  }
}

async function handleSync() {
  syncing.value = true
  try {
    const result = await store.syncNow()
    ElMessage.success(`同步完成: ${result.synced}/${result.total} 条记录`)
    await refreshStatus()
  } catch (error) {
    ElMessage.error(error.message)
  } finally {
    syncing.value = false
  }
}

function getOperationType(op) {
  switch (op) {
    case 'INSERT': return 'success'
    case 'UPDATE': return 'warning'
    case 'DELETE': return 'danger'
    default: return 'info'
  }
}

function formatValue(val) {
  if (val === null || val === undefined) return ''
  return String(val)
}

function formatValues(values) {
  if (!values) return ''
  try {
    return JSON.stringify(values)
  } catch {
    return String(values)
  }
}

function formatTime(ts) {
  if (!ts) return ''
  return new Date(ts).toLocaleString()
}

onMounted(() => {
  refreshStatus()
})
</script>

<style scoped>
.sync-status-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.status-card {
  text-align: center;
}

.status-item {
  padding: 16px 0;
}

.status-label {
  font-size: 13px;
  color: #909399;
  margin-bottom: 8px;
}

.status-value {
  font-size: 18px;
  font-weight: 500;
}

.server-status {
  margin-top: 16px;
}

.server-status h4 {
  margin-bottom: 12px;
  color: #303133;
}

.values-preview {
  font-family: 'Consolas', monospace;
  font-size: 12px;
  color: #606266;
  word-break: break-all;
}
</style>
