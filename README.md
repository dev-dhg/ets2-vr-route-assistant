# VR Route Assistant

A lightweight **Go + Edge WebView2** voice co-pilot for **Euro Truck Simulator 2 (ETS2)** and **American Truck Simulator (ATS)** â€” designed for VR players who already have an in-game GPS and just want natural voice directions, landmark callouts, and safety alerts.

![VR Route Assistant (English UI)](docs/screenshot-en.png)

## Demo Video (English Voice)
Watch the built-in **Demo Drive** with English neural voice prompts (turn callouts, overspeed warning, and landmark alerts):

<video src="docs/demo-en.mp4" controls width="480"></video>

[Download / play `docs/demo-en.mp4`](docs/demo-en.mp4)

## Features
- **Turn-by-turn voice guidance** with highway exits and nearby landmark references (*"In 300 meters, turn left by the fuel station"*).
- **Upcoming landmark callouts** with left/right lane side (*fuel station, toll gate, border crossing, railroad crossing, rest area, service station*).
- **Safety & fun alerts** (work even in free roam without a job!):
  - Overspeed warnings with configurable margin, grace period, and cooldown
  - Fatigue / rest reminders
  - Parking brake warning
  - Truck & cargo damage alerts
  - Job start & arrival announcements + toggleable milestone quips
- **Manual Destination picker** to route to any city even in free roam or during event jobs.
- **Built-in Demo Drive** to test voice prompts without launching ETS2.
- **Bilingual UI & voice** (**Spanish** default + **English** switch, metric/imperial units).
- **Offline TTS:** defaults to Windows WinRT OneCore voices, with optional in-app **Download Piper Voices** for natural offline neural voices (2 Spanish + 2 English).
- **In-app Map Setup:** pick your ETS2/ATS folder and click **Process Maps** to extract map data from your own copy of the game (no game data is distributed in this repo).

> **Note:** **World of Trucks (WoT) temporary event destinations** (such as the Christmas *Winterland* island) are **not supported** for turn-by-turn routing because they are not part of the base Europe road graph. Speed, parking brake, damage, fatigue, and milestone alerts still work normally during WoT events â€” and you can set a **Manual Destination** anytime.

## Requirements
- **Windows 10 or 11** (64-bit)
- **Microsoft Edge WebView2 Runtime** (pre-installed on up-to-date Windows 10/11)
- **Euro Truck Simulator 2** (or ATS) + `VRVoiceAssistant.dll` installed in `<Game>\bin\win_x64\plugins\`
- Optional (for **Process Maps**): Node.js + map parser setup in `.local/map-parser`
- Optional (for building the C++ plugin): Visual Studio 2022 Build Tools, CMake, and SCS Telemetry SDK 1.16 in `sdk\scs_sdk_1_16\`

## Quick Start
1. Run `vr-route-assistant.exe` (or build it with `build.cmd`).
2. Copy `VRVoiceAssistant.dll` into `<Steam>\steamapps\common\Euro Truck Simulator 2\bin\win_x64\plugins\`.
3. Open **Voice & Alert Settings** â†’ **Maps & Voices (Optional)**:
   - Select your ETS2/ATS folder and click **Process Maps**.
   - Optionally click **Download Piper Voices** for natural offline neural voices.
4. Click **Test Voice** or **Demo Drive** to verify audio, then launch ETS2!

## Building from Source
```cmd
:: Build Go desktop app (embeds git version 0.0.1-<hash>)
build.cmd

:: Build C++ telemetry plugin (requires SCS SDK 1.16 in sdk\scs_sdk_1_16\)
build-plugin.cmd

:: Package distributable ZIP (excludes proprietary map data & voice weights)
dist.cmd
```

## Contributing
See [AGENTS.md](AGENTS.md) for architecture details, conventions, and AI-agent workflow, and [docs/architecture.md](docs/architecture.md) for the data flow overview.
