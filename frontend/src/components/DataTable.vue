<template>
  <div class="data-table-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <div class="title-section">
            <el-icon><Document /></el-icon>
            <span>表: {{ tableName }}</span>
            <el-tag v-if="isOffline" type="warning" size="small">离线模式</el-tag>
          </div>
          <div class="action-section">
            <el-button @click="loadData" :loading="loading">
              <el-icon><Refresh /></el-icon> 刷新
            </el-button>
            <el-button type="primary" @click="showAddDialog = true">
              <el-icon><Plus /></el-icon> 新增
            </el-button>
          </div>
        </div>
      </template>

      <el-table 
        :data="store.tableData" 
        border 
        stripe 
        v-loading="loading"
        @selection-change="handleSelectionChange"
      >
        <el-table-column type="selection" width="55" />
        <el-table-column
          v-for="(value, key) in columns"
          :key="key"
          :prop="key"
          :label="key"
        >
          <template #default="scope">
            {{ formatValue(scope.row[key]) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template #default="scope">
            <el-button type="primary" link @click="editRow(scope.row)">
              编辑
            </el-button>
            <el-button type="danger" link @click="deleteRow(scope.row)">
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div v-if="store.tableData.length === 0 && !loading" class="empty-state">
        <el-empty description="暂无数据，点击新增按钮添加" />
      </div>
    </el-card>

    <el-dialog v-model="showAddDialog" :title="isEditing ? '编辑记录' : '新增记录'" width="600px">
      <el-form :model="formData" label-width="120px">
        <el-form-item 
          v-for="(type, key) in columns" 
          :key="key" 
          :label="key"
        >
          <el-input 
            v-if="type === 'TEXT' || type === 'DATETIME'"
            v-model="formData[key]"
            :placeholder="`输入 ${key}`"
          />
          <el-input-number 
            v-else-if="type === 'INTEGER' || type === 'REAL'"
            v-model="formData[key]"
            :placeholder="`输入 ${key}`"
            style="width: 100%;"
          />
          <el-input 
            v-else
            v-model="formData[key]"
            :placeholder="`输入 ${key}`"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="showAddDialog = false">取消</el-button>
        <el-button type="primary" @click="saveRow" :loading="saving">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="showDeleteConfirm" title="确认删除" width="400px">
      <p>确定要删除这条记录吗？此操作不可撤销。</p>
      <template #footer>
        <el-button @click="showDeleteConfirm = false">取消</el-button>
        <el-button type="danger" @click="confirmDelete" :loading="deleting">删除</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useDatabaseStore } from '../stores/database'
import { ElMessage } from 'element-plus'
import { Document, Refresh, Plus } from '@element-plus/icons-vue'
import { describeTable } from '../utils/api'

const store = useDatabaseStore()
const route = useRoute()

const tableName = computed(() => route.params.name)
const loading = ref(false)
const saving = ref(false)
const deleting = ref(false)
const showAddDialog = ref(false)
const showDeleteConfirm = ref(false)
const isEditing = ref(false)
const editingRow = ref(null)
const selectedRows = ref([])

const columns = ref({})
const formData = reactive({})

const isOffline = computed(() => !store.online)

async function loadColumns() {
  try {
    const result = await describeTable(tableName.value)
    columns.value = result.columns || {}
    for (const key of Object.keys(columns.value)) {
      formData[key] = ''
    }
  } catch (error) {
    console.error('Failed to load columns:', error)
  }
}

async function loadData() {
  loading.value = true
  try {
    await store.loadTableData(tableName.value)
  } catch (error) {
    ElMessage.error('加载数据失败: ' + error.message)
  } finally {
    loading.value = false
  }
}

function editRow(row) {
  isEditing.value = true
  editingRow.value = row
  for (const key of Object.keys(columns.value)) {
    formData[key] = row[key]
  }
  showAddDialog.value = true
}

function deleteRow(row) {
  editingRow.value = row
  showDeleteConfirm.value = true
}

async function saveRow() {
  saving.value = true
  try {
    const pkField = Object.keys(columns.value)[0]
    const values = { ...formData }
    
    if (isEditing.value) {
      const pkValue = editingRow.value[pkField]
      await store.update(tableName.value, values, pkField, pkValue)
      ElMessage.success('更新成功' + (isOffline.value ? '（离线缓存）' : ''))
    } else {
      await store.insert(tableName.value, values, pkField)
      ElMessage.success('添加成功' + (isOffline.value ? '（离线缓存）' : ''))
    }
    
    showAddDialog.value = false
    resetForm()
    await loadData()
    await store.loadPendingChanges()
  } catch (error) {
    ElMessage.error('保存失败: ' + error.message)
  } finally {
    saving.value = false
  }
}

async function confirmDelete() {
  deleting.value = true
  try {
    const pkField = Object.keys(columns.value)[0]
    const pkValue = editingRow.value[pkField]
    await store.remove(tableName.value, pkField, pkValue)
    ElMessage.success('删除成功' + (isOffline.value ? '（离线缓存）' : ''))
    showDeleteConfirm.value = false
    await loadData()
    await store.loadPendingChanges()
  } catch (error) {
    ElMessage.error('删除失败: ' + error.message)
  } finally {
    deleting.value = false
  }
}

function resetForm() {
  isEditing.value = false
  editingRow.value = null
  for (const key of Object.keys(columns.value)) {
    formData[key] = ''
  }
}

function handleSelectionChange(rows) {
  selectedRows.value = rows
}

function formatValue(val) {
  if (val === null || val === undefined) return ''
  if (typeof val === 'object') return JSON.stringify(val)
  return String(val)
}

watch(showAddDialog, (val) => {
  if (!val) {
    resetForm()
  }
})

onMounted(async () => {
  await loadColumns()
  await loadData()
})
</script>

<style scoped>
.data-table-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.title-section {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 500;
}

.action-section {
  display: flex;
  gap: 8px;
}

.empty-state {
  padding: 40px 0;
}
</style>
