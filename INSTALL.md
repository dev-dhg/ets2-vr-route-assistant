# VR Route Assistant â€” GuÃ­a de instalaciÃ³n / Installation Guide

---

## EspaÃ±ol

### Pasos de instalaciÃ³n
1. **Descomprime el archivo ZIP** en una carpeta (por ejemplo `C:\Juegos\VR-Route-Assistant\`).
2. **Copia el plugin de telemetrÃ­a** (`plugins\VRVoiceAssistant.dll`) en:
   ```text
   <Steam>\steamapps\common\Euro Truck Simulator 2\bin\win_x64\plugins\
   ```
   *(Crea la carpeta `plugins` si no existe. Si el ZIP no incluye el `.dll`, compÃ­lalo con `build-plugin.cmd`.)*
3. **Inicia `vr-route-assistant.exe`** (arranca en espaÃ±ol por defecto; cambia a inglÃ©s en **Ajustes de voz y alertas â†’ Idioma**).
4. **Configura tus mapas y voces (primera vez):**
   - Abre **Ajustes de voz y alertas â†’ MAPAS Y VOCES (OPCIONAL)**.
   - Elige tu carpeta de **ETS2 / ATS** y pulsa **Procesar mapas** para extraer las rutas desde tu propia copia del juego.
   - *(Opcional)* Pulsa **Descargar voces Piper** para instalar voces neuronales offline mÃ¡s naturales.
5. **Inicia ETS2** y acepta el aviso de telemetrÃ­a / SDK la primera vez.

> **Nota:** Los destinos temporales de eventos de **World of Trucks (WoT)** (como *Winterland*) no tienen mapa de giros. Las alertas de velocidad, freno de mano, daÃ±os y descanso siguen funcionando con normalidad.

---

## English

### Installation steps
1. **Extract the ZIP** into a folder (e.g. `C:\Games\VR-Route-Assistant\`).
2. **Copy the telemetry plugin** (`plugins\VRVoiceAssistant.dll`) into:
   ```text
   <Steam>\steamapps\common\Euro Truck Simulator 2\bin\win_x64\plugins\
   ```
   *(Create the `plugins` folder if it does not exist. If compiling from source, run `build-plugin.cmd`.)*
3. **Launch `vr-route-assistant.exe`** (starts in Spanish by default; switch to English under **Ajustes de voz y alertas â†’ Idioma**).
4. **Set up maps and voices (first run):**
   - Open **Voice & Alert Settings â†’ MAPS & VOICES (OPTIONAL)**.
   - Select your **ETS2 / ATS** folder and click **Process Maps** to extract road data from your own game copy.
   - *(Optional)* Click **Download Piper Voices** for natural offline neural voices.
5. **Launch ETS2** and accept the SDK/telemetry popup the first time.

> **Note:** Temporary **World of Trucks (WoT)** event destinations (like *Winterland*) are not supported for turn-by-turn routing. Speed, parking brake, damage, and fatigue alerts continue working normally.
