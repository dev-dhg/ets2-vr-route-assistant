package guidance

import (
	"math"
	"testing"

	"vr-route-assistant/internal/geo"
	"vr-route-assistant/internal/mapdata"
)

func TestClassifyTurn(t *testing.T) {
	cases := []struct {
		delta float64
		turn  string
		sev   string
	}{
		{30, "right", "slight"},
		{-35, "left", "slight"},
		{75, "right", "turn"},
		{-80, "left", "turn"},
		{120, "right", "sharp"},
		{-135, "left", "sharp"},
	}
	for _, tc := range cases {
		turn, sev := ClassifyTurn(tc.delta)
		if turn != tc.turn || sev != tc.sev {
			t.Errorf("ClassifyTurn(%v) = (%s, %s), want (%s, %s)", tc.delta, turn, sev, tc.turn, tc.sev)
		}
	}
}

func TestBuildManeuversAndLandmarkSide(t *testing.T) {
	// North straight, right bend east, then straight with a fuel station on the right.
	path := []float64{
		0, 0,
		0, 200,
		0, 230,
		20, 250,
		50, 260,
		600, 260,
	}
	maneuvers := BuildManeuvers(path, nil)
	if len(maneuvers) != 1 {
		t.Fatalf("expected 1 maneuver, got %d: %+v", len(maneuvers), maneuvers)
	}
	if maneuvers[0].Turn != "right" {
		t.Fatalf("expected right turn, got %+v", maneuvers[0])
	}

	// Attach nearby landmark to maneuver.
	lms := []mapdata.Landmark{
		{Kind: "fuel", X: 25, Y: 255},
		{Kind: "toll", X: 400, Y: 245}, // right side (south) of eastbound segment
	}
	AttachLandmarksToManeuvers(maneuvers, path, lms)
	if maneuvers[0].LandmarkKind != "fuel" {
		t.Fatalf("expected fuel attached to maneuver, got %q", maneuvers[0].LandmarkKind)
	}

	// Scan upcoming landmark ahead on route: fuel is closer at 100 m, toll is ahead on the right from 300 m.
	upFuel := ScanUpcomingLandmarks(path, lms, 100, 120, 500, 80)
	if upFuel == nil || upFuel.Kind != "fuel" {
		t.Fatalf("expected fuel at travelled=100, got %+v", upFuel)
	}
	up := ScanUpcomingLandmarks(path, lms, 300, 120, 500, 80)
	if up == nil || up.Kind != "toll" || up.Side != "right" {
		t.Fatalf("expected toll on right at travelled=300, got %+v", up)
	}

	// Direct SideOfPath check for north-facing pose.
	northPose := geo.Pose{X: 0, Y: 0, Bearing: 0}
	if got := SideOfPath(northPose, 20, 10); got != "right" {
		t.Errorf("SideOfPath right = %q", got)
	}
	if got := SideOfPath(northPose, -20, 10); got != "left" {
		t.Errorf("SideOfPath left = %q", got)
	}
	if got := SideOfPath(northPose, 0, 10); got != "ahead" {
		t.Errorf("SideOfPath ahead = %q", got)
	}
	if math.Abs(BearingDeltaDegrees(0, math.Pi/2)-90) > 1e-6 {
		t.Errorf("BearingDeltaDegrees mismatch")
	}
}
