package main

import (
	"errors"
	"math"
	"strings"
)

type coordinate [2]float64

type feature struct {
	Type       string `json:"type"`
	Properties struct {
		Nav      *junction `json:"nav,omitempty"`
		WayID    *int64    `json:"osm_way_id"`
		Name     string    `json:"name"`
		Distance *float64  `json:"distance"`
	} `json:"properties"`
	Geometry struct {
		Type        string       `json:"type"`
		Coordinates [][]*float64 `json:"coordinates"`
	} `json:"geometry"`
}

type route struct {
	Type     string    `json:"type"`
	Features []feature `json:"features"`
}

type maneuver struct {
	Action      string     `json:"action"`
	Instruction string     `json:"instruction"`
	Road        string     `json:"road"`
	Distance    float64    `json:"distance"`
	At          coordinate `json:"at"`
	First       int        `json:"first"`
	Last        int        `json:"last"`
}

const rad = math.Pi / 180

func displacement(p, q coordinate) (float64, float64) {
	return math.Remainder(q[0]-p[0], 360) * math.Cos((p[1]+q[1])*rad/2), q[1] - p[1]
}
func metres(p, q coordinate) float64 {
	x, y := displacement(p, q)
	return math.Hypot(x, y) * 6371000 * rad
}

// Ignore duplicate vertices and sample the approach/departure separately.
// A bend inside a LineString alone is not evidence of an intersection.
func bearing(pts []coordinate, end bool) float64 {
	first, d := 0, 1
	if end {
		first, d = len(pts)-1, -1
	}
	base, q := pts[first], pts[first]
	for i := first + d; i >= 0 && i < len(pts); i += d {
		dist := metres(base, pts[i])
		if dist < 0.1 {
			continue
		}
		q = pts[i]
		if dist >= 12 {
			break
		}
	}
	x, y := displacement(base, q)
	if end {
		x, y = -x, -y
	}
	return math.Mod(math.Atan2(x, y)/rad+360, 360)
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

var phrases = map[string]string{
	"left": "左转", "right": "右转", "slightLeft": "向左前方行进", "slightRight": "向右前方行进",
	"sharpLeft": "向左急转", "sharpRight": "向右急转", "straight": "直行", "uturn": "掉头",
	"arrive": "到达终点", "approach": "前往终点附近",
}

func describe(action, road string, heading float64) string {
	if action == "depart" {
		compass := [...]string{"北", "东北", "东", "东南", "南", "西南", "西", "西北"}
		prefix := ""
		if road != "" {
			prefix = "沿" + road
		}
		return prefix + "向" + compass[int(math.Round(heading/45))%8] + "出发"
	}
	if road != "" && action != "approach" {
		return phrases[action] + "进入" + road
	}
	return phrases[action]
}

func build(fc route) ([]maneuver, error) {
	if fc.Type != "FeatureCollection" || len(fc.Features) == 0 {
		return nil, errors.New("需要非空路线 FeatureCollection")
	}
	var list []maneuver
	var finish coordinate
	var lastWay int64
	var lastBearing, pending float64
	for i, f := range fc.Features {
		raw, props := f.Geometry.Coordinates, f.Properties
		if f.Type != "Feature" || f.Geometry.Type != "LineString" || len(raw) == 0 || props.Distance == nil || *props.Distance < 0 || *props.Distance > 1e8 {
			return nil, errors.New("每段需要 LineString 和有效的 distance")
		}
		pts := make([]coordinate, len(raw))
		for j, p := range raw {
			if len(p) < 2 || p[0] == nil || p[1] == nil || math.Abs(*p[0]) > 180 || math.Abs(*p[1]) > 90 {
				return nil, errors.New("坐标超出 WGS84 范围")
			}
			pts[j] = coordinate{*p[0], *p[1]}
		}
		if i > 0 && metres(finish, pts[0]) > 3 {
			return nil, errors.New("相邻路段未连接，请按行进方向提供折线")
		}
		finish = pts[len(pts)-1]
		way := int64(-1)
		if props.WayID != nil {
			way = *props.WayID
		}
		road := strings.TrimSpace(props.Name)
		distance := *props.Distance
		var last *maneuver
		if len(list) > 0 {
			last = &list[len(list)-1]
		}
		moving := false
		for _, p := range pts[1:] {
			if metres(pts[0], p) >= 0.1 {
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
			list = append(list, maneuver{action, describe(action, road, heading), road, distance + pending, pts[0], first, i})
			pending = 0
		}
		lastWay, lastBearing = way, bearing(pts, true)
	}
	if pending > 0 {
		p := fc.Features[0].Geometry.Coordinates[0]
		list = append(list, maneuver{"approach", phrases["approach"], "", pending, coordinate{*p[0], *p[1]}, 0, len(fc.Features) - 1})
	}
	return append(list, maneuver{"arrive", phrases["arrive"], "", 0, finish, -1, -1}), nil
}
