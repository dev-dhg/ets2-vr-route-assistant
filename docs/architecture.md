# Architecture Overview

```mermaid
flowchart LR
  ETS2["ETS2 / ATS + VRVoiceAssistant.dll"] -->|"UDP 8767 & 8766 (~30 Hz JSON)"| TEL["internal/telemetry"]
  COMP["HTTP Telemetry Companion (optional)"] -->|"HTTP 31377 fallback"| TEL
  TEL --> ENG["internal/guidance (Engine)"]
  MAP["internal/mapdata (Dijkstra + 4 km Landmark Index)"] --> ENG
  CFG["internal/config (%APPDATA%\\VRRouteAssistant\\config.json)"] --> ENG
  ENG --> TTS["internal/tts (WinRT OneCore + optional Piper WAV)"]
  ENG --> SRV["internal/server (127.0.0.1:0 HTTP + SSE)"]
  SETUP["internal/setup (Folder Picker, Map Extractor, Piper DL)"] --> SRV
  SRV --> UI["WebView2 Embedded UI (ui/)"]
```

## Key Design Choices
- **Dual UDP Ports (`8767` + `8766`):** `8767` is dedicated to VR Route Assistant so companion tools holding `8766` (e.g. teleport UIs or autonomous agents) can run simultaneously.
- **No Proprietary Redistribution:** Neither extracted map files (`map-data/`) nor Piper voice models (`piper/`) are committed or shipped in releases. Users extract maps from their own game install and optionally download Piper voices in-app.
- **Offline-First TTS:** Defaults to Windows WinRT OneCore (`System.Speech` fallback). Opt-in Piper neural models synthesize locally via `piper.exe` and scale 16-bit PCM WAV samples directly in Go (`internal/tts/wav_volume.go`) because Windows MCI `waveaudio` ignores `setaudio volume`.
- **Single-Binary UI:** Frontend assets (`ui/`) are embedded via `//go:embed` (`ui.go`) and served from an ephemeral loopback port inside Edge WebView2.
