@echo off
echo ========================================
echo 分布式 SQL 数据库 - 启动脚本
echo ========================================
echo.

if not exist "backend\data" (
    mkdir backend\data
)

echo 正在启动后端服务器 (节点 1)...
cd backend
go run cmd/server/main.go -addr :8080 -db ./data/node1.db -node node-1
