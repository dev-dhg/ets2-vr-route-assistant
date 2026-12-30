# VRVoiceAssistant Plugin

Native C++ x64 telemetry plugin for Euro Truck Simulator 2 and American Truck Simulator.
Streams JSON telemetry at ~30 Hz over UDP to both:
- `127.0.0.1:8766` (legacy / companion tools)
- `127.0.0.1:8767` (dedicated VR Route Assistant port)

## Building

1. Download the official **SCS Telemetry SDK 1.16** and extract it to:
   ```text
   sdk\scs_sdk_1_16\
   ```
   (so `sdk\scs_sdk_1_16\include\scssdk_telemetry.h` exists).
2. From the repository root, run:
   ```cmd
   build-plugin.cmd
   ```
3. The compiled DLL will be written to:
   ```text
   build\plugin\Release\VRVoiceAssistant.dll
   ```
4. Copy `VRVoiceAssistant.dll` into your game's `bin\win_x64\plugins\` folder.
