@echo off
echo ========================================
echo 分布式 SQL 数据库 - 前端启动脚本
echo ========================================
echo.

cd frontend

if not exist "node_modules" (
    echo 正在安装依赖...
    npm install
)

echo 正在启动前端开发服务器...
npm run dev
