@echo off
chcp 65001 >nul
cd /d "%~dp0"
where go >nul 2>nul || (echo Requires Go 1.23.2+ & pause & exit /b 1)
if not exist ui mkdir ui
copy /Y UI_index.html ui\index.html >nul
set GOOS=windows
set CGO_ENABLED=0
set GOARCH=amd64
go build -buildvcs=false -trimpath -ldflags="-s -w -H windowsgui" -o CDRP_AutoCAD2014_TEST_v0.1.5_x64.exe .
if errorlevel 1 (pause & exit /b 1)
set GOARCH=386
go build -buildvcs=false -trimpath -ldflags="-s -w -H windowsgui" -o CDRP_AutoCAD2014_TEST_v0.1.5_x86.exe .
if errorlevel 1 (pause & exit /b 1)
echo Builds completed. Windows AutoCAD 2014 validation is still required.
pause
