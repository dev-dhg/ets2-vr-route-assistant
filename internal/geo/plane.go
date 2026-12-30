package geo

import "math"

// Projection constants for the ETS2 Lambert conformal conic map projection.
const (
	EarthRadiusMeters          = 6_370_997.0
	StandardParallelOneDegrees = 37.0
	StandardParallelTwoDegrees = 65.0
	OriginLatitudeDegrees      = 50.0
	OriginLongitudeDegrees     = 15.0
	GameOffsetX                = 16_660.0
	GameOffsetY                = 4_150.0
	ExpansionSectorThresholdX  = -8
	ExpansionSectorThresholdY  = -2
	ExpansionOriginSectorX     = -8
	ExpansionOriginSectorY     = -2
	GameSectorSize             = 4_000.0
	ExpansionSectorWidth       = 31_100.0
	ExpansionSectorHeight      = 5_500.0
	ExpansionScale             = 0.75
	GameUnitToProjectionX      = 0.0001729241463
	GameUnitToProjectionY      = -0.000171570875

	MapCellSize = 4_000.0 // plane meters per spatial cell
)

var (
	deg            = math.Pi / 180.0
	phi1           = StandardParallelOneDegrees * deg
	phi2           = StandardParallelTwoDegrees * deg
	phi0           = OriginLatitudeDegrees * deg
	lambda0        = OriginLongitudeDegrees * deg
	n              = math.Log(math.Cos(phi1)/math.Cos(phi2)) / math.Log(math.Tan(math.Pi/4+phi2/2)/math.Tan(math.Pi/4+phi1/2))
	f              = math.Cos(phi1) * math.Pow(math.Tan(math.Pi/4+phi1/2), n) / n
	rho0           = EarthRadiusMeters * f / math.Pow(math.Tan(math.Pi/4+phi0/2), n)
	lengthOfDegree = EarthRadiusMeters * deg
)

// GameToPlane converts SCS game world coordinates (x, z; z grows south) to metric plane coordinates.
func GameToPlane(x, z float64) (float64, float64) {
	sx := int(math.Floor(x / GameSectorSize))
	sy := int(math.Floor(z / GameSectorSize))
	ox := x - GameOffsetX
	oy := z - GameOffsetY
	if sx <= ExpansionSectorThresholdX && sy <= ExpansionSectorThresholdY && !(sx == ExpansionOriginSectorX && sy == ExpansionOriginSectorY) {
		ox = (ox - ExpansionSectorWidth/2) * ExpansionScale
		oy = (oy - ExpansionSectorHeight/2) * ExpansionScale
	}
	return ox * GameUnitToProjectionX * lengthOfDegree, oy * GameUnitToProjectionY * lengthOfDegree
}

// PlaneToGame converts metric plane coordinates back to SCS game x/z coordinates.
func PlaneToGame(x, y float64) (float64, float64) {
	ox := x / (GameUnitToProjectionX * lengthOfDegree)
	oy := y / (GameUnitToProjectionY * lengthOfDegree)
	gx := ox + GameOffsetX
	gz := oy + GameOffsetY
	sx := int(math.Floor(gx / GameSectorSize))
	sz := int(math.Floor(gz / GameSectorSize))
	if sx <= ExpansionSectorThresholdX && sz <= ExpansionSectorThresholdY && !(sx == ExpansionSectorThresholdX && sz == ExpansionSectorThresholdY) {
		gx = ox/ExpansionScale + GameOffsetX + ExpansionSectorWidth/2
		gz = oy/ExpansionScale + GameOffsetY + ExpansionSectorHeight/2
	}
	return gx, gz
}

// LonLatToPlane converts GeoJSON lon/lat (degrees) to metric plane coordinates.
func LonLatToPlane(lon, lat float64) (float64, float64) {
	rho := EarthRadiusMeters * f / math.Pow(math.Tan(math.Pi/4+lat*deg/2), n)
	theta := n * (lon*deg - lambda0)
	return rho * math.Sin(theta), rho0 - rho*math.Cos(theta)
}

// HeadingToPlaneBearing converts SCS heading (0..1, 0 = north, counter-clockwise) to plane bearing (radians, clockwise from north).
func HeadingToPlaneBearing(x, z, heading float64) float64 {
	a := heading * 2 * math.Pi
	x0, y0 := GameToPlane(x, z)
	x1, y1 := GameToPlane(x-math.Sin(a)*10, z-math.Cos(a)*10)
	return math.Atan2(x1-x0, y1-y0)
}

// PathLength returns the total length of a flat [x, y, x, y...] path in plane meters.
func PathLength(path []float64) float64 {
	total := 0.0
	for i := 2; i < len(path); i += 2 {
		total += math.Hypot(path[i]-path[i-2], path[i+1]-path[i-1])
	}
	return total
}

// BearingAtDistance returns the bearing (radians, clockwise from plane north) of the segment containing distance.
func BearingAtDistance(path []float64, distance float64) float64 {
	travelled := 0.0
	for i := 2; i < len(path); i += 2 {
		dx := path[i] - path[i-2]
		dy := path[i+1] - path[i-1]
		seg := math.Hypot(dx, dy)
		if travelled+seg >= distance || i >= len(path)-2 {
			return math.Atan2(dx, dy)
		}
		travelled += seg
	}
	return 0
}

// Pose represents an interpolated position and bearing along a flat plane path.
type Pose struct {
	X       float64
	Y       float64
	Bearing float64
}

// PointAtDistance returns the interpolated pose at distance along a flat plane path.
func PointAtDistance(path []float64, distance float64) (Pose, bool) {
	if len(path) < 4 {
		return Pose{}, false
	}
	travelled := 0.0
	for i := 2; i < len(path); i += 2 {
		dx := path[i] - path[i-2]
		dy := path[i+1] - path[i-1]
		seg := math.Hypot(dx, dy)
		if seg <= 0 {
			continue
		}
		if travelled+seg >= distance {
			ratio := (distance - travelled) / seg
			if ratio < 0 {
				ratio = 0
			} else if ratio > 1 {
				ratio = 1
			}
			return Pose{
				X:       path[i-2] + dx*ratio,
				Y:       path[i-1] + dy*ratio,
				Bearing: math.Atan2(dx, dy),
			}, true
		}
		travelled += seg
	}
	end := len(path) - 2
	return Pose{
		X:       path[end],
		Y:       path[end+1],
		Bearing: BearingAtDistance(path, math.Inf(1)),
	}, true
}

// ProjectOnPath returns the arc length of the path point closest to (px, py).
func ProjectOnPath(path []float64, px, py float64) float64 {
	if len(path) < 4 {
		return 0
	}
	travelled := 0.0
	bestMeters := 0.0
	bestDistSq := math.Inf(1)
	for i := 2; i < len(path); i += 2 {
		ax, ay := path[i-2], path[i-1]
		bx, by := path[i], path[i+1]
		dx, dy := bx-ax, by-ay
		lenSq := dx*dx + dy*dy
		if lenSq <= 0 {
			continue
		}
		t := ((px-ax)*dx + (py-ay)*dy) / lenSq
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		cx, cy := ax+dx*t, ay+dy*t
		distSq := (px-cx)*(px-cx) + (py-cy)*(py-cy)
		if distSq < bestDistSq {
			bestDistSq = distSq
			bestMeters = travelled + math.Sqrt(lenSq)*t
		}
		travelled += math.Sqrt(lenSq)
	}
	return bestMeters
}

// DistanceToPath returns the shortest perpendicular distance (plane meters) from (px, py) to path.
func DistanceToPath(path []float64, px, py float64) float64 {
	if len(path) < 4 {
		return math.Inf(1)
	}
	best := math.Inf(1)
	for i := 2; i < len(path); i += 2 {
		ax, ay := path[i-2], path[i-1]
		bx, by := path[i], path[i+1]
		dx, dy := bx-ax, by-ay
		lenSq := dx*dx + dy*dy
		if lenSq <= 0 {
			if d := math.Hypot(px-ax, py-ay); d < best {
				best = d
			}
			continue
		}
		t := ((px-ax)*dx + (py-ay)*dy) / lenSq
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		if d := math.Hypot(px-(ax+dx*t), py-(ay+dy*t)); d < best {
			best = d
		}
	}
	return best
}

// Round1 rounds a float to 1 decimal place.
func Round1(v float64) float64 {
	return math.Round(v*10) / 10
}
