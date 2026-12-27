package topology

import (
	"testing"

	"route-maneuvers/internal/route"
)

func TestChoiceRelativeToSelectedEdge(t *testing.T) {
	for _, tt := range []struct {
		desc, in, out string
		heading       float64
		alternatives  []route.Branch
		want          string
	}{
		{"natural bend", "primary", "primary", 90, nil, ""},
		{"straight with fork to left", "primary", "primary", 2, []route.Branch{{Highway: "primary", Heading: 344}}, "keepRight"},
		{"straight with fork to right", "primary", "primary", 358, []route.Branch{{Highway: "primary", Heading: 14}}, "keepLeft"},
		{"three arms", "trunk", "trunk", 2, []route.Branch{{Highway: "trunk", Heading: 350}, {Highway: "trunk", Heading: 15}}, "keepStraight"},
		{"ignore service", "primary", "primary", 4, []route.Branch{{Highway: "service", Heading: 10}}, ""},
		{"end of motorway", "motorway", "motorway_link", 9, []route.Branch{{Highway: "motorway_link", Heading: 351}}, "keepRight"},
		{"left exit", "motorway", "motorway_link", 358, []route.Branch{{Highway: "motorway", Heading: 3}}, "exitLeft"},
		{"on ramp", "primary", "motorway_link", 20, []route.Branch{{Highway: "primary", Heading: 0}}, "rampRight"},
		{"merge", "trunk_link", "trunk", 4, nil, "merge"},
		{"turn", "primary", "primary", 90, []route.Branch{{Highway: "primary", Heading: 0}}, "right"},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			prev := route.Junction{Branch: route.Branch{WayID: 1, Highway: tt.in}}
			cur := route.Junction{Branch: route.Branch{WayID: 2, Highway: tt.out, Heading: tt.heading}, Profile: "car", Alternatives: tt.alternatives}
			if got, why := decide(&prev, &cur); got != tt.want {
				t.Errorf("got %s (%s), want %s", got, why, tt.want)
			}
		})
	}
}
