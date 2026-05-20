<template>
  <div class="table-list-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span><el-icon><Grid /></el-icon> 数据表管理</span>
          <el-button type="primary" @click="showCreateDialog = true">
            <el-icon><Plus /></el-icon> 新建表
          </el-button>
        </div>
      </template>

      <el-table :data="store.tables" border stripe v-loading="loading">
        <el-table-column prop="name" label="表名" />
        <el-table-column label="操作" width="200">
          <template #default="scope">
            <el-button type="primary" link @click="viewTable(scope.row)">
              查看数据
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <el-empty v-if="store.tables.length === 0" description="暂无数据表，点击上方按钮创建" />
    </el-card>

    <el-dialog v-model="showCreateDialog" title="新建数据表" width="600px">
      <el-form :model="formData" label-width="100px">
        <el-form-item label="表名">
          <el-input v-model="formData.tableName" placeholder="例如: users" />
        </el-form-item>
        <el-form-item label="字段定义">
          <div class="columns-editor">
            <div 
              v-for="(col, index) in formData.columns" 
              :key="index" 
              class="column-row"
            >
              <el-input 
                v-model="col.name" 
                placeholder="字段名" 
                style="width: 150px; margin-right: 8px;"
              />
              <el-select v-model="col.type" style="width: 150px; margin-right: 8px;">
                <el-option label="TEXT" value="TEXT" />
                <el-option label="INTEGER" value="INTEGER" />
                <el-option label="REAL" value="REAL" />
                <el-option label="BLOB" value="BLOB" />
                <el-option label="DATETIME" value="DATETIME" />
              </el-select>
              <el-button type="danger" link @click="removeColumn(index)">
                <el-icon><Delete /></el-icon>
              </el-button>
            </div>
            <el-button type="primary" link @click="addColumn">
              <el-icon><Plus /></el-icon> 添加字段
            </el-button>
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showCreateDialog = false">取消</el-button>
        <el-button type="primary" @click="createTable" :loading="creating">创建</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive } from 'vue'
import { useRouter } from 'vue-router'
import { useDatabaseStore } from '../stores/database'
import { ElMessage } from 'element-plus'
import { Grid, Plus, Delete } from '@element-plus/icons-vue'

const store = useDatabaseStore()
const router = useRouter()
const loading = ref(false)
const creating = ref(false)
const showCreateDialog = ref(false)

const formData = reactive({
  tableName: '',
  columns: [{ name: 'id', type: 'INTEGER' }]
})

function addColumn() {
  formData.columns.push({ name: '', type: 'TEXT' })
}

function removeColumn(index) {
  if (formData.columns.length > 1) {
    formData.columns.splice(index, 1)
  }
}

async function createTable() {
  if (!formData.tableName.trim()) {
    ElMessage.warning('请输入表名')
    return
  }
  const columns = {}
  for (const col of formData.columns) {
    if (!col.name.trim()) {
      ElMessage.warning('请填写所有字段名')
      return
    }
    columns[col.name] = col.type
  }
  
  creating.value = true
  try {
    await store.createNewTable(formData.tableName, columns)
    ElMessage.success('创建成功')
    showCreateDialog.value = false
    formData.tableName = ''
    formData.columns = [{ name: 'id', type: 'INTEGER' }]
  } catch (error) {
    ElMessage.error('创建失败: ' + error.message)
  } finally {
    creating.value = false
  }
}

function viewTable(tableName) {
  router.push(`/table/${tableName}`)
}
</script>

<style scoped>
.table-list-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.columns-editor {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.column-row {
  display: flex;
  align-items: center;
}
</style>
