<template>
  <div class="sql-console">
    <el-card>
      <template #header>
        <div class="card-header">
          <span><el-icon><EditPen /></el-icon> SQL 查询控制台</span>
          <el-button type="primary" @click="executeQuery" :loading="store.isExecuting">
            <el-icon><VideoPlay /></el-icon> 执行
          </el-button>
        </div>
      </template>

      <el-input
        v-model="query"
        type="textarea"
        :rows="8"
        placeholder="输入 SQL 语句，例如: SELECT * FROM users"
        @keydown.ctrl.enter="executeQuery"
        class="sql-editor"
      />

      <div class="query-hint">
        <el-tag size="small">提示</el-tag>
        <span>按 Ctrl+Enter 快速执行。支持 SELECT、INSERT、UPDATE、DELETE 等标准 SQL 语句。</span>
        <span v-if="!store.online" class="offline-hint">
          <el-icon color="#e6a23c"><Warning /></el-icon>
          离线模式下仅支持本地数据操作
        </span>
      </div>

      <el-tabs v-if="store.queryResults || store.queryError" class="results-tabs">
        <el-tab-pane label="结果" name="results">
          <div v-if="store.queryError" class="error-message">
            <el-alert :title="store.queryError" type="error" :closable="false" />
          </div>
          <div v-else-if="store.queryResults && store.queryResults.length > 0">
            <div class="result-info">
              <el-tag type="info">返回 {{ store.queryResults.length }} 条记录</el-tag>
            </div>
            <el-table :data="store.queryResults" border stripe>
              <el-table-column
                v-for="(value, key) in store.queryResults[0]"
                :key="key"
                :prop="key"
                :label="key"
              >
                <template #default="scope">
                  {{ formatValue(scope.row[key]) }}
                </template>
              </el-table-column>
            </el-table>
          </div>
          <div v-else-if="store.queryResults">
            <el-empty description="查询结果为空" />
          </div>
        </el-tab-pane>
      </el-tabs>
    </el-card>

    <el-card class="example-card">
      <template #header>
        <span><el-icon><Collection /></el-icon> 示例查询</span>
      </template>
      <div class="examples">
        <div 
          v-for="example in examples" 
          :key="example.name"
          class="example-item"
          @click="query = example.query"
        >
          <div class="example-name">{{ example.name }}</div>
          <div class="example-query">{{ example.query }}</div>
        </div>
      </div>
    </el-card>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useDatabaseStore } from '../stores/database'
import { ElMessage } from 'element-plus'
import { EditPen, VideoPlay, Warning, Collection } from '@element-plus/icons-vue'

const store = useDatabaseStore()
const query = ref('')

const examples = [
  {
    name: '创建用户表',
    query: 'CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT, created_at DATETIME)'
  },
  {
    name: '插入用户',
    query: "INSERT INTO users VALUES (1, '张三', 'zhangsan@example.com', datetime('now'))"
  },
  {
    name: '查询所有用户',
    query: 'SELECT * FROM users'
  },
  {
    name: '更新用户',
    query: "UPDATE users SET name = '张三丰' WHERE id = 1"
  },
  {
    name: '删除用户',
    query: 'DELETE FROM users WHERE id = 1'
  }
]

async function executeQuery() {
  if (!query.value.trim()) {
    ElMessage.warning('请输入 SQL 语句')
    return
  }
  try {
    await store.runQuery(query.value)
    ElMessage.success('执行成功')
  } catch (error) {
    ElMessage.error('执行失败: ' + error.message)
  }
}

function formatValue(val) {
  if (val === null || val === undefined) return 'NULL'
  if (typeof val === 'object') return JSON.stringify(val)
  return String(val)
}
</script>

<style scoped>
.sql-console {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.sql-editor {
  margin-bottom: 12px;
  font-family: 'Consolas', 'Monaco', monospace;
  font-size: 14px;
}

.query-hint {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: #606266;
  padding: 8px 12px;
  background: #f5f7fa;
  border-radius: 4px;
}

.offline-hint {
  margin-left: auto;
  color: #e6a23c;
}

.results-tabs {
  margin-top: 16px;
}

.error-message {
  margin-bottom: 16px;
}

.result-info {
  margin-bottom: 12px;
}

.example-card {
  margin-top: 16px;
}

.examples {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 12px;
}

.example-item {
  padding: 12px;
  border: 1px solid #e4e7ed;
  border-radius: 4px;
  cursor: pointer;
  transition: all 0.2s;
}

.example-item:hover {
  border-color: #409eff;
  background: #ecf5ff;
}

.example-name {
  font-weight: 500;
  color: #303133;
  margin-bottom: 4px;
}

.example-query {
  font-family: 'Consolas', monospace;
  font-size: 12px;
  color: #606266;
  word-break: break-all;
}
</style>
