package baseline

import (
	"errors"
	"math"
	"strings"

	"route-maneuvers/internal/route"
)

// Ignore duplicate vertices and sample the approach/departure separately.
// A bend inside a LineString alone is not evidence of an intersection.
func bearing(pts []route.Coordinate, end bool) float64 {
	first, d := 0, 1
	if end {
		first, d = len(pts)-1, -1
	}
	base, q := pts[first], pts[first]
	for i := first + d; i >= 0 && i < len(pts); i += d {
		dist := route.Metres(base, pts[i])
		if dist < 0.1 {
			continue
		}
		q = pts[i]
		if dist >= 12 {
			break
		}
	}
	x, y := route.Displacement(base, q)
	if end {
		x, y = -x, -y
	}
	return math.Mod(math.Atan2(x, y)/(math.Pi/180)+360, 360)
}

func classify(in, out float64) string {
	delta := math.Remainder(out-in, 360)
	angle := math.Abs(delta)
	switch {
	case angle >= 165:
		return "uturn"
	case angle >= 125:
		if delta > 0 {
			return "sharpRight"
		}
		return "sharpLeft"
	case angle >= 50:
		if delta > 0 {
			return "right"
		}
		return "left"
	case angle >= 22:
		if delta > 0 {
			return "slightRight"
		}
		return "slightLeft"
	default:
		return "straight"
	}
}

func Build(fc route.Route) ([]route.Step, error) {
	if err := fc.Validate(); err != nil {
		return nil, err
	}
	var list []route.Step
	var finish route.Coordinate
	var lastWay int64
	var lastBearing, pending float64
	for i, f := range fc.Features {
		raw, props := f.Geometry.Coordinates, f.Properties
		if !f.ValidLine() {
			return nil, errors.New("每段需要 LineString 和有效的 distance")
		}
		pts := make([]route.Coordinate, len(raw))
		for j, p := range raw {
			q, ok := p.Coordinate()
			if !ok {
				return nil, errors.New("坐标超出 WGS84 范围")
			}
			pts[j] = q
		}
		if i > 0 && route.Metres(finish, pts[0]) > 3 {
			return nil, errors.New("相邻路段未连接，请按行进方向提供折线")
		}
		finish = pts[len(pts)-1]
		way := int64(-1)
		if props.WayID != nil {
			way = *props.WayID
		}
		road := strings.TrimSpace(props.Name)
		distance := *props.Distance
		var last *route.Step
		if len(list) > 0 {
			last = &list[len(list)-1]
		}
		moving := false
		for _, p := range pts[1:] {
			if route.Metres(pts[0], p) >= 0.1 {
				moving = true
				break
			}
		}
		if !moving || (way == 0 && distance < 10) {
			if last == nil {
				pending += distance
			} else {
				last.Distance += distance
				last.Last = i
			}
			continue
		}
		heading := bearing(pts, false)
		action := "depart"
		merge := false
		if last != nil {
			action = classify(lastBearing, heading)
			if way == 0 && i == len(fc.Features)-1 {
				action = "approach"
			}
			merge = action != "uturn" && ((way > 0 && way == lastWay) || (action == "straight" && (road == "" || road == last.Road)))
		}
		if merge {
			last.Last = i
			last.Distance += distance
		} else {
			first := i
			if last == nil {
				first = 0
			}
			list = append(list, route.Step{
				Action: action, Road: road, Heading: heading, Distance: distance + pending, At: pts[0], First: first, Last: i,
			})
			pending = 0
		}
		lastWay, lastBearing = way, bearing(pts, true)
	}
	if pending > 0 {
		origin, _ := fc.Features[0].Geometry.Coordinates[0].Coordinate()
		list = append(list, route.Step{Action: "approach", Distance: pending, At: origin, Last: len(fc.Features) - 1})
	}
	return append(list, route.Step{Action: "arrive", At: finish, First: -1, Last: -1}), nil
}
