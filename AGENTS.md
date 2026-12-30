# AGENTS.md — Developer & AI Agent Guidelines

Guidelines for contributors and AI coding agents working on **VR Route Assistant**.

## Overview
- **Goal:** Lightweight Windows voice co-pilot for ETS2/ATS (built for VR players who already have an in-game GPS).
- **Stack:** Go 1.26 + `github.com/jchv/go-webview2`, embedded vanilla HTML/CSS/JS UI (`ui/`), native C++ x64 telemetry plugin (`plugins/telemetry_plugin/`).
- **No proprietary data:** Never commit game archives, extracted map JSONs (`map-data/`), Piper weights (`piper/`), SCS SDK headers (`sdk/`), or built binaries (`*.exe`, `*.dll`, `*.zip`).

## Repository Map
| Path | Purpose |
|---|---|
| `cmd/vr-route-assistant/main.go` | Entry point, flags (`--headless`, `--port`, `--udp`, `--map-data`, `--piper-dir`, `--config`, `--no-tts`), WebView2 window |
| `ui.go` & `ui/` | Embedded bilingual (`es` default / `en`) frontend served over `127.0.0.1:0` |
| `internal/config/` | Persisted JSON config (`%APPDATA%\VRRouteAssistant\config.json`) |
| `internal/geo/` | ETS2 Lambert projection & flat path math |
| `internal/mapdata/` | Async loader, streaming GeoJSON landmark indexer, directed Dijkstra router, city list |
| `internal/telemetry/` | Dual UDP (`8767` + `8766`) receiver with retry, HTTP `31377` fallback, Demo Drive |
| `internal/guidance/` | Maneuver detection, highway exits, landmark callouts, manual destination override, overspeed/fatigue/damage/parking-brake alerts, `en`/`es` strings |
| `internal/tts/` | WinRT OneCore worker (SAPI5 fallback), optional Piper CLI + PCM16 WAV volume scaling, `CompositeSpeaker` |
| `internal/setup/` | Native folder picker, 3-stage map extractor runner (`.local/map-parser`), async Piper downloader + config sanitizer |
| `internal/server/` | Loopback HTTP JSON API + 4 Hz SSE broadcaster |
| `internal/version/` | Git-based version (`0.0.1-<hash>` or `-dev`) |
| `plugins/telemetry_plugin/` | C++ x64 SCS Telemetry SDK 1.16 plugin (`CMakeLists.txt`, `.def`, `src/plugin_main.cpp`) |
| `build.cmd` / `build-plugin.cmd` / `dist.cmd` | Windows build, plugin build, and distributable ZIP scripts |

## Commands
```cmd
go vet ./...
go test -v ./...
build.cmd
build-plugin.cmd
dist.cmd
```

## Key Conventions
1. **i18n parity:** Every UI string in `ui/index.html` and `ui/app.js` must have both Spanish (`es`, default) and English (`en`) entries in `I18N`.
2. **SSE race guard:** `ui/app.js` uses `saveInFlight` and per-select focus checks so 4 Hz SSE updates never overwrite in-progress settings edits or language switches.
3. **TTS non-blocking:** Keep synthesis off the main guidance/HTTP loop and preserve automatic fallback to Windows local TTS.
4. **WoT events:** Temporary World of Trucks event destinations (e.g. *Winterland*) are not in `europe-cities.json` — surface `routeError` cleanly while keeping non-job alerts active.
5. **Versioned builds:** Commit changes first, then run `build.cmd` so `vr-route-assistant.exe` embeds the clean `0.0.1-<hash>` version.
