package guidance

import (
	"log"
	"math"
	"sync"
	"time"

	"vr-route-assistant/internal/config"
	"vr-route-assistant/internal/geo"
	"vr-route-assistant/internal/mapdata"
	"vr-route-assistant/internal/telemetry"
	"vr-route-assistant/internal/tts"
)

// SpeechEntry records a spoken message for the UI log.
type SpeechEntry struct {
	Time     time.Time `json:"time"`
	Category string    `json:"category"` // "turn", "landmark", "overspeed", "fatigue", "parking", "damage", "job", "arrival", "quip", "test"
	Text     string    `json:"text"`
}

// ViewState is the guidance snapshot surfaced to the UI.
type ViewState struct {
	NextManeuver     *Maneuver         `json:"nextManeuver"`
	UpcomingLandmark *UpcomingLandmark `json:"upcomingLandmark"`
	RouteDestination  string            `json:"routeDestination"`
	RouteDistanceKm   float64           `json:"routeDistanceKm"`
	RouteError        string            `json:"routeError,omitempty"`
	ManualDestination string            `json:"manualDestination,omitempty"`
	Overspeeding      bool              `json:"overspeeding"`
	SpeechLog        []SpeechEntry     `json:"speechLog"`
}

const (
	offRouteMeters      = 75.0
	routeRefreshMax     = 120 * time.Second
	stoppedSpeedMps     = 1.0
	duplicateWindow     = 20 * time.Second
	minTurnGap          = 2500 * time.Millisecond
	overspeedGrace      = 2500 * time.Millisecond
	overspeedCooldown   = 25 * time.Second
	fatigueCooldown     = 180 * time.Second
	parkingCooldown     = 15 * time.Second
	damageCooldown      = 20 * time.Second
	milestoneMeters     = 50_000.0
	maxSpeechLogEntries = 12
)

type stageRank int

const (
	rankNone stageRank = -1
	rankFar  stageRank = 0
	rankNear stageRank = 1
	rankNow  stageRank = 2
)

// Engine is the stateful VR co-pilot coordinating route calculation, maneuver staging, landmarks, and safety warnings.
type Engine struct {
	mu      sync.Mutex
	cfg     *config.Store
	maps    *mapdata.Store
	speaker tts.Speaker

	route         *mapdata.Route
	maneuvers     []Maneuver
	routeLandmarks []mapdata.Landmark
	routeDestKey   string
	manualDest     string
	routeError     string
	lastRouteCalc  time.Time

	announcedTurns     map[int]stageRank
	announcedLandmarks map[int]bool
	lastTurnSpokenAt   time.Time
	lastSpokenText     string
	lastSpokenAt       time.Time
	arrivedAnnounced   bool

	currentJobKey string
	lastCargoDmg  float64
	lastMaxWear   float64
	damageInit    bool

	overspeedSince     time.Time
	lastOverspeedAlert time.Time
	lastFatigueAlert   time.Time
	fatigueUrgentSent  bool
	lastParkingAlert   time.Time
	distanceDrivenM    float64
	lastMilestoneIdx   int
	lastPosValid       bool
	lastPlaneX         float64
	lastPlaneY         float64

	nextManeuver     *Maneuver
	upcomingLandmark *UpcomingLandmark
	overspeeding     bool
	speechLog        []SpeechEntry

	onSpeak func()
}

func NewEngine(cfg *config.Store, maps *mapdata.Store, speaker tts.Speaker) *Engine {
	return &Engine{
		cfg:                cfg,
		maps:               maps,
		speaker:            speaker,
		announcedTurns:     make(map[int]stageRank),
		announcedLandmarks: make(map[int]bool),
	}
}

func (e *Engine) SetOnSpeak(fn func()) {
	e.mu.Lock()
	e.onSpeak = fn
	e.mu.Unlock()
}

// Reset cancels active route state (e.g. when switching between Demo and Live).
func (e *Engine) Reset() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.route = nil
	e.maneuvers = nil
	e.routeLandmarks = nil
	e.routeDestKey = ""
	e.manualDest = ""
	e.routeError = ""
	e.lastRouteCalc = time.Time{}
	e.announcedTurns = make(map[int]stageRank)
	e.announcedLandmarks = make(map[int]bool)
	e.arrivedAnnounced = false
	e.currentJobKey = ""
	e.damageInit = false
	e.overspeedSince = time.Time{}
	e.overspeeding = false
	e.nextManeuver = nil
	e.upcomingLandmark = nil
	e.lastPosValid = false
}

// LoadCustomRoute injects a synthetic route and landmarks (used by Demo mode).
func (e *Engine) LoadCustomRoute(route *mapdata.Route, landmarks []mapdata.Landmark) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.route = route
	e.routeDestKey = "demo:" + route.Destination
	e.routeError = ""
	e.lastRouteCalc = time.Now()
	e.maneuvers = BuildManeuvers(route.Path, route.RoadTypes)
	e.routeLandmarks = landmarks
	AttachLandmarksToManeuvers(e.maneuvers, route.Path, landmarks)
	e.announcedTurns = make(map[int]stageRank)
	e.announcedLandmarks = make(map[int]bool)
	e.arrivedAnnounced = false
}

// View returns a copy of the current guidance state for the UI.
func (e *Engine) View() ViewState {
	e.mu.Lock()
	defer e.mu.Unlock()
	v := ViewState{
		Overspeeding:      e.overspeeding,
		RouteError:        e.routeError,
		ManualDestination: e.manualDest,
		SpeechLog:         make([]SpeechEntry, len(e.speechLog)),
	}
	copy(v.SpeechLog, e.speechLog)
	if e.nextManeuver != nil {
		m := *e.nextManeuver
		v.NextManeuver = &m
	}
	if e.upcomingLandmark != nil {
		lm := *e.upcomingLandmark
		v.UpcomingLandmark = &lm
	}
	if e.route != nil {
		v.RouteDestination = e.route.Destination
		v.RouteDistanceKm = e.route.DistanceKm
	}
	return v
}

// TestVoice speaks a sample turn prompt regardless of telemetry state.
func (e *Engine) TestVoice() string {
	settings := e.cfg.Get()
	sample := Maneuver{Turn: "left", Severity: "turn", LandmarkKind: "fuel"}
	text := TurnAnnouncement(settings.Language, sample, 300, settings.Units)
	e.speakNow("test", text, settings, true)
	return text
}

// SetManualDestination overrides the routing target (empty string clears override and resumes active job routing).
func (e *Engine) SetManualDestination(city string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.manualDest = city
	e.route = nil
	e.maneuvers = nil
	e.routeLandmarks = nil
	e.routeDestKey = ""
	e.routeError = ""
	e.lastRouteCalc = time.Time{}
	e.announcedTurns = make(map[int]stageRank)
	e.announcedLandmarks = make(map[int]bool)
	e.arrivedAnnounced = false
	e.nextManeuver = nil
	e.upcomingLandmark = nil
}

// CancelSpeech cancels any queued TTS immediately (called when master toggle turns OFF).
func (e *Engine) CancelSpeech() {
	if e.speaker != nil {
		e.speaker.Cancel()
	}
}

func (e *Engine) speakNow(category, text string, settings config.Settings, urgent bool) {
	if text == "" {
		return
	}
	entry := SpeechEntry{Time: time.Now(), Category: category, Text: text}
	e.speechLog = append(e.speechLog, entry)
	if len(e.speechLog) > maxSpeechLogEntries {
		e.speechLog = e.speechLog[len(e.speechLog)-maxSpeechLogEntries:]
	}
	e.lastSpokenText = text
	e.lastSpokenAt = entry.Time
	cb := e.onSpeak

	if e.speaker != nil && !(len(settings.VoiceName) >= 8 && settings.VoiceName[:8] == "browser:") {
		e.speaker.Speak(text, tts.Options{
			Language: settings.Language,
			Voice:    settings.VoiceName,
			Volume:   settings.Volume,
			Rate:     settings.Rate,
			Urgent:   urgent,
		})
	}
	if cb != nil {
		go cb()
	}
}

// Update advances the guidance state machine for a single telemetry snapshot.
func (e *Engine) Update(snap telemetry.Snapshot, now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()

	settings := e.cfg.Get()
	if !snap.Connected || snap.Paused {
		e.overspeedSince = time.Time{}
		e.overspeeding = false
		return
	}

	px, py := snap.PlaneX, snap.PlaneY
	if !snap.HasPlanePos {
		px, py = geo.GameToPlane(snap.PosX, snap.PosZ)
	}
	speedMps := snap.SpeedKmh / 3.6
	parked := speedMps < stoppedSpeedMps

	// Track distance driven for clean milestone quips.
	if e.lastPosValid {
		step := math.Hypot(px-e.lastPlaneX, py-e.lastPlaneY)
		if step > 0.5 && step < 500 {
			e.distanceDrivenM += step
		}
	}
	e.lastPlaneX, e.lastPlaneY, e.lastPosValid = px, py, true

	// Detect job start.
	if snap.OnJob && snap.JobDestinationCity != "" {
		jobKey := snap.JobDestinationCity + "|" + snap.JobCargo + "|" + snap.JobSourceCity
		if jobKey != e.currentJobKey {
			e.currentJobKey = jobKey
			e.arrivedAnnounced = false
			e.damageInit = false
			if settings.Enabled {
				e.speakNow("job", JobStartText(settings.Language, snap.JobCargo, snap.JobDestinationCity, settings.FunQuips), settings, false)
			}
		}
	} else {
		e.currentJobKey = ""
		e.routeError = ""
	}

	// Ensure route is calculated for manual destination or active job (live mode only; demo injects custom route).
	targetDest := e.manualDest
	if targetDest == "" && snap.OnJob {
		targetDest = snap.JobDestinationCity
	}
	if snap.Source != "demo" && targetDest != "" && e.maps != nil && e.maps.Ready() {
		destKey := targetDest
		needRoute := e.route == nil || e.routeDestKey != destKey
		if !needRoute && now.Sub(e.lastRouteCalc) >= routeRefreshMax {
			needRoute = true
		}
		if !needRoute && e.route != nil && len(e.route.Path) >= 4 {
			if geo.DistanceToPath(e.route.Path, px, py) > offRouteMeters {
				needRoute = true
			}
		}
		if needRoute {
			e.lastRouteCalc = now
			route, err := e.maps.RouteToCity(snap.PosX, snap.PosZ, destKey)
			if err != nil {
				e.routeError = err.Error()
				log.Printf("guidance: route to %q failed: %v", destKey, err)
			} else {
				e.routeError = ""
				e.route = route
				e.routeDestKey = destKey
				e.maneuvers = BuildManeuvers(route.Path, route.RoadTypes)
				totalLen := geo.PathLength(route.Path)
				e.routeLandmarks = e.maps.QueryLandmarksAlong(route.Path, 0, totalLen, 150)
				AttachLandmarksToManeuvers(e.maneuvers, route.Path, e.routeLandmarks)
				e.announcedTurns = make(map[int]stageRank)
				e.announcedLandmarks = make(map[int]bool)
			}
		}
	}

	// Compute live maneuver and landmark projections.
	var nextM *Maneuver
	var upcomingLM *UpcomingLandmark
	if e.route != nil && len(e.route.Path) >= 4 {
		travelled := geo.ProjectOnPath(e.route.Path, px, py)
		totalLen := geo.PathLength(e.route.Path)
		nextM = NextManeuver(e.maneuvers, travelled)
		upcomingLM = ScanUpcomingLandmarks(e.route.Path, e.routeLandmarks, travelled, 120, 500, 80)

		// Arrival detection.
		if totalLen > 100 && totalLen-travelled <= 45 && !e.arrivedAnnounced {
			e.arrivedAnnounced = true
			if settings.Enabled {
				e.speakNow("arrival", ArrivalText(settings.Language, settings.FunQuips), settings, false)
			}
		}
	}
	e.nextManeuver = nextM
	e.upcomingLandmark = upcomingLM

	// Overspeed state (updated even when muted so the UI badge still highlights).
	limit := snap.SpeedLimitKmh
	isOver := limit > 15 && snap.SpeedKmh > limit+settings.OverspeedMargin
	e.overspeeding = isOver
	if isOver {
		if e.overspeedSince.IsZero() {
			e.overspeedSince = now
		}
	} else {
		e.overspeedSince = time.Time{}
	}

	// If master switch is OFF, stop before emitting any speech.
	if !settings.Enabled {
		return
	}

	// 1. Urgent safety: parking brake still engaged while applying throttle.
	if settings.ParkingBrake && snap.ParkingBrake && snap.Throttle > 0.25 && snap.SpeedKmh < 2 {
		if now.Sub(e.lastParkingAlert) >= parkingCooldown {
			e.lastParkingAlert = now
			e.speakNow("parking", ParkingBrakeText(settings.Language), settings, true)
			return
		}
	}

	// 2. Cargo / truck damage spike alert.
	maxWear := snap.MaxWear()
	if !e.damageInit {
		e.lastCargoDmg = snap.CargoDamage
		e.lastMaxWear = maxWear
		e.damageInit = true
	} else {
		cargoHit := snap.CargoDamage-e.lastCargoDmg >= 0.01
		truckHit := maxWear-e.lastMaxWear >= 0.02
		if cargoHit || truckHit {
			e.lastCargoDmg = snap.CargoDamage
			e.lastMaxWear = maxWear
			if settings.Damage && now.Sub(e.lastDamageAlertOrZero()) >= damageCooldown {
				e.lastSpokenAt = now
				e.speakNow("damage", DamageText(settings.Language, cargoHit), settings, true)
				return
			}
		}
	}

	// 3. Overspeed warning (after grace period + cooldown).
	if settings.Overspeed && isOver && now.Sub(e.overspeedSince) >= overspeedGrace {
		if now.Sub(e.lastOverspeedAlert) >= overspeedCooldown {
			e.lastOverspeedAlert = now
			severe := snap.SpeedKmh-limit > 15
			e.speakNow("overspeed", OverspeedText(settings.Language, snap.SpeedKmh, limit, settings.Units, severe), settings, severe)
			return
		}
	}

	// 4. Turn-by-turn guidance.
	if settings.Turns && nextM != nil {
		rank := announcementStage(nextM.DistanceMeters, speedMps)
		if rank != rankNone {
			prevRank, seen := e.announcedTurns[nextM.AtMeters]
			if !seen {
				prevRank = rankNone
			}
			if rank > prevRank {
				e.announcedTurns[nextM.AtMeters] = rank
				if rank == rankNow || now.Sub(e.lastTurnSpokenAt) >= minTurnGap {
					text := TurnAnnouncement(settings.Language, *nextM, nextM.DistanceMeters, settings.Units)
					if !(e.lastSpokenText == text && (parked || now.Sub(e.lastSpokenAt) < duplicateWindow)) {
						e.lastTurnSpokenAt = now
						e.speakNow("turn", text, settings, rank == rankNow)
						return
					}
				}
			}
		}
	}

	// 5. Upcoming landmark callout (fuel station, toll gate, border, rail crossing, rest area, service).
	if settings.Landmarks && upcomingLM != nil && !parked {
		if !e.announcedLandmarks[upcomingLM.AtMeters] && upcomingLM.DistanceMeters <= 380 {
			e.announcedLandmarks[upcomingLM.AtMeters] = true
			text := LandmarkAnnouncement(settings.Language, *upcomingLM, settings.Units)
			if text != "" {
				e.speakNow("landmark", text, settings, false)
				return
			}
		}
	}

	// 6. Driver fatigue / rest reminder.
	if settings.Fatigue && snap.RestStopMinutes > 0 && snap.RestStopMinutes <= 90 {
		urgent := snap.RestStopMinutes <= 30
		if (urgent && !e.fatigueUrgentSent) || now.Sub(e.lastFatigueAlert) >= fatigueCooldown {
			e.lastFatigueAlert = now
			if urgent {
				e.fatigueUrgentSent = true
			}
			e.speakNow("fatigue", FatigueText(settings.Language, snap.RestStopMinutes, urgent), settings, false)
			return
		}
	} else if snap.RestStopMinutes > 90 {
		e.fatigueUrgentSent = false
	}

	// 7. Fun co-pilot milestone quips every ~50 km.
	if settings.FunQuips && !parked && !isOver {
		idx := int(e.distanceDrivenM / milestoneMeters)
		if idx > e.lastMilestoneIdx {
			e.lastMilestoneIdx = idx
			e.speakNow("quip", MilestoneQuip(settings.Language, idx-1), settings, false)
		}
	}
}

func (e *Engine) lastDamageAlertOrZero() time.Time {
	for i := len(e.speechLog) - 1; i >= 0; i-- {
		if e.speechLog[i].Category == "damage" {
			return e.speechLog[i].Time
		}
	}
	return time.Time{}
}

func announcementStage(distanceMeters, speedMps float64) stageRank {
	if math.IsNaN(distanceMeters) || math.IsInf(distanceMeters, 0) || distanceMeters <= 0 {
		return rankNone
	}
	if speedMps < stoppedSpeedMps {
		switch {
		case distanceMeters <= 45:
			return rankNow
		case distanceMeters <= 100:
			return rankNear
		case distanceMeters <= 300:
			return rankFar
		default:
			return rankNone
		}
	}
	secs := distanceMeters / speedMps
	switch {
	case secs <= 1.6 || distanceMeters <= 45:
		return rankNow
	case secs <= 5:
		return rankNear
	case secs <= 12:
		return rankFar
	default:
		return rankNone
	}
}
