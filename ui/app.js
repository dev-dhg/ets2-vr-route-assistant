let currentSettings = null;
let lastVoiceSig = '';
let lastVoiceLang = '';
let saveInFlight = 0;
let allAvailableVoices = [];
let backendVoices = [];
let lastSpokenKey = '';
let currentLang = 'es';

const I18N = {
  es: {
    powerHeader: 'ASISTENTE DE VOZ',
    powerOn: 'ACTIVADO',
    powerOff: 'DESACTIVADO',
    turnOff: 'Apagar',
    turnOn: 'Encender',
    jobHeader: 'TRABAJO ACTUAL',
    noActiveJob: 'Sin trabajo activo',
    freeRoam: 'Modo libre',
    jobHintConnected: 'Elige un trabajo en ETS2 para recibir indicaciones de voz',
    jobHintDisconnected: 'Inicia un trabajo en ETS2 o pulsa Conducción Demo',
    activeDelivery: 'Entrega activa',
    from: 'desde',
    remaining: 'RESTANTE',
    eta: 'ETA',
    limit: 'LÍMITE',
    nextCalloutHeader: 'PRÓXIMO AVISO',
    listening: 'Esperando indicaciones de ruta...',
    paused: 'Asistente de voz en pausa',
    specialDestAlerts: 'Destino especial (sin mapa de giros) · alertas de velocidad y seguridad activas',
    freeRoamAlerts: 'Modo libre · alertas de velocidad y seguridad activas',
    portBusy: 'Puerto UDP ocupado (8766/8767)',
    testVoice: 'Probar voz',
    demoStart: 'Conducción Demo',
    demoStop: 'Detener Demo',
    connDemo: 'Modo Demo',
    connUDP: 'UDP en vivo',
    connHTTP: 'HTTP en vivo',
    connWaiting: 'Esperando ETS2',
    mapReady: (c, l) => `Mapa listo · ${c} ciudades · ${l} puntos`,
    mapLoading: 'Cargando grafo de rutas y puntos ETS2...',
    mapOffline: (e) => `Mapa sin conexión: ${e || 'faltan datos'}`,
    mapInit: 'Inicializando mapa...',
    settingsSummary: 'Ajustes de voz y alertas',
    language: 'Idioma',
    units: 'Unidades',
    unitsMetric: 'Métrico (km, m)',
    unitsImperial: 'Imperial (mi, ft)',
    voice: 'Voz',
    voiceAuto: 'Automática',
    volume: 'Volumen',
    rate: 'Velocidad',
    overspeedMargin: 'Margen de exceso',
    chkTurns: 'Giros paso a paso',
    chkLandmarks: 'Puntos (gasolinera, peajes, tren)',
    chkOverspeed: 'Aviso de exceso de velocidad',
    chkFatigue: 'Recordatorio de descanso',
    chkDamage: 'Alertas de daño',
    chkParking: 'Alerta freno de mano',
    chkQuips: 'Comentarios divertidos',
    setDest: 'Fijar',
    autoDest: 'Auto',
    manualDestPlaceholder: 'Destino manual (ciudad)...',
    setupHeader: 'MAPAS Y VOCES (OPCIONAL)',
    gameDirPlaceholder: 'Carpeta de ETS2 / ATS...',
    browse: 'Buscar',
    processMaps: 'Procesar mapas',
    downloadPiper: 'Descargar voces Piper',
    turnIn: (lbl, dist, lm) => `${lbl}${lm} en ${dist}`,
    exit: (side) => `Salida a la ${side === 'left' ? 'izquierda' : 'derecha'}`,
    turn: (sev, side) => {
      const s = side === 'left' ? 'izquierda' : 'derecha';
      if (sev === 'sharp') return `Giro cerrado a la ${s}`;
      if (sev === 'slight') return `Mantente a la ${s}`;
      return `Gira a la ${s}`;
    },
    byLandmark: (lbl) => ` junto a ${lbl}`,
    landmarks: {
      fuel: 'gasolinera',
      rest: 'área de descanso',
      service: 'taller',
      toll: 'peaje',
      border: 'frontera',
      garage: 'garaje',
      dealer: 'concesionario',
      port: 'puerto',
      railcrossing: 'cruce ferroviario',
      viewpoint: 'mirador',
    },
  },
  en: {
    powerHeader: 'VOICE CO-PILOT',
    powerOn: 'ON',
    powerOff: 'OFF',
    turnOff: 'Turn OFF',
    turnOn: 'Turn ON',
    jobHeader: 'CURRENT JOB',
    noActiveJob: 'No active job',
    freeRoam: 'Free roam',
    jobHintConnected: 'Pick a job in ETS2 for turn-by-turn voice guidance',
    jobHintDisconnected: 'Start ETS2 or tap Demo Drive to test voice',
    activeDelivery: 'Active delivery',
    from: 'from',
    remaining: 'REMAINING',
    eta: 'ETA',
    limit: 'LIMIT',
    nextCalloutHeader: 'NEXT CALLOUT',
    listening: 'Listening for route guidance...',
    paused: 'Voice assistant paused',
    specialDestAlerts: 'Special event destination (no turn map) · speed & safety alerts active',
    freeRoamAlerts: 'Free roam · speed & safety alerts active',
    portBusy: 'UDP ports busy (8766/8767)',
    testVoice: 'Test Voice',
    demoStart: 'Demo Drive',
    demoStop: 'Stop Demo',
    connDemo: 'Demo Drive',
    connUDP: 'UDP Live',
    connHTTP: 'HTTP Live',
    connWaiting: 'Waiting for ETS2',
    mapReady: (c, l) => `Map ready · ${c} cities · ${l} landmarks`,
    mapLoading: 'Loading ETS2 map graph & landmarks...',
    mapOffline: (e) => `Map offline: ${e || 'missing data'}`,
    mapInit: 'Initializing map...',
    settingsSummary: 'Voice & Alert Settings',
    language: 'Language',
    units: 'Units',
    unitsMetric: 'Metric (km, m)',
    unitsImperial: 'Imperial (mi, ft)',
    voice: 'Voice',
    voiceAuto: 'Automatic',
    volume: 'Volume',
    rate: 'Rate',
    overspeedMargin: 'Overspeed margin',
    chkTurns: 'Turn-by-turn',
    chkLandmarks: 'Landmarks (fuel, tolls, rail)',
    chkOverspeed: 'Overspeed warnings',
    chkFatigue: 'Fatigue / rest reminders',
    chkDamage: 'Damage alerts',
    chkParking: 'Parking brake alert',
    chkQuips: 'Fun co-pilot quips',
    setDest: 'Set',
    autoDest: 'Auto',
    manualDestPlaceholder: 'Manual destination (city)...',
    setupHeader: 'MAPS & VOICES (OPTIONAL)',
    gameDirPlaceholder: 'ETS2 / ATS install folder...',
    browse: 'Browse',
    processMaps: 'Process Maps',
    downloadPiper: 'Download Piper Voices',
    turnIn: (lbl, dist, lm) => `${lbl}${lm} in ${dist}`,
    exit: (side) => `Exit ${side}`,
    turn: (sev, side) => {
      if (sev === 'sharp') return `Sharp ${side}`;
      if (sev === 'slight') return `Keep ${side}`;
      return `Turn ${side}`;
    },
    byLandmark: (lbl) => ` by ${lbl}`,
    landmarks: {
      fuel: 'fuel station',
      rest: 'rest area',
      service: 'service station',
      toll: 'toll gate',
      border: 'border crossing',
      garage: 'garage',
      dealer: 'truck dealer',
      port: 'ferry port',
      railcrossing: 'railroad crossing',
      viewpoint: 'viewpoint',
    },
  },
};

const $ = (id) => document.getElementById(id);

function applyStaticI18n(lang) {
  const t = I18N[lang] || I18N.es;
  document.documentElement.lang = lang;
  document.querySelectorAll('[data-i18n]').forEach((el) => {
    const key = el.getAttribute('data-i18n');
    if (typeof t[key] === 'string') el.textContent = t[key];
  });
  const md = $('manualDestInput');
  if (md) md.placeholder = t.manualDestPlaceholder;
  const gd = $('gameDirInput');
  if (gd) gd.placeholder = t.gameDirPlaceholder;
}

let citiesLoadedCount = 0;
async function ensureCitiesLoaded(cityCount) {
  if (!cityCount || cityCount === citiesLoadedCount) return;
  try {
    const resp = await fetch('/api/cities');
    if (!resp.ok) return;
    const list = await resp.json();
    const dl = $('cityList');
    if (!dl) return;
    dl.innerHTML = '';
    for (const c of list || []) {
      const opt = document.createElement('option');
      opt.value = c.name;
      dl.appendChild(opt);
    }
    citiesLoadedCount = cityCount;
  } catch {}
}

function formatDistance(meters, units) {
  if (!meters || meters <= 0) return '--';
  if (units === 'imperial') {
    const miles = meters / 1609.344;
    if (miles < 0.2) return `${Math.round((meters * 3.28084) / 50) * 50} ft`;
    return `${miles.toFixed(1)} mi`;
  }
  if (meters < 950) return `${Math.round(meters / 50) * 50} m`;
  return `${(meters / 1000).toFixed(1)} km`;
}

function formatEta(seconds) {
  if (!seconds || seconds <= 0) return '--';
  const mins = Math.max(1, Math.round(seconds / 60));
  if (mins < 60) return `${mins} min`;
  const h = Math.floor(mins / 60);
  const m = mins % 60;
  return `${h}h ${m}m`;
}

function formatSpeed(kmh, units) {
  if (units === 'imperial') return `${Math.round(kmh * 0.621371)} mph`;
  return `${Math.round(kmh)} km/h`;
}

function getBrowserVoices() {
  if (!window.speechSynthesis || typeof window.speechSynthesis.getVoices !== 'function') return [];
  const raw = window.speechSynthesis.getVoices() || [];
  return raw
    .filter((v) => {
      const l = (v.lang || '').toLowerCase();
      return l.startsWith('es') || l.startsWith('en');
    })
    .map((v) => ({
      id: `browser:${v.name}`,
      name: v.name,
      lang: v.lang || '',
      source: 'browser',
      rawVoice: v,
    }));
}

function mergeVoices(backendList) {
  const backend = (backendList || []).map((v) => ({
    id: v.id || v.name,
    name: v.name,
    lang: v.lang || '',
    source: v.source || 'local',
  }));
  const localNames = new Set(backend.filter((v) => v.source === 'local').map((v) => v.name.toLowerCase()));
  const browser = getBrowserVoices().filter((bv) => {
    const clean = bv.name.toLowerCase().replace(/^microsoft\s+/, '').replace(/\s+desktop$/, '').replace(/\s+-\s+.*$/, '');
    for (const ln of localNames) {
      if (ln === bv.name.toLowerCase() || ln.replace(/^microsoft\s+/, '') === clean) return false;
    }
    return true;
  });
  return [...backend, ...browser];
}

function speakWithBrowserIfSelected(state) {
  const s = state.settings;
  if (!s.voiceName || !s.voiceName.startsWith('browser:')) return;
  if (!window.speechSynthesis || typeof SpeechSynthesisUtterance !== 'function') return;
  const log = state.guidance && state.guidance.speechLog;
  if (!log || !log.length) return;
  const latest = log[log.length - 1];
  const key = `${latest.time}|${latest.text}`;
  if (key === lastSpokenKey) return;
  lastSpokenKey = key;
  if (!s.enabled && latest.category !== 'test') return;

  const targetName = s.voiceName.slice('browser:'.length);
  const voices = window.speechSynthesis.getVoices() || [];
  const match = voices.find((v) => v.name === targetName);
  const utt = new SpeechSynthesisUtterance(latest.text);
  utt.lang = s.language === 'en' ? 'en-US' : 'es-ES';
  utt.rate = s.rate || 1.0;
  utt.volume = s.volume != null ? s.volume : 0.9;
  if (match) utt.voice = match;
  window.speechSynthesis.cancel();
  window.speechSynthesis.speak(utt);
}

function filterVoicesByLang(voices, lang) {
  const prefix = (lang || 'es').toLowerCase();
  return (voices || []).filter((v) => (v.lang || '').toLowerCase().startsWith(prefix));
}

function voiceValue(v) {
  return v.id || v.name;
}

function populateVoices(voices, selected, lang) {
  backendVoices = voices || [];
  allAvailableVoices = mergeVoices(backendVoices);
  const sel = $('voiceSelect');
  const autoLabel = (I18N[lang] || I18N.es).voiceAuto;
  const filtered = filterVoicesByLang(allAvailableVoices, lang);
  const sig = `${lang}|${filtered.map((v) => `${voiceValue(v)}:${v.source}`).join(',')}`;
  if (sig === lastVoiceSig) {
    if (sel.options[0]) sel.options[0].textContent = autoLabel;
    if (selected && filtered.some((v) => voiceValue(v) === selected)) {
      sel.value = selected;
    } else if (!selected) {
      sel.value = '';
    }
    return;
  }

  sel.innerHTML = '';
  const autoOpt = document.createElement('option');
  autoOpt.value = '';
  autoOpt.textContent = autoLabel;
  sel.appendChild(autoOpt);

  const piperGroup = filtered.filter((v) => v.source === 'piper');
  const browserGroup = filtered.filter((v) => v.source === 'browser');
  const localGroup = filtered.filter((v) => v.source !== 'piper' && v.source !== 'browser');

  const appendGroup = (label, items) => {
    if (!items.length) return;
    const grp = document.createElement('optgroup');
    grp.label = label;
    for (const v of items) {
      const opt = document.createElement('option');
      opt.value = voiceValue(v);
      opt.textContent = v.name;
      grp.appendChild(opt);
    }
    sel.appendChild(grp);
  };

  if (piperGroup.length || browserGroup.length) {
    appendGroup('Windows Local (Offline)', localGroup);
    appendGroup('Piper Neural (Offline)', piperGroup);
    appendGroup('Browser / Online', browserGroup);
  } else {
    for (const v of filtered) {
      const opt = document.createElement('option');
      opt.value = voiceValue(v);
      opt.textContent = `${v.name} (${v.lang})`;
      sel.appendChild(opt);
    }
  }

  sel.value = selected && filtered.some((v) => voiceValue(v) === selected) ? selected : '';
  lastVoiceSig = sig;
  lastVoiceLang = lang;
}

function render(state) {
  const s = saveInFlight > 0 && currentSettings ? currentSettings : state.settings;
  const t = state.telemetry;
  const g = state.guidance;
  const m = state.mapStatus;
  const lang = s.language === 'en' ? 'en' : 'es';
  const tr = I18N[lang];
  if (saveInFlight === 0) currentSettings = s;

  if (currentLang !== lang) {
    currentLang = lang;
    applyStaticI18n(lang);
  }

  const verEl = $('versionTag');
  if (verEl && state.version) {
    verEl.textContent = `v${state.version}`;
  }

  // Header connection pill
  const pill = $('connPill');
  if (state.demoActive) {
    pill.textContent = tr.connDemo;
    pill.className = 'pill pill-demo';
  } else if (t.connected) {
    pill.textContent = t.source === 'udp' ? tr.connUDP : tr.connHTTP;
    pill.className = 'pill pill-live';
  } else if (state.udpWarning) {
    pill.textContent = tr.portBusy;
    pill.className = 'pill pill-off';
  } else {
    pill.textContent = tr.connWaiting;
    pill.className = 'pill pill-off';
  }

  // Map status line
  if (m.state === 'ready') {
    $('mapStatus').textContent = tr.mapReady(m.cityCount, m.landmarkCount);
    ensureCitiesLoaded(m.cityCount);
  } else if (m.state === 'loading') {
    $('mapStatus').textContent = tr.mapLoading;
  } else if (m.state === 'error') {
    $('mapStatus').textContent = tr.mapOffline(m.error);
  } else {
    $('mapStatus').textContent = tr.mapInit;
  }

  // Power card
  $('powerLabel').textContent = s.enabled ? tr.powerOn : tr.powerOff;
  const toggleBtn = $('toggleBtn');
  toggleBtn.textContent = s.enabled ? tr.turnOff : tr.turnOn;
  toggleBtn.className = s.enabled ? 'power-btn on' : 'power-btn off';

  // Job card
  const speedBadge = $('speedBadge');
  if (t.connected) {
    speedBadge.textContent = formatSpeed(t.speedKmh, s.units);
    speedBadge.className = g.overspeeding ? 'speed-badge over' : 'speed-badge';
    $('limitValue').textContent = t.speedLimitKmh > 0 ? formatSpeed(t.speedLimitKmh, s.units) : '--';
  } else {
    speedBadge.textContent = '--';
    speedBadge.className = 'speed-badge';
    $('limitValue').textContent = '--';
  }

  if (t.connected && (t.jobDestinationCity || g.routeDestination)) {
    $('destLabel').textContent = g.routeDestination || t.jobDestinationCity;
    const parts = [];
    if (t.jobCargo) parts.push(t.jobCargo);
    if (t.jobSourceCity) parts.push(`${tr.from} ${t.jobSourceCity}`);
    if (t.jobDestinationCompany) parts.push(`@ ${t.jobDestinationCompany}`);
    $('jobMeta').textContent = parts.join(' · ') || tr.activeDelivery;
    const remMeters = t.navDistanceM > 0 ? t.navDistanceM : g.routeDistanceKm * 1000;
    $('distValue').textContent = formatDistance(remMeters, s.units);
    $('etaValue').textContent = formatEta(t.navTimeS);
  } else {
    $('destLabel').textContent = t.connected ? tr.freeRoam : tr.noActiveJob;
    $('jobMeta').textContent = t.connected ? tr.jobHintConnected : tr.jobHintDisconnected;
    $('distValue').textContent = '--';
    $('etaValue').textContent = '--';
  }

  // Next callout
  if (g.nextManeuver) {
    const label = g.nextManeuver.isExit
      ? tr.exit(g.nextManeuver.turn)
      : tr.turn(g.nextManeuver.severity, g.nextManeuver.turn);
    const dist = formatDistance(g.nextManeuver.distanceMeters, s.units);
    const lmLabel = g.nextManeuver.landmarkKind ? (tr.landmarks[g.nextManeuver.landmarkKind] || g.nextManeuver.landmarkKind) : '';
    const lm = lmLabel ? tr.byLandmark(lmLabel) : '';
    $('nextTurnText').textContent = tr.turnIn(label, dist, lm);
  } else if (!s.enabled) {
    $('nextTurnText').textContent = tr.paused;
  } else if (t.connected && g.routeError) {
    $('nextTurnText').textContent = tr.specialDestAlerts;
  } else if (t.connected) {
    $('nextTurnText').textContent = tr.freeRoamAlerts;
  } else {
    $('nextTurnText').textContent = tr.listening;
  }

  if (g.upcomingLandmark) {
    const d = formatDistance(g.upcomingLandmark.distanceMeters, s.units);
    const lmLabel = tr.landmarks[g.upcomingLandmark.kind] || g.upcomingLandmark.kind;
    $('landmarkTag').textContent = `${lmLabel} · ${d}`;
  } else {
    $('landmarkTag').textContent = '';
  }

  // Speech log
  const logEl = $('speechLog');
  logEl.innerHTML = '';
  const entries = (g.speechLog || []).slice().reverse();
  for (const e of entries) {
    const li = document.createElement('li');
    const cat = document.createElement('span');
    cat.className = `cat ${e.category}`;
    cat.textContent = e.category;
    const txt = document.createElement('span');
    txt.textContent = e.text;
    li.appendChild(cat);
    li.appendChild(txt);
    logEl.appendChild(li);
  }

  // Demo button
  const demoBtn = $('demoBtn');
  demoBtn.textContent = state.demoActive ? tr.demoStop : tr.demoStart;
  demoBtn.className = state.demoActive ? 'btn btn-secondary active' : 'btn btn-secondary';

  // Sync settings controls individually so focusing languageSelect never blocks voiceSelect updates
  const active = document.activeElement;
  if (saveInFlight === 0) {
    if (active !== $('languageSelect')) $('languageSelect').value = lang;
    if (active !== $('unitsSelect')) $('unitsSelect').value = s.units;
    if (active !== $('voiceSelect') || lang !== lastVoiceLang) {
      populateVoices(state.voices, s.voiceName, lang);
    }
    if (!active || active.type !== 'range') {
      $('volumeRange').value = s.volume;
      $('rateRange').value = s.rate;
      $('marginRange').value = s.overspeedMargin;
    }
  }
  $('volLabel').textContent = `${Math.round(s.volume * 100)}%`;
  $('rateLabel').textContent = `${s.rate.toFixed(2)}x`;
  $('marginLabel').textContent = Math.round(s.overspeedMargin);

  $('chkTurns').checked = s.turns;
  $('chkLandmarks').checked = s.landmarks;
  $('chkOverspeed').checked = s.overspeed;
  $('chkFatigue').checked = s.fatigue;
  $('chkDamage').checked = s.damage;
  $('chkParking').checked = s.parkingBrake;
  $('chkQuips').checked = s.funQuips;

  if (active !== $('gameDirInput') && s.gameDir) {
    $('gameDirInput').value = s.gameDir;
  }
  if (active !== $('manualDestInput') && g.manualDestination && !$('manualDestInput').value) {
    $('manualDestInput').value = g.manualDestination;
  }

  const mp = state.mapProcess || {};
  const pd = state.piperDownload || {};
  const statusEl = $('setupStatus');
  if (statusEl) {
    if (mp.running) statusEl.textContent = mp.step || 'Processing maps...';
    else if (pd.running) statusEl.textContent = pd.step || 'Downloading Piper...';
    else if (mp.error) statusEl.textContent = `Map error: ${mp.error}`;
    else if (pd.error) statusEl.textContent = `Piper error: ${pd.error}`;
    else if (mp.step) statusEl.textContent = mp.step;
    else if (pd.step) statusEl.textContent = pd.step;
    else statusEl.textContent = '';
  }
  $('processMapsBtn').disabled = !!mp.running;
  $('downloadPiperBtn').disabled = !!pd.running;

  speakWithBrowserIfSelected(state);
}

async function saveSettings(patch) {
  if (!currentSettings) return;
  const next = { ...currentSettings, ...patch };
  currentSettings = next;
  saveInFlight++;
  try {
    const resp = await fetch('/api/settings', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(next),
    });
    if (resp.ok) {
      const saved = await resp.json();
      currentSettings = saved;
      populateVoices(backendVoices, saved.voiceName, saved.language === 'en' ? 'en' : 'es');
    }
  } finally {
    saveInFlight = Math.max(0, saveInFlight - 1);
  }
}

$('toggleBtn').addEventListener('click', () => {
  if (window.speechSynthesis && currentSettings && currentSettings.enabled) {
    window.speechSynthesis.cancel();
  }
  fetch('/api/toggle', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
});

$('testVoiceBtn').addEventListener('click', () => {
  fetch('/api/test-voice', { method: 'POST' });
});

$('demoBtn').addEventListener('click', () => {
  fetch('/api/demo', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
});

$('languageSelect').addEventListener('change', (e) => {
  const nextLang = e.target.value;
  const filtered = filterVoicesByLang(allAvailableVoices, nextLang);
  const keepVoice = currentSettings && filtered.some((v) => voiceValue(v) === currentSettings.voiceName);
  const nextVoice = keepVoice ? currentSettings.voiceName : '';
  currentLang = nextLang;
  applyStaticI18n(nextLang);
  populateVoices(backendVoices, nextVoice, nextLang);
  saveSettings({ language: nextLang, voiceName: nextVoice });
});
$('unitsSelect').addEventListener('change', (e) => saveSettings({ units: e.target.value }));
$('voiceSelect').addEventListener('change', (e) => saveSettings({ voiceName: e.target.value }));
$('volumeRange').addEventListener('input', (e) => {
  $('volLabel').textContent = `${Math.round(parseFloat(e.target.value) * 100)}%`;
});
$('rateRange').addEventListener('input', (e) => {
  $('rateLabel').textContent = `${parseFloat(e.target.value).toFixed(2)}x`;
});
$('marginRange').addEventListener('input', (e) => {
  $('marginLabel').textContent = Math.round(parseFloat(e.target.value));
});
$('volumeRange').addEventListener('change', (e) => saveSettings({ volume: parseFloat(e.target.value) }));
$('rateRange').addEventListener('change', (e) => saveSettings({ rate: parseFloat(e.target.value) }));
$('marginRange').addEventListener('change', (e) => saveSettings({ overspeedMargin: parseFloat(e.target.value) }));

$('chkTurns').addEventListener('change', (e) => saveSettings({ turns: e.target.checked }));
$('chkLandmarks').addEventListener('change', (e) => saveSettings({ landmarks: e.target.checked }));
$('chkOverspeed').addEventListener('change', (e) => saveSettings({ overspeed: e.target.checked }));
$('chkFatigue').addEventListener('change', (e) => saveSettings({ fatigue: e.target.checked }));
$('chkDamage').addEventListener('change', (e) => saveSettings({ damage: e.target.checked }));
$('chkParking').addEventListener('change', (e) => saveSettings({ parkingBrake: e.target.checked }));
$('chkQuips').addEventListener('change', (e) => saveSettings({ funQuips: e.target.checked }));

$('setDestBtn').addEventListener('click', () => {
  const city = ($('manualDestInput').value || '').trim();
  fetch('/api/destination', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ city }),
  });
});

$('clearDestBtn').addEventListener('click', () => {
  $('manualDestInput').value = '';
  fetch('/api/destination', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ city: '' }),
  });
});

$('browseGameBtn').addEventListener('click', async () => {
  const resp = await fetch('/api/browse-folder', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ title: 'Select Euro Truck Simulator 2 / American Truck Simulator folder' }),
  });
  if (resp.ok) {
    const data = await resp.json();
    if (data.path) {
      $('gameDirInput').value = data.path;
      saveSettings({ gameDir: data.path });
    }
  }
});

$('processMapsBtn').addEventListener('click', async () => {
  const gameDir = ($('gameDirInput').value || '').trim();
  const resp = await fetch('/api/maps/process', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ gameDir }),
  });
  if (!resp.ok) {
    const err = await resp.json().catch(() => ({}));
    $('setupStatus').textContent = err.error || 'Failed to start map processing';
  }
});

$('downloadPiperBtn').addEventListener('click', async () => {
  const resp = await fetch('/api/piper/download', { method: 'POST' });
  if (!resp.ok) {
    const err = await resp.json().catch(() => ({}));
    $('setupStatus').textContent = err.error || 'Failed to start Piper download';
  }
});

function connectEvents() {
  const es = new EventSource('/api/events');
  es.onmessage = (ev) => {
    try { render(JSON.parse(ev.data)); } catch {}
  };
  es.onerror = () => {
    es.close();
    setTimeout(connectEvents, 1500);
  };
}

if (window.speechSynthesis && typeof window.speechSynthesis.addEventListener === 'function') {
  window.speechSynthesis.addEventListener('voiceschanged', () => {
    if (currentSettings) populateVoices(backendVoices, currentSettings.voiceName, currentLang);
  });
}

applyStaticI18n('es');
fetch('/api/state').then((r) => r.json()).then(render).catch(() => {});
if (!window.location.search.includes('static=1')) {
  connectEvents();
}
