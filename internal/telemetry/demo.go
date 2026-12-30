package telemetry

import (
	"math"
	"sync"
	"time"

	"vr-route-assistant/internal/geo"
)

// DemoLandmark describes a roadside landmark along the simulated demo route.
type DemoLandmark struct {
	Kind string
	X    float64
	Y    float64
}

// DemoDriver emits a synthetic ETS2 drive with turns, a fuel station, a toll gate, a rail crossing,
// and a brief overspeed section so users can test voice guidance without launching the game.
type DemoDriver struct {
	mu        sync.Mutex
	active    bool
	startedAt time.Time
	path      []float64
	roadTypes []string
	landmarks []DemoLandmark
	totalM    float64
}

func NewDemoDriver() *DemoDriver {
	// Path in plane meters: long straight north (with early overspeed), right turn, long straight east
	// past well-spaced fuel & rail crossing landmarks, left turn north past toll gate.
	path := []float64{
		0, 0,
		0, 600,
		0, 650,
		40, 690,
		100, 700,
		1250, 700,
		1300, 740,
		1310, 800,
		1310, 1600,
	}
	roadTypes := make([]string, len(path)/2-1)
	for i := range roadTypes {
		roadTypes[i] = "local"
	}
	landmarks := []DemoLandmark{
		{Kind: "fuel", X: 520, Y: 682},         // right side along eastbound straight
		{Kind: "railcrossing", X: 960, Y: 700}, // well past fuel station
		{Kind: "toll", X: 1310, Y: 1300},       // on final northbound stretch
	}
	return &DemoDriver{
		path:      path,
		roadTypes: roadTypes,
		landmarks: landmarks,
		totalM:    geo.PathLength(path),
	}
}

func (d *DemoDriver) Start(now time.Time) {
	d.mu.Lock()
	d.active = true
	d.startedAt = now
	d.mu.Unlock()
}

func (d *DemoDriver) Stop() {
	d.mu.Lock()
	d.active = false
	d.mu.Unlock()
}

func (d *DemoDriver) Active() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.active
}

func (d *DemoDriver) Path() ([]float64, []string, []DemoLandmark) {
	return d.path, d.roadTypes, d.landmarks
}

func (d *DemoDriver) Sample(now time.Time) (Snapshot, bool) {
	d.mu.Lock()
	if !d.active {
		d.mu.Unlock()
		return Snapshot{}, false
	}
	elapsed := now.Sub(d.startedAt).Seconds()
	d.mu.Unlock()

	// Drive at ~22 m/s (~79 km/h), briefly overspeeding early on the opening straight so alerts stay spaced out.
	const speedMps = 22.0
	dist := elapsed * speedMps
	if dist > d.totalM {
		dist = d.totalM
	}
	pose, _ := geo.PointAtDistance(d.path, dist)
	speedKmh := 74.0
	limitKmh := 80.0
	if dist >= 130 && dist <= 240 {
		speedKmh = 92.0
		limitKmh = 80.0
	} else if dist >= d.totalM {
		speedKmh = 0
	}
	remaining := math.Max(0, d.totalM-dist)
	return Snapshot{
		Connected:             true,
		Source:                "demo",
		Timestamp:             now,
		TruckConnected:        true,
		SpeedKmh:              speedKmh,
		SpeedLimitKmh:         limitKmh,
		RPM:                   1350,
		Gear:                  10,
		DisplayedGear:         10,
		Throttle:              0.45,
		PosX:                  0,
		PosY:                  0,
		PosZ:                  0,
		Heading:               pose.Bearing,
		NavDistanceM:          remaining,
		NavTimeS:              remaining / speedMps,
		RestStopMinutes:       210,
		MandatoryBreakMinutes: 210,
		JobCargo:              "VR Test Cargo (Electronics)",
		JobSourceCity:         "Frankfurt",
		JobDestinationCity:    "Berlin (Demo)",
		JobDestinationCompany: "EuroGoodies",
		JobIsCargoLoaded:      true,
		OnJob:                 true,
		HasPlanePos:           true,
		PlaneX:                pose.X,
		PlaneY:                pose.Y,
	}, true
}
