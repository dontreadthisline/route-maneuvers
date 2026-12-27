package main

import (
	"errors"
	"math"
	"strings"
)

// Headings are in travel order, north = 0, clockwise positive.
// Alternatives are outbound and already filtered for the travel profile.
type branch struct {
	WayID       int64   `json:"way_id"`
	Name        string  `json:"name"`
	Highway     string  `json:"highway"`
	Ref         string  `json:"ref"`
	Destination string  `json:"destination"`
	Roundabout  bool    `json:"roundabout"`
	Heading     float64 `json:"heading"`
}
type junction struct {
	branch
	EndHeading   float64  `json:"end_heading"`
	Node         int64    `json:"node"`
	Profile      string   `json:"profile"`
	Alternatives []branch `json:"alternatives"`
}
type instruction struct {
	maneuver
	Reason      string `json:"reason"`
	Exit        int    `json:"exit,omitempty"`
	Destination string `json:"destination,omitempty"`
	StayOn      bool   `json:"stay_on,omitempty"`
}

func (b branch) label() string {
	if n := strings.TrimSpace(b.Name); n != "" {
		return n
	}
	return strings.TrimSpace(b.Ref)
}
func (b branch) link() bool    { return strings.HasSuffix(b.Highway, "_link") }
func (b branch) express() bool { return b.Highway == "motorway" || b.Highway == "trunk" }
func (b branch) rank() int {
	switch strings.TrimSuffix(b.Highway, "_link") {
	case "motorway":
		return 0
	case "trunk":
		return 1
	case "primary":
		return 2
	case "secondary":
		return 3
	case "tertiary":
		return 4
	case "service", "track", "parking_aisle", "driveway":
		return 6
	case "steps", "path", "footway", "cycleway", "pedestrian":
		return 7
	default:
		return 5
	}
}
func common(a, b branch) bool {
	if a.WayID != 0 && a.WayID == b.WayID || a.Name != "" && a.Name == b.Name {
		return true
	}
	if a.Ref != "" && b.Ref != "" {
		for _, ref := range strings.Split(a.Ref, ";") {
			for _, other := range strings.Split(b.Ref, ";") {
				if strings.TrimSpace(ref) != "" && strings.TrimSpace(ref) == strings.TrimSpace(other) {
					return true
				}
			}
		}
	}
	return false
}
func offset(from, to float64) float64 { return math.Remainder(to-from, 360) }

// A fork requires at least two plausible forward choices. Compare each
// branch to the chosen edge as well as to the incoming heading.
type choices struct {
	left, right, forward, better, straightest bool
	nearest                                   float64
	forwardLink, forwardMain                  bool
}

func inspect(prev, cur *junction, delta float64) choices {
	c := choices{straightest: true, nearest: 360}
	for _, x := range cur.Alternatives {
		d := offset(prev.EndHeading, x.Heading)
		separation := offset(cur.Heading, x.Heading)
		if math.Abs(d) < math.Abs(delta)-4 {
			c.straightest = false
		}
		if math.Abs(d) <= 45 {
			if x.link() {
				c.forwardLink = true
			} else if x.rank() <= 2 {
				c.forwardMain = true
			}
		}
		if math.Abs(d) <= 35 {
			c.forward = true
		}
		if math.Abs(d) <= 50 && math.Abs(separation) < math.Abs(c.nearest) {
			c.nearest = separation
		}
		if math.Abs(d) > 45 || math.Abs(delta) > 45 || math.Abs(separation) > 65 || math.Abs(separation) < 2 {
			continue
		}
		if x.rank() >= 6 && cur.rank() < 6 || x.rank() > cur.rank()+1 && !x.link() {
			continue
		}
		better := math.Abs(d)+10 < math.Abs(delta) || common(prev.branch, x) && !common(prev.branch, cur.branch)
		if better {
			c.better = true
		}
		if x.link() && !cur.link() && common(prev.branch, cur.branch) && math.Abs(delta) < 12 {
			continue
		}
		if math.Abs(delta) < 10 && math.Abs(d) > 25 && !cur.link() && !better {
			continue
		}
		if separation < 0 {
			c.left = true
		} else {
			c.right = true
		}
	}
	return c
}
func regular(delta float64) string {
	a := math.Round(math.Abs(delta))
	switch {
	case a >= 160:
		return "uturn"
	case a > 135:
		if delta > 0 {
			return "sharpRight"
		}
		return "sharpLeft"
	case a >= 45:
		if delta > 0 {
			return "right"
		}
		return "left"
	case a > 10:
		if delta > 0 {
			return "slightRight"
		}
		return "slightLeft"
	default:
		return "straight"
	}
}

func decide(prev, cur *junction) (string, string) {
	a, b := prev.branch, cur.branch
	d := offset(prev.EndHeading, b.Heading)
	abs := math.Abs(d)
	if cur.Node < 0 || b.WayID == 0 {
		return "approach", "destination-access"
	}
	if a.Roundabout && b.Roundabout {
		return "", "ring-continuation"
	}
	if b.Roundabout {
		return "roundabout", "ring-entry"
	}
	if a.Roundabout {
		return "exitRoundabout", "ring-exit"
	}
	if abs >= 160 && (a.WayID == b.WayID || len(cur.Alternatives) > 0 || common(a, b)) {
		return "uturn", "reverse"
	}
	c := inspect(prev, cur, d)
	motor := cur.Profile == "car" || cur.Profile == ""
	// Where the mainline ends in two links, both drivers take a link.
	// Announce the choice of branch before considering an exit sign.
	splitLinks := c.forwardLink && !c.forwardMain && (c.left || c.right)
	if motor && b.link() && !a.link() && !splitLinks {
		side := "Right"
		if (c.nearest != 360 && math.Abs(c.nearest) > 1 && c.nearest > 0) || (c.nearest == 360 && d < -5) {
			side = "Left"
		}
		if a.express() {
			return "exit" + side, "highway-exit"
		}
		if b.rank() <= 1 || b.Destination != "" || abs < 45 {
			return "ramp" + side, "link-entry"
		}
	}
	if motor && a.link() && !b.link() && (b.express() || b.Highway == "primary" && abs <= 35) && abs <= 55 {
		return "merge", "link-merge"
	}
	if c.left || c.right {
		if c.left && c.right {
			return "keepStraight", "middle-branch"
		}
		if c.left {
			return "keepRight", "branch-on-left"
		}
		return "keepLeft", "branch-on-right"
	}
	if len(cur.Alternatives) == 0 {
		if b.label() != "" && a.label() != "" && !common(a, b) && abs < 15 {
			return "straight", "road-name-change"
		}
		return "", "only-outbound"
	}
	if common(a, b) && c.straightest && abs < 45 && !c.better {
		return "", "same-road"
	}
	if abs <= 22 && c.straightest && !c.better {
		if b.label() != "" && !common(a, b) {
			return "straight", "road-name-change"
		}
		return "", "obvious-continuation"
	}
	if !c.forward && c.straightest && abs < 35 && a.rank() == b.rank() {
		return "", "gentle-bend"
	}
	if a.link() && b.link() && abs < 45 && !c.forward {
		return "", "link-continuation"
	}
	return regular(d), "junction-turn"
}

func exitCount(fc route, i int) int {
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
func topology(fc route) ([]instruction, error) {
	if fc.Type != "FeatureCollection" || len(fc.Features) == 0 {
		return nil, errors.New("需要非空路线 FeatureCollection")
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
	var result []instruction
	var prev *junction
	var end, origin coordinate
	var carry float64
	for i, f := range fc.Features {
		p := f.Properties
		cur := p.Nav
		raw := f.Geometry.Coordinates
		if f.Type != "Feature" || f.Geometry.Type != "LineString" || len(raw) == 0 || p.Distance == nil || *p.Distance < 0 || *p.Distance > 1e8 {
			return nil, errors.New("无效路线段")
		}
		var at coordinate
		for k, pt := range raw {
			if len(pt) < 2 || pt[0] == nil || pt[1] == nil || math.Abs(*pt[0]) > 180 || math.Abs(*pt[1]) > 90 {
				return nil, errors.New("无效坐标")
			}
			q := coordinate{*pt[0], *pt[1]}
			if k == 0 {
				if i > 0 && metres(end, q) > 3 {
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
		stay := prev != nil && common(prev.branch, cur.branch)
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
		m := instruction{maneuver: maneuver{Action: action, Road: cur.label(), Distance: distance + carry, First: first, Last: i, At: at}, Reason: reason, StayOn: stay}
		carry = 0
		if action == "roundabout" {
			m.Exit = exitCount(fc, i)
		}
		if cur.link() {
			m.Destination = cur.Destination
		}
		m.Instruction = narrate(m, cur.Heading)
		result = append(result, m)
	}
	if carry > 0 {
		result = append(result, instruction{maneuver: maneuver{"approach", phrases["approach"], "", carry, origin, 0, len(fc.Features) - 1}, Reason: "short-access"})
	}
	return append(result, instruction{maneuver: maneuver{"arrive", phrases["arrive"], "", 0, end, -1, -1}, Reason: "destination"}), nil
}
