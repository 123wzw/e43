# 分布式 SQL 数据库 (CRDT-based)

一个支持离线编辑的分布式 SQL 数据库系统，基于 CRDT（无冲突复制数据类型）实现行级冲突解决。

## 特性

### 后端特性
- 基于 SQLite 的轻量级数据库存储
- CRDT 行级版本控制，支持多节点并发写入
- 自动冲突解决（基于时间戳的 Last-Write-Wins 策略）
- 多节点同步机制，支持离线写入后自动合并
- RESTful API 接口
- 完整的变更日志追踪

### 前端特性
- SQL 查询控制台，支持标准 SQL 语法
- 数据表格视图，支持增删改查
- **离线编辑支持**：断网状态下可执行 INSERT/UPDATE/DELETE 操作
- 自动同步：联网后自动同步离线更改
- 同步状态监控面板
- 基于 IndexedDB 的本地缓存

## 技术栈

### 后端
- Go 1.21+
- SQLite (modernc.org/sqlite)
- Gorilla Mux (HTTP 路由)
- CORS 中间件

### 前端
- Vue 3 + Vite
- Pinia (状态管理)
- Element Plus (UI 组件库)
- Axios (HTTP 客户端)
- IndexedDB (idb 库)

## 快速开始

### 环境要求
- Go 1.21 或更高版本
- Node.js 18 或更高版本

### 启动后端服务器

#### 单节点模式
```bash
# Windows
start-server.bat

# 或手动执行
cd backend
go run cmd/server/main.go -addr :8080 -db ./data/node1.db -node node-1
```

#### 多节点模式（测试同步功能）
```bash
# 启动节点 1
cd backend
go run cmd/server/main.go -addr :8080 -db ./data/node1.db -node node-1

# 在另一个终端启动节点 2
cd backend
go run cmd/server/main.go -addr :8081 -db ./data/node2.db -node node-2 -peers http://localhost:8080/api
```

### 启动前端
```bash
# Windows
start-frontend.bat

# 或手动执行
cd frontend
npm install
npm run dev
```

访问 http://localhost:3000 查看前端界面。

## API 接口

### SQL 执行
```http
POST /api/sql
Content-Type: application/json

{
  "query": "SELECT * FROM users",
  "args": []
}
```

### 表操作
```http
# 创建表
POST /api/tables
{
  "table_name": "users",
  "columns": {
    "id": "INTEGER PRIMARY KEY",
    "name": "TEXT",
    "email": "TEXT"
  }
}

# 获取表列表
GET /api/tables

# 获取表结构
GET /api/tables/{table_name}
```

### 数据操作
```http
# 插入数据
POST /api/insert
{
  "table": "users",
  "values": {"id": 1, "name": "张三", "email": "zhangsan@example.com"},
  "pk_field": "id"
}

# 更新数据
PUT /api/update
{
  "table": "users",
  "values": {"name": "张三丰"},
  "pk_field": "id",
  "pk_value": 1
}

# 删除数据
DELETE /api/delete
{
  "table": "users",
  "pk_field": "id",
  "pk_value": 1
}

# 获取表数据
GET /api/data/{table_name}
```

### 同步接口
```http
# 节点同步
POST /api/sync
{
  "node_id": "node-2",
  "since": 1234567890,
  "logs": [...]
}

# 强制同步
POST /api/sync/now

# 获取状态
GET /api/status

# 获取变更日志
GET /api/changelog
```

## CRDT 工作原理

### 核心概念
1. **行版本 (RowVersion)**：每行数据的每次修改都会创建一个版本，包含节点 ID、时间戳、修改值
2. **版本合并 (Merge)**：多节点版本采用并集合并，保留所有历史修改
3. **冲突解决 (Resolve)**：采用 Last-Write-Wins (LWW) 策略，基于时间戳决定最终值
4. **字段级冲突**：不同字段的修改独立合并，同一字段的冲突以最新时间戳为准

### 示例场景
1. 节点 A 离线时修改用户 name 为 "张三"
2. 节点 B 离线时修改同一用户的 email 为 "new@example.com"
3. 两节点联网同步后，自动合并为：name="张三", email="new@example.com"
4. 如果两节点都修改了 name 字段，以时间戳较新的为准

## 离线使用流程

1. **在线状态**：正常操作数据，所有更改实时同步到服务器
2. **网络断开**：前端检测到离线，自动切换到本地缓存模式
3. **离线操作**：在离线状态下执行 INSERT/UPDATE/DELETE 操作，数据保存到本地 IndexedDB
4. **网络恢复**：前端自动检测到网络恢复，提示待同步的更改
5. **同步数据**：点击"立即同步"或等待自动同步，将离线更改同步到服务器

## 项目结构

```
.
├── backend/                    # 后端 Go 项目
│   ├── cmd/
│   │   └── server/
│   │       └── main.go        # 服务器入口
│   ├── internal/
│   │   ├── crdt/              # CRDT 核心算法
│   │   ├── database/          # SQLite 封装
│   │   ├── sync/              # 同步管理
│   │   └── api/               # API 路由
│   ├── go.mod
│   └── data/                  # 数据库文件目录
├── frontend/                   # 前端 Vue 项目
│   ├── src/
│   │   ├── components/        # Vue 组件
│   │   ├── stores/            # Pinia 状态管理
│   │   ├── utils/             # 工具函数 (API, 离线存储)
│   │   ├── App.vue
│   │   ├── main.js
│   │   └── router.js
│   ├── package.json
│   └── vite.config.js
├── start-server.bat           # Windows 后端启动脚本
├── start-server2.bat          # Windows 节点 2 启动脚本
└── start-frontend.bat         # Windows 前端启动脚本
```

## 测试示例

### 测试多节点同步

1. 启动节点 1 (`start-server.bat`)
2. 启动节点 2 (`start-server2.bat`)
3. 在节点 1 创建表并插入数据：
   ```sql
   CREATE TABLE products (id INTEGER PRIMARY KEY, name TEXT, price REAL);
   INSERT INTO products VALUES (1, '笔记本', 5999.00);
   ```
4. 在节点 2 查询数据，验证已自动同步：
   ```sql
   SELECT * FROM products;
   ```
5. 测试离线编辑：断开前端网络连接，修改数据，再重新连接查看同步结果

## 注意事项

- 本项目为演示项目，生产环境需加强安全性和错误处理
- CRDT 策略采用简单的 LWW，可根据需求扩展为更复杂的冲突解决机制
- 大文件和二进制数据的同步需要额外优化
- 建议定期备份 SQLite 数据库文件

## License

MIT
