<template>
  <el-container class="app-container">
    <el-header class="header">
      <div class="logo">
        <el-icon :size="24" color="#409EFF"><Database /></el-icon>
        <span class="title">分布式 SQL 数据库</span>
      </div>
      <div class="status-bar">
        <el-tag :type="store.online ? 'success' : 'danger'" size="small">
          <el-icon><Link v-if="store.online" /><Connection v-else /></el-icon>
          {{ store.online ? '在线' : '离线' }}
        </el-tag>
        <el-tag 
          v-if="store.offlineStatus.pendingChanges > 0" 
          type="warning" 
          size="small"
        >
          <el-icon><Clock /></el-icon>
          待同步: {{ store.offlineStatus.pendingChanges }}
        </el-tag>
        <div v-if="store.syncProgress" class="sync-progress">
          <el-progress 
            :percentage="Math.round((store.syncProgress.current / store.syncProgress.total) * 100)" 
            :status="syncing ? 'active' : 'success'"
            :stroke-width="8"
            style="width: 120px;"
          />
          <span class="progress-text">{{ store.syncProgress.current }}/{{ store.syncProgress.total }}</span>
        </div>
        <el-button 
          v-else-if="store.hasPendingChanges && store.online" 
          type="primary" 
          size="small" 
          @click="handleSync"
          :loading="syncing"
        >
          立即同步
        </el-button>
      </div>
    </el-header>

    <el-container>
      <el-aside width="200px" class="sidebar">
        <el-menu
          :default-active="activeMenu"
          router
          class="nav-menu"
        >
          <el-menu-item index="/sql">
            <el-icon><EditPen /></el-icon>
            <span>SQL 控制台</span>
          </el-menu-item>
          <el-menu-item index="/tables">
            <el-icon><Grid /></el-icon>
            <span>数据表</span>
          </el-menu-item>
          <el-menu-item index="/sync">
            <el-icon><Refresh /></el-icon>
            <span>同步状态</span>
          </el-menu-item>
          <el-menu-item index="/merkle">
            <el-icon><Lock /></el-icon>
            <span>Merkle 校验</span>
          </el-menu-item>
        </el-menu>

        <div class="table-list">
          <div class="section-title">数据表</div>
          <el-menu
            :default-active="currentTablePath"
            router
            class="table-menu"
          >
            <el-menu-item 
              v-for="table in store.tables" 
              :key="table" 
              :index="`/table/${table}`"
            >
              <el-icon><Document /></el-icon>
              <span>{{ table }}</span>
            </el-menu-item>
          </el-menu>
        </div>
      </el-aside>

      <el-main class="main-content">
        <router-view />
      </el-main>
    </el-container>
  </el-container>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import { useDatabaseStore } from './stores/database'
import { ElMessage } from 'element-plus'
import { Database, Link, Connection, Clock, EditPen, Grid, Refresh, Document, Lock } from '@element-plus/icons-vue'

const store = useDatabaseStore()
const route = useRoute()
const syncing = ref(false)

const activeMenu = computed(() => route.path)
const currentTablePath = computed(() => {
  if (route.name === 'TableData') {
    return route.path
  }
  return ''
})

async function handleSync() {
  syncing.value = true
  try {
    const result = await store.syncNow()
    ElMessage.success(`同步完成: ${result.synced}/${result.total} 条记录`)
  } catch (error) {
    ElMessage.error(error.message)
  } finally {
    syncing.value = false
  }
}

function handleOnline() {
  store.setOnline(true)
  store.loadStatus()
  if (store.hasPendingChanges) {
    ElMessage.info('网络已恢复，待同步的更改将自动上传')
  }
}

function handleOffline() {
  store.setOnline(false)
  ElMessage.warning('网络已断开，操作将在本地缓存')
}

onMounted(async () => {
  await store.loadTables()
  await store.loadPendingChanges()
  if (store.online) {
    await store.loadStatus()
  }
  window.addEventListener('online', handleOnline)
  window.addEventListener('offline', handleOffline)
})

onUnmounted(() => {
  window.removeEventListener('online', handleOnline)
  window.removeEventListener('offline', handleOffline)
})
</script>

<style>
* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}

body, html, #app {
  height: 100%;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;
}

.app-container {
  height: 100%;
}

.header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  background: #fff;
  border-bottom: 1px solid #e4e7ed;
  padding: 0 24px;
}

.logo {
  display: flex;
  align-items: center;
  gap: 12px;
}

.title {
  font-size: 18px;
  font-weight: 600;
  color: #303133;
}

.status-bar {
  display: flex;
  align-items: center;
  gap: 12px;
}

.sync-progress {
  display: flex;
  align-items: center;
  gap: 8px;
}

.progress-text {
  font-size: 12px;
  color: #606266;
}

.sidebar {
  background: #fff;
  border-right: 1px solid #e4e7ed;
  display: flex;
  flex-direction: column;
}

.nav-menu {
  border-right: none;
}

.table-list {
  flex: 1;
  overflow-y: auto;
  padding-top: 16px;
  border-top: 1px solid #e4e7ed;
}

.section-title {
  padding: 0 20px 8px;
  font-size: 12px;
  color: #909399;
  text-transform: uppercase;
}

.table-menu {
  border-right: none;
}

.main-content {
  background: #f5f7fa;
  padding: 24px;
  overflow-y: auto;
}
</style>
