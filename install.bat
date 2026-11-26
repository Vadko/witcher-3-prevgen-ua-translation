@echo off
chcp 65001 >nul
rem LBK Launcher: runs the patcher; its "[ N%] text" lines are the install progress.
rem /uninstall - remove the translation, /SILENT - no "press Enter" at the end.
"%~dp0patcher.exe" /wrapped %*
set "RC=%errorlevel%"
echo.%* | find /i "uninstall" >nul && del /f /q "%~dp0patcher.exe" "%~dp0patcher" "%~dp0install.sh" >nul 2>&1
exit /b %RC%
