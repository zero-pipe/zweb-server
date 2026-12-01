@echo off
REM zweb-server dev launcher (Windows): bypass execution policy for tools\dev.ps1.
REM Usage:
REM   tools\dev.cmd                 :: 一键启动前后端（构建后端 + Vite）
REM   tools\dev.cmd start -Docker
REM   tools\dev.cmd start -SkipBuild -NoBrowser
REM   tools\dev.cmd stop | status | restart | check
setlocal
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0dev.ps1" %*
exit /b %ERRORLEVEL%
