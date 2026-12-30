package telemetry

import (
	"testing"
	"time"
)

func TestParseUDP(t *testing.T) {
	raw := []byte(`{
		"type":"telemetry",
		"speed_kmh":82.5,
		"speed_limit_kmh":80.0,
		"rpm":1250.0,
		"gear":11,
		"throttle":0.5,
		"brake":0.0,
		"world_position":[15003.77,46.77,-15258.35],
		"heading":0.25,
		"navigation_distance_m":12345.0,
		"navigation_time_s":600.0,
		"paused":false,
		"truck_connected":true,
		"parking_brake":false,
		"rest_stop_minutes":45,
		"mandatory_break_minutes":45,
		"wear_engine":0.02,
		"cargo_damage":0.01,
		"job_cargo":"Electronics",
		"job_source_city":"Frankfurt",
		"job_destination_city":"Berlin",
		"job_destination_company":"EuroGoodies",
		"job_is_cargo_loaded":true
	}`)
	snap, err := ParseUDP(raw, time.Now())
	if err != nil {
		t.Fatalf("ParseUDP failed: %v", err)
	}
	if !snap.Connected || snap.Source != "udp" || !snap.OnJob {
		t.Fatalf("unexpected status: %+v", snap)
	}
	if snap.JobDestinationCity != "Berlin" || snap.JobCargo != "Electronics" {
		t.Fatalf("unexpected job fields: %+v", snap)
	}
	if snap.PosX != 15003.77 || snap.PosZ != -15258.35 {
		t.Fatalf("unexpected pos: (%v, %v)", snap.PosX, snap.PosZ)
	}
	if snap.RestStopMinutes != 45 || snap.CargoDamage != 0.01 {
		t.Fatalf("unexpected fatigue/damage: rest=%d dmg=%v", snap.RestStopMinutes, snap.CargoDamage)
	}
}

func TestParseHTTP(t *testing.T) {
	raw := []byte(`{
		"game":{"connected":true,"paused":false},
		"gameplay":{"onJob":true},
		"truck":{"speed":70,"parkingBrake":false,"placement":{"x":100,"y":5,"z":-200,"heading":0.5}},
		"navigation":{"estimatedTime":300,"estimatedDistance":5000,"speedLimit":80},
		"job":{"cargo":{"name":"Timber"},"sourceCity":{"name":"Paris"},"destinationCity":{"id":"berlin","name":"Berlin"}}
	}`)
	snap, ok, err := ParseHTTP(raw, time.Now())
	if err != nil || !ok {
		t.Fatalf("ParseHTTP failed: ok=%v err=%v", ok, err)
	}
	if snap.Source != "http" || snap.JobDestinationCity != "berlin" || snap.SpeedLimitKmh != 80 {
		t.Fatalf("unexpected HTTP snapshot: %+v", snap)
	}
}
