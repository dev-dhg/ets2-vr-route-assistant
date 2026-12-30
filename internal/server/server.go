package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"sync"
	"time"

	"vr-route-assistant/internal/config"
	"vr-route-assistant/internal/guidance"
	"vr-route-assistant/internal/mapdata"
	"vr-route-assistant/internal/setup"
	"vr-route-assistant/internal/telemetry"
	"vr-route-assistant/internal/tts"
	"vr-route-assistant/internal/version"
)

// StatePayload is sent to the WebView UI on GET /api/state and over SSE /api/events.
type StatePayload struct {
	Version       string             `json:"version"`
	Settings      config.Settings    `json:"settings"`
	Telemetry     telemetry.Snapshot `json:"telemetry"`
	Guidance      guidance.ViewState `json:"guidance"`
	MapStatus     mapdata.Status     `json:"mapStatus"`
	Voices        []tts.VoiceInfo    `json:"voices"`
	DemoActive    bool               `json:"demoActive"`
	UDPWarning    string             `json:"udpWarning,omitempty"`
	MapProcess    setup.JobStatus    `json:"mapProcess"`
	PiperDownload setup.JobStatus    `json:"piperDownload"`
}

// App coordinates the HTTP server, SSE broadcast, and actions invoked from the UI.
type App struct {
	cfg      *config.Store
	maps     *mapdata.Store
	engine   *guidance.Engine
	speaker  tts.Speaker
	receiver *telemetry.Receiver
	demo     *telemetry.DemoDriver
	mapProc  *setup.MapProcessor
	piperDL  *setup.PiperDownloader
	uiFS     fs.FS

	subMu       sync.Mutex
	subscribers map[chan []byte]struct{}
}

func New(cfg *config.Store, maps *mapdata.Store, engine *guidance.Engine, speaker tts.Speaker, receiver *telemetry.Receiver, demo *telemetry.DemoDriver, mapProc *setup.MapProcessor, piperDL *setup.PiperDownloader, uiFS fs.FS) *App {
	return &App{
		cfg:         cfg,
		maps:        maps,
		engine:      engine,
		speaker:     speaker,
		receiver:    receiver,
		demo:        demo,
		mapProc:     mapProc,
		piperDL:     piperDL,
		uiFS:        uiFS,
		subscribers: make(map[chan []byte]struct{}),
	}
}

func (a *App) Snapshot() StatePayload {
	now := time.Now()
	snap, demoActive := a.demo.Sample(now)
	if !demoActive {
		snap = a.receiver.Latest(now)
	}
	var mp, pd setup.JobStatus
	if a.mapProc != nil {
		mp = a.mapProc.Status()
	}
	if a.piperDL != nil {
		pd = a.piperDL.Status()
	}
	return StatePayload{
		Version:       version.String(),
		Settings:      a.cfg.Get(),
		Telemetry:     snap,
		Guidance:      a.engine.View(),
		MapStatus:     a.maps.Status(),
		Voices:        a.speaker.Voices(),
		DemoActive:    demoActive,
		UDPWarning:    a.receiver.PortWarning(),
		MapProcess:    mp,
		PiperDownload: pd,
	}
}

// Broadcast pushes the latest state snapshot to all connected SSE clients.
func (a *App) Broadcast() {
	data, err := json.Marshal(a.Snapshot())
	if err != nil {
		return
	}
	a.subMu.Lock()
	for ch := range a.subscribers {
		select {
		case ch <- data:
		default:
		}
	}
	a.subMu.Unlock()
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", a.handleState)
	mux.HandleFunc("GET /api/events", a.handleEvents)
	mux.HandleFunc("GET /api/cities", a.handleCities)
	mux.HandleFunc("POST /api/destination", a.handleDestination)
	mux.HandleFunc("POST /api/toggle", a.handleToggle)
	mux.HandleFunc("POST /api/settings", a.handleSettings)
	mux.HandleFunc("POST /api/test-voice", a.handleTestVoice)
	mux.HandleFunc("POST /api/demo", a.handleDemo)
	mux.HandleFunc("POST /api/browse-folder", a.handleBrowseFolder)
	mux.HandleFunc("POST /api/maps/process", a.handleProcessMaps)
	mux.HandleFunc("POST /api/piper/download", a.handleDownloadPiper)

	if a.uiFS != nil {
		mux.Handle("/", http.FileServer(http.FS(a.uiFS)))
	}
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *App) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.Snapshot())
}

func (a *App) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := make(chan []byte, 4)
	a.subMu.Lock()
	a.subscribers[ch] = struct{}{}
	a.subMu.Unlock()
	defer func() {
		a.subMu.Lock()
		delete(a.subscribers, ch)
		a.subMu.Unlock()
	}()

	// Send initial snapshot right away.
	if initData, err := json.Marshal(a.Snapshot()); err == nil {
		_, _ = fmt.Fprintf(w, "data: %s\n\n", initData)
		flusher.Flush()
	}

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case data := <-ch:
			_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		}
	}
}

func (a *App) handleToggle(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	next := !a.cfg.Get().Enabled
	if body.Enabled != nil {
		next = *body.Enabled
	}
	updated, err := a.cfg.SetEnabled(next)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !next {
		a.engine.CancelSpeech()
	}
	a.Broadcast()
	writeJSON(w, http.StatusOK, updated)
}

func (a *App) handleSettings(w http.ResponseWriter, r *http.Request) {
	next := a.cfg.Get()
	if err := json.NewDecoder(r.Body).Decode(&next); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	saved, err := a.cfg.Update(next)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !saved.Enabled {
		a.engine.CancelSpeech()
	}
	a.Broadcast()
	writeJSON(w, http.StatusOK, saved)
}

func (a *App) handleTestVoice(w http.ResponseWriter, r *http.Request) {
	spoken := a.engine.TestVoice()
	a.Broadcast()
	writeJSON(w, http.StatusOK, map[string]string{"text": spoken})
}

func (a *App) handleDemo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Active *bool `json:"active"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	start := !a.demo.Active()
	if body.Active != nil {
		start = *body.Active
	}
	if start {
		if !a.cfg.Get().Enabled {
			_, _ = a.cfg.SetEnabled(true)
		}
		a.engine.Reset()
		path, roadTypes, rawLMs := a.demo.Path()
		lms := make([]mapdata.Landmark, 0, len(rawLMs))
		for _, lm := range rawLMs {
			lms = append(lms, mapdata.Landmark{Kind: lm.Kind, X: lm.X, Y: lm.Y})
		}
		a.engine.LoadCustomRoute(&mapdata.Route{
			Destination: "Berlin (Demo)",
			DistanceKm:  2.6,
			Path:        path,
			RoadTypes:   roadTypes,
		}, lms)
		a.demo.Start(time.Now())
	} else {
		a.demo.Stop()
		a.engine.Reset()
		a.engine.CancelSpeech()
	}
	a.Broadcast()
	writeJSON(w, http.StatusOK, map[string]bool{"demoActive": a.demo.Active()})
}

func (a *App) handleCities(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.maps.Cities())
}

func (a *App) handleDestination(w http.ResponseWriter, r *http.Request) {
	var body struct {
		City string `json:"city"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	a.engine.SetManualDestination(body.City)
	a.Broadcast()
	writeJSON(w, http.StatusOK, map[string]string{"manualDestination": body.City})
}

func (a *App) handleBrowseFolder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title string `json:"title"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	path, err := setup.BrowseFolder(body.Title)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": path})
}

func (a *App) handleProcessMaps(w http.ResponseWriter, r *http.Request) {
	if a.mapProc == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "map processor unavailable"})
		return
	}
	var body struct {
		GameDir string `json:"gameDir"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.GameDir == "" {
		body.GameDir = a.cfg.Get().GameDir
	}
	if body.GameDir != "" {
		s := a.cfg.Get()
		s.GameDir = body.GameDir
		_, _ = a.cfg.Update(s)
	}
	if err := a.mapProc.Start(body.GameDir); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	a.Broadcast()
	writeJSON(w, http.StatusOK, a.mapProc.Status())
}

func (a *App) handleDownloadPiper(w http.ResponseWriter, r *http.Request) {
	if a.piperDL == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "piper downloader unavailable"})
		return
	}
	if err := a.piperDL.Start(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	a.Broadcast()
	writeJSON(w, http.StatusOK, a.piperDL.Status())
}
