@echo off
setlocal enabledelayedexpansion

set "COMMIT="
set "DIRTY=false"

for /f "delims=" %%i in ('git rev-parse --short=7 HEAD 2^>nul') do set "COMMIT=%%i"
for /f "delims=" %%i in ('git status --porcelain 2^>nul') do set "DIRTY=true"

set "LDFLAGS=-H=windowsgui -X vr-route-assistant/internal/version.Commit=%COMMIT% -X vr-route-assistant/internal/version.Dirty=%DIRTY%"
echo Building vr-route-assistant.exe (commit=%COMMIT% dirty=%DIRTY%)...
go build -ldflags "%LDFLAGS%" -o vr-route-assistant.exe ./cmd/vr-route-assistant
if errorlevel 1 exit /b %errorlevel%

if "%COMMIT%"=="" (
  set "VER=0.0.1-dev"
) else if "%DIRTY%"=="true" (
  set "VER=0.0.1-%COMMIT%-dev"
) else (
  set "VER=0.0.1-%COMMIT%"
)
echo Built vr-route-assistant.exe v%VER%
