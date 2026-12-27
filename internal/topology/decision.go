package topology

import (
	"math"
	"strings"

	"route-maneuvers/internal/route"
)

func label(b route.Branch) string {
	if n := strings.TrimSpace(b.Name); n != "" {
		return n
	}
	return strings.TrimSpace(b.Ref)
}

func link(b route.Branch) bool { return strings.HasSuffix(b.Highway, "_link") }

func express(b route.Branch) bool { return b.Highway == "motorway" || b.Highway == "trunk" }

func rank(b route.Branch) int {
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

func common(a, b route.Branch) bool {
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

func inspect(prev, cur *route.Junction, delta float64) choices {
	c := choices{straightest: true, nearest: 360}
	for _, x := range cur.Alternatives {
		d := offset(prev.EndHeading, x.Heading)
		separation := offset(cur.Heading, x.Heading)
		if math.Abs(d) < math.Abs(delta)-4 {
			c.straightest = false
		}
		if math.Abs(d) <= 45 {
			if link(x) {
				c.forwardLink = true
			} else if rank(x) <= 2 {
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
		if rank(x) >= 6 && rank(cur.Branch) < 6 || rank(x) > rank(cur.Branch)+1 && !link(x) {
			continue
		}
		better := math.Abs(d)+10 < math.Abs(delta) || common(prev.Branch, x) && !common(prev.Branch, cur.Branch)
		if better {
			c.better = true
		}
		if link(x) && !link(cur.Branch) && common(prev.Branch, cur.Branch) && math.Abs(delta) < 12 {
			continue
		}
		if math.Abs(delta) < 10 && math.Abs(d) > 25 && !link(cur.Branch) && !better {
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

func decide(prev, cur *route.Junction) (string, string) {
	a, b := prev.Branch, cur.Branch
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
	if motor && link(b) && !link(a) && !splitLinks {
		side := "Right"
		if (c.nearest != 360 && math.Abs(c.nearest) > 1 && c.nearest > 0) || (c.nearest == 360 && d < -5) {
			side = "Left"
		}
		if express(a) {
			return "exit" + side, "highway-exit"
		}
		if rank(b) <= 1 || b.Destination != "" || abs < 45 {
			return "ramp" + side, "link-entry"
		}
	}
	if motor && link(a) && !link(b) && (express(b) || b.Highway == "primary" && abs <= 35) && abs <= 55 {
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
		if label(b) != "" && label(a) != "" && !common(a, b) && abs < 15 {
			return "straight", "road-name-change"
		}
		return "", "only-outbound"
	}
	if common(a, b) && c.straightest && abs < 45 && !c.better {
		return "", "same-road"
	}
	if abs <= 22 && c.straightest && !c.better {
		if label(b) != "" && !common(a, b) {
			return "straight", "road-name-change"
		}
		return "", "obvious-continuation"
	}
	if !c.forward && c.straightest && abs < 35 && rank(a) == rank(b) {
		return "", "gentle-bend"
	}
	if link(a) && link(b) && abs < 45 && !c.forward {
		return "", "link-continuation"
	}
	return regular(d), "junction-turn"
}
