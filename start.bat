@echo off
chcp 65001 >nul
title StudyFlow 智学流 · 一键启动器

echo ========================================================
echo   StudyFlow 智学流 · 初中错题攻克与真题推练工作台
echo ========================================================
echo.
echo [1/2] 正在启动 Go 后端服务 (http://localhost:8080)...
start "StudyFlow-Backend" cmd /k "cd /d %~dp0backend && go run ./cmd/server"

timeout /t 3 /nobreak >nul

echo [2/2] 正在启动 Vue3 前端工作台 (http://localhost:5173)...
start "StudyFlow-Frontend" cmd /k "cd /d %~dp0frontend && npm.cmd run dev"

echo.
echo 启动完成！
echo - 学生学习工作台: http://localhost:5173  (账号: xiaohang / 密码: student123)
echo - 伴学与教研管理后台: http://localhost:5173/admin  (账号: admin / 密码: admin123)
echo.
pause
