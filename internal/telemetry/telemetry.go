package telemetry

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	DefaultUDPAddr          = "127.0.0.1:8767"
	DefaultSecondaryUDPAddr = "127.0.0.1:8766"
	DefaultHTTPURL          = "http://127.0.0.1:31377/api/ets2/telemetry"
)

// Snapshot is the normalized telemetry state consumed by the guidance engine and UI.
type Snapshot struct {
	Connected             bool      `json:"connected"`
	Source                string    `json:"source"` // "udp", "http", "demo", or ""
	Timestamp             time.Time `json:"timestamp"`
	Paused                bool      `json:"paused"`
	TruckConnected        bool      `json:"truckConnected"`
	SpeedKmh              float64   `json:"speedKmh"`
	SpeedLimitKmh         float64   `json:"speedLimitKmh"`
	RPM                   float64   `json:"rpm"`
	Gear                  int       `json:"gear"`
	DisplayedGear         int       `json:"displayedGear"`
	Throttle              float64   `json:"throttle"`
	Brake                 float64   `json:"brake"`
	Steering              float64   `json:"steering"`
	PosX                  float64   `json:"posX"`
	PosY                  float64   `json:"posY"`
	PosZ                  float64   `json:"posZ"`
	Heading               float64   `json:"heading"`
	ParkingBrake          bool      `json:"parkingBrake"`
	NavDistanceM          float64   `json:"navDistanceM"`
	NavTimeS              float64   `json:"navTimeS"`
	RestStopMinutes       int       `json:"restStopMinutes"`
	MandatoryBreakMinutes int       `json:"mandatoryBreakMinutes"`
	WearEngine            float64   `json:"wearEngine"`
	WearTransmission      float64   `json:"wearTransmission"`
	WearCabin             float64   `json:"wearCabin"`
	WearChassis           float64   `json:"wearChassis"`
	WearWheels            float64   `json:"wearWheels"`
	CargoDamage           float64   `json:"cargoDamage"`
	JobCargo              string    `json:"jobCargo"`
	JobSourceCity         string    `json:"jobSourceCity"`
	JobDestinationCity    string    `json:"jobDestinationCity"`
	JobDestinationCompany string    `json:"jobDestinationCompany"`
	JobMarket             string    `json:"jobMarket"`
	JobPlannedDistanceKm  uint32    `json:"jobPlannedDistanceKm"`
	JobIsCargoLoaded      bool      `json:"jobIsCargoLoaded"`
	OnJob                 bool      `json:"onJob"`
	// Optional plane coordinates directly set by Demo mode (bypasses GameToPlane).
	HasPlanePos bool    `json:"-"`
	PlaneX      float64 `json:"-"`
	PlaneY      float64 `json:"-"`
}

func (s Snapshot) MaxWear() float64 {
	m := s.WearEngine
	if s.WearTransmission > m {
		m = s.WearTransmission
	}
	if s.WearCabin > m {
		m = s.WearCabin
	}
	if s.WearChassis > m {
		m = s.WearChassis
	}
	if s.WearWheels > m {
		m = s.WearWheels
	}
	return m
}

// udpPayload matches the JSON emitted by VRVoiceAssistant.dll (127.0.0.1:8766).
type udpPayload struct {
	Type                  string    `json:"type"`
	Timestamp             float64   `json:"timestamp"`
	SpeedKmh              float64   `json:"speed_kmh"`
	RPM                   float64   `json:"rpm"`
	Gear                  int       `json:"gear"`
	DisplayedGear         int       `json:"displayed_gear"`
	Throttle              float64   `json:"throttle"`
	Brake                 float64   `json:"brake"`
	Steering              float64   `json:"steering"`
	WorldPosition         []float64 `json:"world_position"`
	Heading               float64   `json:"heading"`
	NavigationDistanceM   float64   `json:"navigation_distance_m"`
	NavigationTimeS       float64   `json:"navigation_time_s"`
	SpeedLimitKmh         float64   `json:"speed_limit_kmh"`
	Paused                bool      `json:"paused"`
	TruckConnected        bool      `json:"truck_connected"`
	ParkingBrake          bool      `json:"parking_brake"`
	RestStopMinutes       *int      `json:"rest_stop_minutes"`
	MandatoryBreakMinutes *int      `json:"mandatory_break_minutes"`
	WearEngine            float64   `json:"wear_engine"`
	WearTransmission      float64   `json:"wear_transmission"`
	WearCabin             float64   `json:"wear_cabin"`
	WearChassis           float64   `json:"wear_chassis"`
	WearWheels            float64   `json:"wear_wheels"`
	CargoDamage           float64   `json:"cargo_damage"`
	JobCargo              string    `json:"job_cargo"`
	JobSourceCity         string    `json:"job_source_city"`
	JobDestinationCity    string    `json:"job_destination_city"`
	JobDestinationCompany string    `json:"job_destination_company"`
	JobMarket             string    `json:"job_market"`
	JobPlannedDistanceKm  uint32    `json:"job_planned_distance_km"`
	JobIsCargoLoaded      bool      `json:"job_is_cargo_loaded"`
}

// ParseUDP parses a JSON datagram from VRVoiceAssistant.dll into a Snapshot.
func ParseUDP(raw []byte, now time.Time) (Snapshot, error) {
	var p udpPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{
		Connected:             true,
		Source:                "udp",
		Timestamp:             now,
		Paused:                p.Paused,
		TruckConnected:        p.TruckConnected,
		SpeedKmh:              math.Abs(p.SpeedKmh),
		SpeedLimitKmh:         p.SpeedLimitKmh,
		RPM:                   p.RPM,
		Gear:                  p.Gear,
		DisplayedGear:         p.DisplayedGear,
		Throttle:              p.Throttle,
		Brake:                 p.Brake,
		Steering:              p.Steering,
		Heading:               p.Heading,
		ParkingBrake:          p.ParkingBrake,
		NavDistanceM:          p.NavigationDistanceM,
		NavTimeS:              p.NavigationTimeS,
		RestStopMinutes:       -1,
		MandatoryBreakMinutes: -1,
		WearEngine:            p.WearEngine,
		WearTransmission:      p.WearTransmission,
		WearCabin:             p.WearCabin,
		WearChassis:           p.WearChassis,
		WearWheels:            p.WearWheels,
		CargoDamage:           p.CargoDamage,
		JobCargo:              p.JobCargo,
		JobSourceCity:         p.JobSourceCity,
		JobDestinationCity:    p.JobDestinationCity,
		JobDestinationCompany: p.JobDestinationCompany,
		JobMarket:             p.JobMarket,
		JobPlannedDistanceKm:  p.JobPlannedDistanceKm,
		JobIsCargoLoaded:      p.JobIsCargoLoaded,
		OnJob:                 p.JobDestinationCity != "" || p.JobIsCargoLoaded,
	}
	if p.RestStopMinutes != nil {
		s.RestStopMinutes = *p.RestStopMinutes
	}
	if p.MandatoryBreakMinutes != nil {
		s.MandatoryBreakMinutes = *p.MandatoryBreakMinutes
	}
	if len(p.WorldPosition) >= 3 {
		s.PosX = p.WorldPosition[0]
		s.PosY = p.WorldPosition[1]
		s.PosZ = p.WorldPosition[2]
	}
	return s, nil
}

// httpPayload matches the optional HTTP telemetry companion JSON (port 31377).
type httpPayload struct {
	Game struct {
		Connected bool `json:"connected"`
		Paused    bool `json:"paused"`
	} `json:"game"`
	Gameplay struct {
		OnJob bool `json:"onJob"`
	} `json:"gameplay"`
	Truck struct {
		Speed        float64 `json:"speed"` // m/s or km/h depending on payload; companion sends m/s or km/h in speed.value
		SpeedLimit   float64 `json:"speedLimit"`
		ParkingBrake bool    `json:"parkingBrake"`
		Placement    struct {
			X       float64 `json:"x"`
			Y       float64 `json:"y"`
			Z       float64 `json:"z"`
			Heading float64 `json:"heading"`
		} `json:"placement"`
		Wear struct {
			Engine       float64 `json:"engine"`
			Transmission float64 `json:"transmission"`
			Cabin        float64 `json:"cabin"`
			Chassis      float64 `json:"chassis"`
			Wheels       float64 `json:"wheels"`
		} `json:"wear"`
	} `json:"truck"`
	Navigation struct {
		EstimatedTime     float64 `json:"estimatedTime"`
		EstimatedDistance float64 `json:"estimatedDistance"`
		SpeedLimit        float64 `json:"speedLimit"`
	} `json:"navigation"`
	Job struct {
		Cargo struct {
			Name   string  `json:"name"`
			Damage float64 `json:"damage"`
		} `json:"cargo"`
		SourceCity struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"sourceCity"`
		DestinationCity struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"destinationCity"`
		DestinationCompany struct {
			Name string `json:"name"`
		} `json:"destinationCompany"`
	} `json:"job"`
}

// ParseHTTP parses a response from the optional HTTP telemetry companion endpoint (port 31377).
func ParseHTTP(raw []byte, now time.Time) (Snapshot, bool, error) {
	var p httpPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Snapshot{}, false, err
	}
	if !p.Game.Connected {
		return Snapshot{}, false, nil
	}
	dest := p.Job.DestinationCity.ID
	if dest == "" {
		dest = p.Job.DestinationCity.Name
	}
	src := p.Job.SourceCity.Name
	if src == "" {
		src = p.Job.SourceCity.ID
	}
	limit := p.Navigation.SpeedLimit
	if limit <= 0 {
		limit = p.Truck.SpeedLimit
	}
	s := Snapshot{
		Connected:             true,
		Source:                "http",
		Timestamp:             now,
		Paused:                p.Game.Paused,
		TruckConnected:        p.Game.Connected,
		SpeedKmh:              math.Abs(p.Truck.Speed),
		SpeedLimitKmh:         limit,
		PosX:                  p.Truck.Placement.X,
		PosY:                  p.Truck.Placement.Y,
		PosZ:                  p.Truck.Placement.Z,
		Heading:               p.Truck.Placement.Heading,
		ParkingBrake:          p.Truck.ParkingBrake,
		NavDistanceM:          p.Navigation.EstimatedDistance,
		NavTimeS:              p.Navigation.EstimatedTime,
		RestStopMinutes:       -1,
		MandatoryBreakMinutes: -1,
		WearEngine:            p.Truck.Wear.Engine,
		WearTransmission:      p.Truck.Wear.Transmission,
		WearCabin:             p.Truck.Wear.Cabin,
		WearChassis:           p.Truck.Wear.Chassis,
		WearWheels:            p.Truck.Wear.Wheels,
		CargoDamage:           p.Job.Cargo.Damage,
		JobCargo:              p.Job.Cargo.Name,
		JobSourceCity:         src,
		JobDestinationCity:    dest,
		JobDestinationCompany: p.Job.DestinationCompany.Name,
		OnJob:                 p.Gameplay.OnJob || dest != "",
	}
	return s, true, nil
}

// Receiver listens on UDP 127.0.0.1:8767 (dedicated) and 127.0.0.1:8766 (legacy/fallback),
// plus polls HTTP 127.0.0.1:31377 when UDP is idle.
type Receiver struct {
	mu           sync.RWMutex
	udpAddrs     []string
	httpURL      string
	lastUDP      time.Time
	latest       Snapshot
	hasData      bool
	boundAddrs   map[string]bool
	bindErrors   map[string]string
}

func NewReceiver(udpAddr, httpURL string) *Receiver {
	if httpURL == "" {
		httpURL = DefaultHTTPURL
	}
	var addrs []string
	if udpAddr == "" {
		addrs = []string{DefaultUDPAddr, DefaultSecondaryUDPAddr}
	} else {
		addrs = append(addrs, udpAddr)
		if udpAddr == DefaultUDPAddr {
			addrs = append(addrs, DefaultSecondaryUDPAddr)
		} else if udpAddr == DefaultSecondaryUDPAddr {
			addrs = append(addrs, DefaultUDPAddr)
		}
	}
	return &Receiver{
		udpAddrs:   addrs,
		httpURL:    httpURL,
		boundAddrs: make(map[string]bool),
		bindErrors: make(map[string]string),
	}
}

func (r *Receiver) Run(ctx context.Context) {
	for _, addr := range r.udpAddrs {
		go r.runUDP(ctx, addr)
	}
	go r.runHTTPFallback(ctx)
}

// PortWarning returns a short warning only when all UDP listeners failed to bind.
func (r *Receiver) PortWarning() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.hasData || len(r.boundAddrs) > 0 || len(r.bindErrors) < len(r.udpAddrs) {
		return ""
	}
	return "UDP 8766/8767 in use"
}

func (r *Receiver) runUDP(ctx context.Context, listenAddr string) {
	addr, err := net.ResolveUDPAddr("udp", listenAddr)
	if err != nil {
		r.mu.Lock()
		r.bindErrors[listenAddr] = err.Error()
		r.mu.Unlock()
		return
	}

	var conn *net.UDPConn
	for conn == nil {
		conn, err = net.ListenUDP("udp", addr)
		if err != nil {
			r.mu.Lock()
			r.bindErrors[listenAddr] = err.Error()
			delete(r.boundAddrs, listenAddr)
			r.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
				continue
			}
		}
	}
	r.mu.Lock()
	r.boundAddrs[listenAddr] = true
	delete(r.bindErrors, listenAddr)
	r.mu.Unlock()
	defer conn.Close()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	buf := make([]byte, 8192)
	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		now := time.Now()
		snap, err := ParseUDP(buf[:n], now)
		if err != nil {
			continue
		}
		r.mu.Lock()
		r.lastUDP = now
		r.latest = snap
		r.hasData = true
		r.mu.Unlock()
	}
}

func (r *Receiver) runHTTPFallback(ctx context.Context) {
	client := &http.Client{Timeout: 800 * time.Millisecond}
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.mu.RLock()
			udpFresh := time.Since(r.lastUDP) < 3*time.Second
			r.mu.RUnlock()
			if udpFresh {
				continue
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.httpURL, nil)
			if err != nil {
				continue
			}
			resp, err := client.Do(req)
			if err != nil {
				continue
			}
			body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
			_ = resp.Body.Close()
			if err != nil || resp.StatusCode != http.StatusOK {
				continue
			}
			snap, connected, err := ParseHTTP(body, time.Now())
			if err != nil || !connected {
				continue
			}
			r.mu.Lock()
			// Double-check UDP didn't come alive while the HTTP call was in flight.
			if time.Since(r.lastUDP) >= 3*time.Second {
				r.latest = snap
				r.hasData = true
			}
			r.mu.Unlock()
		}
	}
}

// Latest returns the most recent live telemetry snapshot. If stale (>4 s), Connected is false.
func (r *Receiver) Latest(now time.Time) Snapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if !r.hasData || now.Sub(r.latest.Timestamp) > 4*time.Second {
		return Snapshot{Connected: false, RestStopMinutes: -1, MandatoryBreakMinutes: -1}
	}
	return r.latest
}
