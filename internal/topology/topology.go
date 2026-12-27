package topology

import (
	"errors"

	"route-maneuvers/internal/route"
)

func exitCount(fc route.Route, i int) int {
	n := 1
	for j := i + 1; j < len(fc.Features); j++ {
		cur := fc.Features[j].Properties.Nav
		if !cur.Roundabout {
			if cur.WayID == 0 || cur.Node < 0 {
				return 0
			}
			return n
		}
		// Count outgoing arms on the outside of the circulating road.
		for _, x := range cur.Alternatives {
			if !x.Roundabout && offset(cur.Heading, x.Heading) > 0 {
				n++
			}
		}
	}
	return 0
}

func validAngle(v float64) bool { return v >= 0 && v <= 360 }

func Build(fc route.Route) ([]route.Step, error) {
	if err := fc.Validate(); err != nil {
		return nil, err
	}
	// Validate before lookahead, including skipped zero length segments.
	for _, f := range fc.Features {
		n := f.Properties.Nav
		if n == nil || n.WayID < 0 || (n.WayID == 0 && f.Properties.WayID != nil && *f.Properties.WayID != 0) || !validAngle(n.Heading) || !validAngle(n.EndHeading) {
			return nil, errors.New("每个路段都需要有效的 nav 拓扑和方位")
		}
		for _, x := range n.Alternatives {
			if !validAngle(x.Heading) {
				return nil, errors.New("支路方位无效")
			}
		}
	}
	var result []route.Step
	var prev *route.Junction
	var end, origin route.Coordinate
	var carry float64
	for i, f := range fc.Features {
		p := f.Properties
		cur := p.Nav
		raw := f.Geometry.Coordinates
		if !f.ValidLine() {
			return nil, errors.New("无效路线段")
		}
		var at route.Coordinate
		for k, pt := range raw {
			q, ok := pt.Coordinate()
			if !ok {
				return nil, errors.New("无效坐标")
			}

			if k == 0 {
				if i > 0 && route.Metres(end, q) > 3 {
					return nil, errors.New("路线不连续")
				}
				at = q
				if i == 0 {
					origin = q
				}
			}
			end = q
		}
		distance := *p.Distance
		last := len(result) - 1
		if cur.WayID == 0 && distance < 10 || distance == 0 && (i == 0 || i == len(fc.Features)-1) {
			if last < 0 {
				carry += distance
			} else {
				result[last].Distance += distance
				result[last].Last = i
			}
			continue
		}
		action, reason := "depart", "origin"
		if prev != nil {
			action, reason = decide(prev, cur)
		}
		stay := prev != nil && common(prev.Branch, cur.Branch)
		prev = cur
		if action == "" {
			result[last].Last = i
			result[last].Distance += distance
			continue
		}
		first := i
		if last < 0 {
			at = origin
			first = 0
		}
		m := route.Step{
			Action: action, Road: label(cur.Branch), Distance: distance + carry, First: first, Last: i, At: at,
			Reason: reason, StayOn: stay, Heading: cur.Heading,
		}
		carry = 0
		if action == "roundabout" {
			m.Exit = exitCount(fc, i)
		}
		if link(cur.Branch) {
			m.Destination = cur.Destination
		}

		result = append(result, m)
	}
	if carry > 0 {
		result = append(result, route.Step{Action: "approach", Distance: carry, At: origin, Last: len(fc.Features) - 1, Reason: "short-access"})
	}
	return append(result, route.Step{Action: "arrive", At: end, First: -1, Last: -1, Reason: "destination"}), nil
}
