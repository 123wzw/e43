@echo off
echo ========================================
echo 分布式 SQL 数据库 - 节点 2 启动脚本
echo ========================================
echo.

if not exist "backend\data" (
    mkdir backend\data
)

echo 正在启动后端服务器 (节点 2)...
cd backend
go run cmd/server/main.go -addr :8081 -db ./data/node2.db -node node-2 -peers http://localhost:8080/api
