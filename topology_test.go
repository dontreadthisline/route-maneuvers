package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestChoiceRelativeToSelectedEdge(t *testing.T) {
	for _, tt := range []struct {
		desc, in, out string
		heading       float64
		alternatives  []branch
		want          string
	}{
		{"natural bend", "primary", "primary", 90, nil, ""},
		{"straight with fork to left", "primary", "primary", 2, []branch{{Highway: "primary", Heading: 344}}, "keepRight"},
		{"straight with fork to right", "primary", "primary", 358, []branch{{Highway: "primary", Heading: 14}}, "keepLeft"},
		{"three arms", "trunk", "trunk", 2, []branch{{Highway: "trunk", Heading: 350}, {Highway: "trunk", Heading: 15}}, "keepStraight"},
		{"ignore service", "primary", "primary", 4, []branch{{Highway: "service", Heading: 10}}, ""},
		{"end of motorway", "motorway", "motorway_link", 9, []branch{{Highway: "motorway_link", Heading: 351}}, "keepRight"},
		{"left exit", "motorway", "motorway_link", 358, []branch{{Highway: "motorway", Heading: 3}}, "exitLeft"},
		{"on ramp", "primary", "motorway_link", 20, []branch{{Highway: "primary", Heading: 0}}, "rampRight"},
		{"merge", "trunk_link", "trunk", 4, nil, "merge"},
		{"turn", "primary", "primary", 90, []branch{{Highway: "primary", Heading: 0}}, "right"},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			prev := junction{branch: branch{WayID: 1, Highway: tt.in}}
			cur := junction{branch: branch{WayID: 2, Highway: tt.out, Heading: tt.heading}, Profile: "car", Alternatives: tt.alternatives}
			if got, why := decide(&prev, &cur); got != tt.want {
				t.Errorf("got %s (%s), want %s", got, why, tt.want)
			}
		})
	}
}

func ringRoute() route {
	r := route{Type: "FeatureCollection"}
	for i := 0; i < 5; i++ {
		id := int64(i + 1)
		f := line(id, "", 10, coordinate{0, float64(i)}, coordinate{0, float64(i + 1)})
		f.Properties.Nav = &junction{branch: branch{WayID: id, Roundabout: i > 0 && i < 4}, Node: id}
		r.Features = append(r.Features, f)
	}
	r.Features[2].Properties.Nav.Alternatives = []branch{{Heading: 90}, {Heading: 270}, {Roundabout: true, Heading: 45}}
	return r
}

func TestRoundabout(t *testing.T) {
	r := ringRoute()
	got, err := topology(r)
	if err != nil || len(got) != 4 || got[1].Exit != 2 || got[1].Last != 3 || got[1].Distance != 30 || got[2].Action != "exitRoundabout" {
		t.Fatal(err, got)
	}
	r.Features = r.Features[:4]
	got, err = topology(r)
	if err != nil || got[1].Exit != 0 {
		t.Fatal(err, got)
	}
}

func TestHTTPSelection(t *testing.T) {
	h := serve()
	r := ringRoute()
	check := func(query string, status int, algorithm string) {
		t.Helper()
		body, _ := json.Marshal(r)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/maneuvers"+query, bytes.NewReader(body)))
		var v struct{ Algorithm string }
		if json.Unmarshal(w.Body.Bytes(), &v) != nil || w.Code != status || v.Algorithm != algorithm {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	check("", 200, "topology")
	check("?algorithm=baseline", 200, "baseline")
	check("?algorithm=oops", 400, "")
	r.Features[2].Properties.Nav.Alternatives[0].Heading = -1
	check("", 422, "")
	r.Features[2].Properties.Nav = nil
	check("", 422, "")
	for i := range r.Features {
		r.Features[i].Properties.Nav = nil
	}
	check("", 200, "baseline")
	check("?algorithm=topology", 422, "")
}
