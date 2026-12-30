package guidance

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vr-route-assistant/internal/config"
	"vr-route-assistant/internal/mapdata"
	"vr-route-assistant/internal/telemetry"
	"vr-route-assistant/internal/tts"
)

type spySpeaker struct {
	spoken []string
	cancel int
}

func (s *spySpeaker) Speak(text string, _ tts.Options) bool {
	s.spoken = append(s.spoken, text)
	return true
}
func (s *spySpeaker) Cancel()              { s.cancel++ }
func (s *spySpeaker) Voices() []tts.VoiceInfo { return nil }
func (s *spySpeaker) Close()               {}

func newTestEngine(t *testing.T) (*Engine, *config.Store, *spySpeaker) {
	t.Helper()
	store := config.Load(filepath.Join(t.TempDir(), "config.json"))
	spy := &spySpeaker{}
	return NewEngine(store, mapdata.NewStore(), spy), store, spy
}

func TestMasterToggleMutesSpeech(t *testing.T) {
	eng, store, spy := newTestEngine(t)
	_, _ = store.SetEnabled(false)
	now := time.Now()
	eng.Update(telemetry.Snapshot{
		Connected:          true,
		Source:             "udp",
		Timestamp:          now,
		SpeedKmh:           110,
		SpeedLimitKmh:      80,
		ParkingBrake:       true,
		Throttle:           0.8,
		OnJob:              true,
		JobDestinationCity: "Berlin",
	}, now)
	if len(spy.spoken) != 0 {
		t.Fatalf("expected zero spoken messages when disabled, got %v", spy.spoken)
	}
}

func TestDefaultSpanishSpeech(t *testing.T) {
	if got := config.Default().Language; got != "es" {
		t.Fatalf("expected default language es, got %q", got)
	}
	eng, _, spy := newTestEngine(t)
	base := time.Now()
	eng.Update(telemetry.Snapshot{
		Connected:    true,
		Source:       "udp",
		SpeedKmh:     0,
		ParkingBrake: true,
		Throttle:     0.6,
	}, base)
	if len(spy.spoken) != 1 || !strings.Contains(strings.ToLower(spy.spoken[0]), "freno de mano") {
		t.Fatalf("expected Spanish parking brake alert, got %v", spy.spoken)
	}
	snap := telemetry.Snapshot{
		Connected:     true,
		Source:        "udp",
		SpeedKmh:      95,
		SpeedLimitKmh: 80,
	}
	eng.Update(snap, base.Add(1*time.Second))
	eng.Update(snap, base.Add(4*time.Second))
	if len(spy.spoken) != 2 || !strings.Contains(strings.ToLower(spy.spoken[1]), "velocidad") {
		t.Fatalf("expected Spanish overspeed alert, got %v", spy.spoken)
	}
}

func TestOverspeedGraceAndCooldown(t *testing.T) {
	eng, store, spy := newTestEngine(t)
	s := store.Get()
	s.Language = "en"
	_, _ = store.Update(s)
	base := time.Now()
	snap := telemetry.Snapshot{
		Connected:     true,
		Source:        "udp",
		SpeedKmh:      95,
		SpeedLimitKmh: 80,
	}
	eng.Update(snap, base)
	if len(spy.spoken) != 0 {
		t.Fatalf("expected no immediate overspeed alert before grace period, got %v", spy.spoken)
	}
	eng.Update(snap, base.Add(3*time.Second))
	if len(spy.spoken) != 1 || !strings.Contains(strings.ToLower(spy.spoken[0]), "speed") {
		t.Fatalf("expected overspeed alert after grace period, got %v", spy.spoken)
	}
	eng.Update(snap, base.Add(10*time.Second))
	if len(spy.spoken) != 1 {
		t.Fatalf("expected cooldown to suppress duplicate overspeed alert, got %v", spy.spoken)
	}
	eng.Update(snap, base.Add(30*time.Second))
	if len(spy.spoken) != 2 {
		t.Fatalf("expected second overspeed alert after cooldown, got %v", spy.spoken)
	}
}

func TestParkingBrakeAndDamageAlerts(t *testing.T) {
	eng, store, spy := newTestEngine(t)
	s := store.Get()
	s.Language = "en"
	_, _ = store.Update(s)
	base := time.Now()
	eng.Update(telemetry.Snapshot{
		Connected:    true,
		Source:       "udp",
		SpeedKmh:     0,
		ParkingBrake: true,
		Throttle:     0.6,
	}, base)
	if len(spy.spoken) != 1 || !strings.Contains(strings.ToLower(spy.spoken[0]), "parking brake") {
		t.Fatalf("expected parking brake alert, got %v", spy.spoken)
	}

	// Initialize baseline damage, then spike cargo damage.
	eng.Update(telemetry.Snapshot{
		Connected:   true,
		Source:      "udp",
		SpeedKmh:    60,
		CargoDamage: 0.0,
	}, base.Add(1*time.Second))
	eng.Update(telemetry.Snapshot{
		Connected:   true,
		Source:      "udp",
		SpeedKmh:    60,
		CargoDamage: 0.05,
	}, base.Add(2*time.Second))
	if len(spy.spoken) != 2 || !strings.Contains(strings.ToLower(spy.spoken[1]), "cargo") {
		t.Fatalf("expected cargo damage alert, got %v", spy.spoken)
	}
}

func TestFatigueAndArrival(t *testing.T) {
	eng, store, spy := newTestEngine(t)
	s := store.Get()
	s.Language = "en"
	_, _ = store.Update(s)
	path := []float64{0, 0, 0, 200}
	eng.LoadCustomRoute(&mapdata.Route{
		Destination: "Berlin",
		DistanceKm:  0.2,
		Path:        path,
		RoadTypes:   []string{"local"},
	}, nil)

	base := time.Now()
	eng.Update(telemetry.Snapshot{
		Connected:       true,
		Source:          "demo",
		HasPlanePos:     true,
		PlaneX:          0,
		PlaneY:          50,
		SpeedKmh:        50,
		RestStopMinutes: 25,
	}, base)
	if len(spy.spoken) != 1 || !strings.Contains(strings.ToLower(spy.spoken[0]), "rest") {
		t.Fatalf("expected fatigue alert, got %v", spy.spoken)
	}

	// Reach destination (within 45 m of end).
	eng.Update(telemetry.Snapshot{
		Connected:       true,
		Source:          "demo",
		HasPlanePos:     true,
		PlaneX:          0,
		PlaneY:          180,
		SpeedKmh:        10,
		RestStopMinutes: 25,
	}, base.Add(2*time.Second))
	if len(spy.spoken) != 2 || !strings.Contains(strings.ToLower(spy.spoken[1]), "arrived") {
		t.Fatalf("expected arrival message, got %v", spy.spoken)
	}
}

func TestManualDestinationOverride(t *testing.T) {
	eng, _, _ := newTestEngine(t)
	eng.SetManualDestination("Berlin")
	if got := eng.View().ManualDestination; got != "Berlin" {
		t.Fatalf("ManualDestination = %q, want Berlin", got)
	}
	eng.SetManualDestination("")
	if got := eng.View().ManualDestination; got != "" {
		t.Fatalf("expected cleared ManualDestination, got %q", got)
	}
}
