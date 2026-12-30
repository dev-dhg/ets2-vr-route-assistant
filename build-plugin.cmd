@echo off
setlocal

if not exist "sdk\scs_sdk_1_16\include\scssdk_telemetry.h" (
  echo ERROR: SCS SDK 1.16 not found at sdk\scs_sdk_1_16\
  echo Download SCS Telemetry SDK 1.16 and extract it to sdk\scs_sdk_1_16\ first.
  exit /b 1
)

cmake -S plugins\telemetry_plugin -B build\plugin -G "Visual Studio 17 2022" -A x64
if errorlevel 1 exit /b %errorlevel%

cmake --build build\plugin --config Release
if errorlevel 1 exit /b %errorlevel%

echo Built build\plugin\Release\VRVoiceAssistant.dll
