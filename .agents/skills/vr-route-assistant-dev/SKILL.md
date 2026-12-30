---
name: vr-route-assistant-dev
description: Build, test, package, and extend VR Route Assistant (Go + WebView2 + C++ telemetry plugin).
---

# VR Route Assistant Development Skill

Use this skill when modifying, testing, or packaging VR Route Assistant.

## Quick Verification Loop
1. Run `go vet ./...` and `go test -v ./...`.
2. For UI edits, ensure both `es` (default) and `en` entries exist in `ui/app.js` (`I18N`).
3. For TTS edits, preserve default Windows local TTS and fallback behavior when Piper fails.
4. For telemetry schema edits, synchronize `plugins/telemetry_plugin/src/plugin_main.cpp` and `internal/telemetry/telemetry.go`.
5. Commit changes before running `build.cmd` so the binary gets a clean `0.0.1-<hash>` version string (no `-dev` suffix).

## Packaging
Run `dist.cmd` to generate `dist\VR-Route-Assistant-Windows.zip` without committing or bundling proprietary map data or voice weights.
