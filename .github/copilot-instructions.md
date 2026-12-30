# GitHub Copilot Instructions — VR Route Assistant

## Project Overview
VR Route Assistant is a lightweight Go + Edge WebView2 voice co-pilot for Euro Truck Simulator 2 and American Truck Simulator. It pairs with a native C++ x64 SCS Telemetry SDK plugin (`plugins/telemetry_plugin/`).

## Code Review Checklist
When reviewing pull requests or generating changes:
1. **No Proprietary Assets:** Never commit extracted ETS2/ATS map files (`*.geojson`, `europe-*.json`, `map-data/`), Piper voice weights (`*.onnx`, `piper/`), SCS SDK headers (`sdk/`), or compiled binaries (`*.exe`, `*.dll`).
2. **Concurrency & Race Safety:** Ensure shared state in `internal/guidance`, `internal/telemetry`, `internal/tts`, and `internal/setup` is properly guarded with `sync.Mutex` / `sync.RWMutex` or `atomic`. Avoid holding locks while executing external processes or network I/O.
3. **UI i18n Parity:** Every user-visible string in `ui/index.html` and `ui/app.js` must exist in both Spanish (`es`, default) and English (`en`) in `I18N`.
4. **Windows Path & Process Safety:** Quote/pass paths safely via `exec.Command` arguments (never build raw shell command strings with user input). Hide spawned helper windows with `syscall.SysProcAttr{HideWindow: true}`.
5. **TTS Fallback & Non-Blocking:** Speech synthesis must never block telemetry ingestion or the HTTP/SSE loop. Preserve automatic fallback to Windows local TTS when Piper fails.
6. **Tests & Verification:** Require unit tests for new logic in `internal/` and verify `go test -v ./...` and `go build` succeed.
