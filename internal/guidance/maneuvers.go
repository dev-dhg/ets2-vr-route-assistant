package guidance

import (
	"math"

	"vr-route-assistant/internal/geo"
	"vr-route-assistant/internal/mapdata"
)

// ManeuverConfig matches src/maneuvers.js.
const (
	SampleMeters           = 10.0
	BearingWindowMeters    = 30.0
	TurnThresholdDegrees   = 25.0
	MergeStraightMeters    = 120.0
	MinimumFromStartMeters = 20.0
	MinimumFromEndMeters   = 25.0
	ExitAttachRadiusMeters = 120.0
)

// Maneuver represents a turn or exit along the active route.
type Maneuver struct {
	AtMeters       int     `json:"atMeters"`
	DistanceMeters float64 `json:"distanceMeters,omitempty"`
	Turn           string  `json:"turn"`     // "left" or "right"
	Severity       string  `json:"severity"` // "slight", "turn", or "sharp"
	IsExit         bool    `json:"isExit,omitempty"`
	PeakDelta      float64 `json:"peakDelta"`
	LandmarkKind   string  `json:"landmarkKind,omitempty"`
}

// UpcomingLandmark is a recognizable POI or hazard ahead on the active route.
type UpcomingLandmark struct {
	Kind           string  `json:"kind"`
	Side           string  `json:"side"` // "left", "right", or "ahead"
	AtMeters       int     `json:"atMeters"`
	DistanceMeters float64 `json:"distanceMeters"`
}

// BearingDeltaDegrees returns the signed bearing change in degrees; positive is clockwise (right turn).
func BearingDeltaDegrees(from, to float64) float64 {
	delta := (to - from) * (180.0 / math.Pi)
	delta = math.Mod(delta+540.0, 360.0) - 180.0
	return delta
}

// ClassifyTurn returns turn side ("left"/"right") and severity ("slight"/"turn"/"sharp").
func ClassifyTurn(deltaDegrees float64) (turn string, severity string) {
	mag := math.Abs(deltaDegrees)
	if deltaDegrees > 0 {
		turn = "right"
	} else {
		turn = "left"
	}
	switch {
	case mag >= 100:
		severity = "sharp"
	case mag >= 45:
		severity = "turn"
	default:
		severity = "slight"
	}
	return turn, severity
}

// BuildManeuvers detects ordered maneuvers along a flat plane path.
// roadTypes (optional) enables highway exit detection when transitioning from freeway -> local/divided.
func BuildManeuvers(path []float64, roadTypes []string) []Maneuver {
	total := geo.PathLength(path)
	minimum := BearingWindowMeters * 2
	if math.IsNaN(total) || math.IsInf(total, 0) || total < minimum*2 {
		return nil
	}
	var out []Maneuver
	distance := 0.0
	for distance < total-BearingWindowMeters-MinimumFromEndMeters {
		delta := BearingDeltaDegrees(
			geo.BearingAtDistance(path, distance),
			geo.BearingAtDistance(path, distance+BearingWindowMeters),
		)
		if math.Abs(delta) < TurnThresholdDegrees {
			distance += SampleMeters
			continue
		}
		peak := delta
		cursor := distance + BearingWindowMeters
		straightRun := 0.0
		for cursor < total-BearingWindowMeters {
			next := BearingDeltaDegrees(
				geo.BearingAtDistance(path, cursor),
				geo.BearingAtDistance(path, cursor+BearingWindowMeters),
			)
			if math.Abs(next) >= TurnThresholdDegrees {
				straightRun = 0
				if math.Abs(next) > math.Abs(peak) {
					peak = next
				}
			} else {
				straightRun += SampleMeters
				if straightRun >= MergeStraightMeters {
					break
				}
			}
			cursor += SampleMeters
		}
		if distance >= MinimumFromStartMeters {
			turn, sev := ClassifyTurn(peak)
			isExit := detectExit(path, roadTypes, distance, cursor)
			out = append(out, Maneuver{
				AtMeters:  int(math.Round(distance)),
				Turn:      turn,
				Severity:  sev,
				IsExit:    isExit,
				PeakDelta: geo.Round1(peak),
			})
		}
		if cursor > distance+SampleMeters {
			distance = cursor
		} else {
			distance += SampleMeters
		}
	}
	return out
}

func detectExit(path []float64, roadTypes []string, startD, endD float64) bool {
	if len(roadTypes) == 0 {
		return false
	}
	rtBefore := roadTypeAtDistance(path, roadTypes, math.Max(0, startD-40))
	rtAfter := roadTypeAtDistance(path, roadTypes, endD+40)
	return rtBefore == "freeway" && rtAfter != "" && rtAfter != "freeway"
}

func roadTypeAtDistance(path []float64, roadTypes []string, distance float64) string {
	travelled := 0.0
	for i := 2; i < len(path); i += 2 {
		segIdx := i/2 - 1
		seg := math.Hypot(path[i]-path[i-2], path[i+1]-path[i-1])
		if travelled+seg >= distance || i >= len(path)-2 {
			if segIdx >= 0 && segIdx < len(roadTypes) {
				return roadTypes[segIdx]
			}
			return ""
		}
		travelled += seg
	}
	return ""
}

// AttachLandmarksToManeuvers attaches the closest recognizable POI within 120 m of each maneuver.
func AttachLandmarksToManeuvers(maneuvers []Maneuver, path []float64, landmarks []mapdata.Landmark) {
	if len(maneuvers) == 0 || len(landmarks) == 0 || len(path) < 4 {
		return
	}
	for i := range maneuvers {
		pose, ok := geo.PointAtDistance(path, float64(maneuvers[i].AtMeters))
		if !ok {
			continue
		}
		bestKind := ""
		bestDist := ExitAttachRadiusMeters
		for _, lm := range landmarks {
			switch lm.Kind {
			case "fuel", "service", "toll", "border", "garage", "dealer":
			default:
				continue
			}
			d := math.Hypot(lm.X-pose.X, lm.Y-pose.Y)
			if d < bestDist {
				bestDist = d
				bestKind = lm.Kind
			}
		}
		maneuvers[i].LandmarkKind = bestKind
	}
}

// NextManeuver returns the next maneuver ahead of travelledMeters.
func NextManeuver(maneuvers []Maneuver, travelledMeters float64) *Maneuver {
	for i := range maneuvers {
		if float64(maneuvers[i].AtMeters) > travelledMeters {
			m := maneuvers[i]
			m.DistanceMeters = float64(m.AtMeters) - travelledMeters
			return &m
		}
	}
	return nil
}

// SideOfPath determines whether point (px, py) lies on the "left", "right", or "ahead" of a path pose.
func SideOfPath(pose geo.Pose, px, py float64) string {
	// Forward unit vector in plane (bearing clockwise from north: +Y is north, +X is east)
	fx := math.Sin(pose.Bearing)
	fy := math.Cos(pose.Bearing)
	vx := px - pose.X
	vy := py - pose.Y
	// Right vector = (fy, -fx). Dot product > 0 means right side, < 0 means left side.
	rightDot := vx*fy - vy*fx
	switch {
	case rightDot > 6:
		return "right"
	case rightDot < -6:
		return "left"
	default:
		return "ahead"
	}
}

// ScanUpcomingLandmarks returns the closest recognizable landmark within [minAhead, maxAhead] meters
// along the route and within maxLateralMeters perpendicular distance from the path.
func ScanUpcomingLandmarks(path []float64, landmarks []mapdata.Landmark, travelledMeters, minAhead, maxAhead, maxLateralMeters float64) *UpcomingLandmark {
	if len(path) < 4 || len(landmarks) == 0 {
		return nil
	}
	var best *UpcomingLandmark
	for _, lm := range landmarks {
		switch lm.Kind {
		case "fuel", "toll", "border", "railcrossing", "rest", "service":
		default:
			continue
		}
		at := geo.ProjectOnPath(path, lm.X, lm.Y)
		ahead := at - travelledMeters
		if ahead < minAhead || ahead > maxAhead {
			continue
		}
		lat := geo.DistanceToPath(path, lm.X, lm.Y)
		if lat > maxLateralMeters {
			continue
		}
		if best == nil || ahead < best.DistanceMeters {
			pose, ok := geo.PointAtDistance(path, at)
			side := "ahead"
			if ok {
				side = SideOfPath(pose, lm.X, lm.Y)
			}
			best = &UpcomingLandmark{
				Kind:           lm.Kind,
				Side:           side,
				AtMeters:       int(math.Round(at)),
				DistanceMeters: ahead,
			}
		}
	}
	return best
}
