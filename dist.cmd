@echo off
setlocal

call build.cmd
if errorlevel 1 exit /b %errorlevel%

if not exist "dist" mkdir "dist"
if exist "dist\stage" rmdir /s /q "dist\stage"
mkdir "dist\stage"

copy /y "vr-route-assistant.exe" "dist\stage\" >nul
copy /y "README.md" "dist\stage\" >nul
copy /y "INSTALL.md" "dist\stage\" >nul

if exist "build\plugin\Release\VRVoiceAssistant.dll" (
  mkdir "dist\stage\plugins"
  copy /y "build\plugin\Release\VRVoiceAssistant.dll" "dist\stage\plugins\" >nul
)

if exist "dist\VR-Route-Assistant-Windows.zip" del /f /q "dist\VR-Route-Assistant-Windows.zip"
powershell -NoProfile -Command "Add-Type -AssemblyName System.IO.Compression.FileSystem; [System.IO.Compression.ZipFile]::CreateFromDirectory('dist\stage', 'dist\VR-Route-Assistant-Windows.zip', [System.IO.Compression.CompressionLevel]::Optimal, $false)"
if errorlevel 1 exit /b %errorlevel%

rmdir /s /q "dist\stage"
echo Created dist\VR-Route-Assistant-Windows.zip (no proprietary map data or voice models included)
