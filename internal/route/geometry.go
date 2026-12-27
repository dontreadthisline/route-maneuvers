package route

import "math"

// Point retains nulls and extra dimensions until the WGS84 pair is validated.
type Point []*float64

func (p Point) Coordinate() (Coordinate, bool) {
	if len(p) < 2 || p[0] == nil || p[1] == nil || math.Abs(*p[0]) > 180 || math.Abs(*p[1]) > 90 {
		return Coordinate{}, false
	}
	return Coordinate{*p[0], *p[1]}, true
}

const rad = math.Pi / 180

// Displacement returns the local east and north offsets in degrees.
func Displacement(p, q Coordinate) (float64, float64) {
	return math.Remainder(q[0]-p[0], 360) * math.Cos((p[1]+q[1])*rad/2), q[1] - p[1]
}

func Metres(p, q Coordinate) float64 {
	x, y := Displacement(p, q)
	return math.Hypot(x, y) * 6371000 * rad
}
