package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Settings holds persisted user preferences for VR Route Assistant.
type Settings struct {
	Enabled         bool    `json:"enabled"`
	Language        string  `json:"language"`        // "en" or "es"
	Units           string  `json:"units"`           // "metric" or "imperial"
	VoiceName       string  `json:"voiceName"`       // empty = auto-select by language
	Volume          float64 `json:"volume"`          // 0.0 .. 1.0
	Rate            float64 `json:"rate"`            // 0.6 .. 1.5
	OverspeedMargin float64 `json:"overspeedMargin"` // km/h above limit before warning
	Turns           bool    `json:"turns"`
	Landmarks       bool    `json:"landmarks"`
	Overspeed       bool    `json:"overspeed"`
	Fatigue         bool    `json:"fatigue"`
	Damage          bool    `json:"damage"`
	ParkingBrake    bool    `json:"parkingBrake"`
	FunQuips        bool    `json:"funQuips"`
	MapDataDir      string  `json:"mapDataDir"`
	GameDir         string  `json:"gameDir"`
}

func Default() Settings {
	return Settings{
		Enabled:         true,
		Language:        "es",
		Units:           "metric",
		VoiceName:       "",
		Volume:          0.9,
		Rate:            1.0,
		OverspeedMargin: 5,
		Turns:           true,
		Landmarks:       true,
		Overspeed:       true,
		Fatigue:         true,
		Damage:          true,
		ParkingBrake:    true,
		FunQuips:        true,
		MapDataDir:      "",
	}
}

func (s Settings) Normalize() Settings {
	if s.Language != "en" {
		s.Language = "es"
	}
	if s.Units != "imperial" {
		s.Units = "metric"
	}
	if s.Volume < 0 {
		s.Volume = 0
	} else if s.Volume > 1 {
		s.Volume = 1
	}
	if s.Rate < 0.6 {
		s.Rate = 0.6
	} else if s.Rate > 1.5 {
		s.Rate = 1.5
	}
	if s.OverspeedMargin < 0 {
		s.OverspeedMargin = 0
	} else if s.OverspeedMargin > 40 {
		s.OverspeedMargin = 40
	}
	return s
}

func DefaultPath() string {
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "VRRouteAssistant", "config.json")
	}
	return "vr-route-assistant.config.json"
}

type Store struct {
	mu       sync.RWMutex
	path     string
	settings Settings
}

func Load(path string) *Store {
	if path == "" {
		path = DefaultPath()
	}
	s := &Store{
		path:     path,
		settings: Default(),
	}
	data, err := os.ReadFile(path)
	if err == nil {
		loaded := Default()
		if err := json.Unmarshal(data, &loaded); err == nil {
			s.settings = loaded.Normalize()
		}
	}
	return s
}

func (s *Store) Get() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

func (s *Store) Update(next Settings) (Settings, error) {
	next = next.Normalize()
	s.mu.Lock()
	s.settings = next
	path := s.path
	s.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return next, err
	}
	encoded, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return next, err
	}
	return next, os.WriteFile(path, encoded, 0o644)
}

func (s *Store) SetEnabled(enabled bool) (Settings, error) {
	cur := s.Get()
	cur.Enabled = enabled
	return s.Update(cur)
}
