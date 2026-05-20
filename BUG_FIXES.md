# Bug 修复记录

## 修复日期
2026-05-19

## 问题 1: 多节点并发更新导致数据丢失 (Lost Update)

### 问题描述
当多个节点同时更新同一行数据的不同列时，CRDT 合并算法会导致某列数据被意外覆盖。

### 根本原因分析

#### 原因 A: 主键字段识别错误 (严重)
在 `backend/internal/database/database.go` 的 `ApplyChangeLog` 函数中：
```go
// 错误代码 (第481-485行)
var pkField string
for k := range schema {
    pkField = k
    break
}
```
Go 语言中 map 的遍历顺序是**随机的**，这导致每次运行时可能获取到不同的字段作为主键。当使用 `INSERT OR REPLACE` 时，如果主键识别错误，会导致：
- 错误地创建新行而不是更新现有行
- 或者覆盖了不相关的行数据

#### 原因 B: INSERT OR REPLACE 导致字段丢失
在 `ApplyChangeLog` 中使用 `INSERT OR REPLACE` 时，如果 `resolved` 数据不包含表的所有字段，缺失的字段会被设置为 NULL。

### 修复方案

1. **修改表结构存储** (`_table_schema` 表)
   - 新增 `pk_field` 列，显式存储主键字段名

2. **修改 `CreateTable` 函数**
   - 解析列定义中的 `PRIMARY KEY` 关键字
   - 将识别到的主键字段名存入 `_table_schema.pk_field`
   - 如果未显式指定主键，使用第一个字段作为默认主键

3. **新增 `GetTablePK` 函数**
   - 从 `_table_schema` 表中可靠地获取主键字段

4. **重写 `ApplyChangeLog` 中的数据更新逻辑**
   - 使用 `GetTablePK()` 获取正确的主键字段
   - 先检查行是否存在：
     - **存在**: 使用 `UPDATE` 语句，只更新 `resolved` 中包含的字段，不会影响其他字段
     - **不存在**: 使用 `INSERT` 语句，确保所有列都被包含（缺失列设为 NULL）

### 修改的文件
- `backend/internal/database/database.go`
  - 初始化 schema 时添加 `pk_field` 列
  - `CreateTable()` 函数识别并存储主键
  - 新增 `GetTablePK()` 函数
  - `ApplyChangeLog()` 函数使用正确的更新策略

---

## 问题 2: 前端同步大量数据时 UI 阻塞

### 问题描述
当有大量待同步的离线更改时，同步过程会阻塞 UI 线程，导致页面假死。

### 根本原因分析
在 `frontend/src/utils/api.js` 的 `syncPendingChanges()` 函数中：
```javascript
// 问题代码
for (const change of pending) {
    await api.post(...)  // 串行请求
    await markChangeSynced(change.id)
}
```
- 所有更改在一个循环中串行执行
- 没有让出事件循环，导致 UI 无法响应
- 大量数据时会造成明显的页面卡顿

### 修复方案

1. **分批同步**
   - 每批处理 5 条更改
   - 批与批之间通过 `await sleep(10)` 让出事件循环

2. **进度回调**
   - 新增 `onProgress` 回调参数
   - 每条更改同步完成后通知进度

3. **状态管理增强**
   - 在 Pinia store 中新增 `syncProgress` 状态
   - 实时跟踪同步进度 `{ current, total }`

4. **UI 反馈优化**
   - 在顶部状态栏显示同步进度条
   - 显示当前完成数/总数

### 修改的文件
- `frontend/src/utils/api.js`
  - `syncPendingChanges()` 实现分批异步同步
  - 新增进度回调支持
- `frontend/src/stores/database.js`
  - 新增 `syncProgress` 状态
  - `syncNow()` 函数传递进度回调
- `frontend/src/App.vue`
  - 新增同步进度条显示
  - 新增进度条样式

---

## 验证方法

### 后端修复验证
运行并发更新测试：
```bash
cd backend
go run cmd/test/test_concurrent_update.go
```

预期结果：
- 两节点数据完全一致
- 所有字段的值正确（每个字段使用最新时间戳的更新）
- 无数据丢失或覆盖

### 前端修复验证
1. 离线状态下执行 50+ 条 INSERT/UPDATE 操作
2. 恢复网络连接，点击同步
3. 观察：
   - 页面保持响应，不会假死
   - 进度条实时更新
   - 所有更改最终同步成功

---

## 注意事项

1. **数据库迁移**：已有数据库需要手动添加 `pk_field` 列：
   ```sql
   ALTER TABLE _table_schema ADD COLUMN pk_field TEXT NOT NULL DEFAULT '';
   ```
   或者删除旧的数据库文件，系统会自动重建

2. **向后兼容**：修复后的代码可以正确处理已有数据，但建议在部署前备份数据库
