package geo

import (
	"math"
	"testing"
)

func TestGameToPlaneRoundTrip(t *testing.T) {
	cases := [][2]float64{
		{15003.7764, -15258.3525}, // Szczecin area
		{0, 0},
		{-45000, -18000}, // Expansion sector (UK)
		{25000, 12000},
	}
	for _, tc := range cases {
		px, py := GameToPlane(tc[0], tc[1])
		gx, gz := PlaneToGame(px, py)
		if math.Abs(gx-tc[0]) > 0.01 || math.Abs(gz-tc[1]) > 0.01 {
			t.Fatalf("round-trip failed for (%v, %v): got (%v, %v)", tc[0], tc[1], gx, gz)
		}
	}
}

func TestProjectAndDistanceToPath(t *testing.T) {
	path := []float64{0, 0, 0, 100, 100, 100}
	if got := PathLength(path); math.Abs(got-200) > 1e-6 {
		t.Fatalf("PathLength = %v, want 200", got)
	}
	if got := ProjectOnPath(path, 10, 50); math.Abs(got-50) > 1e-6 {
		t.Fatalf("ProjectOnPath = %v, want 50", got)
	}
	if got := DistanceToPath(path, 10, 50); math.Abs(got-10) > 1e-6 {
		t.Fatalf("DistanceToPath = %v, want 10", got)
	}
	pose, ok := PointAtDistance(path, 150)
	if !ok || math.Abs(pose.X-50) > 1e-6 || math.Abs(pose.Y-100) > 1e-6 {
		t.Fatalf("PointAtDistance(150) = %+v, ok=%v; want (50, 100)", pose, ok)
	}
	if math.Abs(pose.Bearing-math.Pi/2) > 1e-6 {
		t.Fatalf("Bearing = %v, want pi/2 (east)", pose.Bearing)
	}
}
