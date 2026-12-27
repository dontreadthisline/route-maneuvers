package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"route-maneuvers/app/services"
	"route-maneuvers/internal/route"
	"route-maneuvers/internal/topology"
	"route-maneuvers/routes"
)

func line(id int64, name string, dist float64, coords ...route.Coordinate) route.Feature {
	var f route.Feature
	f.Type = "Feature"
	f.Geometry.Type = "LineString"
	f.Properties.WayID = &id
	f.Properties.Name = name
	f.Properties.Distance = &dist
	for _, p := range coords {
		f.Geometry.Coordinates = append(f.Geometry.Coordinates, route.Point{&p[0], &p[1]})
	}
	return f
}

func TestInstructions(t *testing.T) {
	a, b, c, d := route.Coordinate{0, 0}, route.Coordinate{0, 1}, route.Coordinate{0, 2}, route.Coordinate{1, 2}
	fc := route.Route{Type: "FeatureCollection", Features: []route.Feature{
		line(0, "", 1, a, a),
		line(1, "北街", 100, a, b),
		line(1, "北街", 100, b, c, c),
		line(2, "东街", 30, c, d),
		line(2, "东街", 30, d, c),
	}}
	res, e := services.Generate(fc, "baseline")
	got := res.Maneuvers
	if e != nil || len(got) != 4 ||
		got[0].Instruction != "沿北街向北出发" || got[0].First != 0 || got[0].Last != 2 || got[0].Distance != 201 ||
		got[1].Instruction != "右转进入东街" || got[2].Action != "uturn" || got[3].At != c {
		t.Fatal(got, e)
	}
	fc.Features[1] = line(1, "", 100, b, c)
	if _, e := services.Generate(fc, "baseline"); e == nil {
		t.Fatal("disconnected")
	}
}

func TestHTTP(t *testing.T) {
	h := routes.Web()
	for _, s := range []struct {
		body   string
		status int
	}{{"{}", 422}, {"{} {}", 400}, {"[]", 400}, {strings.Repeat(" ", 8<<20) + "{}", 413}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/maneuvers", strings.NewReader(s.body)))
		if w.Code != s.status {
			t.Fatal(w.Code, s.status)
		}
	}
	p := route.Coordinate{116, 40}
	fc := route.Route{Type: "FeatureCollection", Features: []route.Feature{line(0, "", 0, p, p)}}
	b, _ := json.Marshal(fc)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/maneuvers", bytes.NewReader(b)))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "到达终点") {
		t.Fatal(w.Body)
	}
}

func TestRecorded(t *testing.T) {
	path := os.Getenv("ROUTE_FIXTURE")
	if path == "" {
		t.Skip("set ROUTE_FIXTURE")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fc route.Route
	if err := json.Unmarshal(b, &fc); err != nil {
		t.Fatal(err)
	}
	res, err := services.Generate(fc, "baseline")
	list := res.Maneuvers
	if err != nil {
		t.Fatal(err)
	}
	sum := 0.
	for _, m := range list {
		sum += m.Distance
		t.Log(m.Instruction, m.Distance)
	}
	for _, f := range fc.Features {
		sum -= *f.Properties.Distance
	}
	if sum != 0 || list[len(list)-1].Action != "arrive" {
		t.Fatal(sum, list)
	}
}

func ringRoute() route.Route {
	r := route.Route{Type: "FeatureCollection"}
	for i := 0; i < 5; i++ {
		id := int64(i + 1)
		f := line(id, "", 10, route.Coordinate{0, float64(i)}, route.Coordinate{0, float64(i + 1)})
		f.Properties.Nav = &route.Junction{Branch: route.Branch{WayID: id, Roundabout: i > 0 && i < 4}, Node: id}
		r.Features = append(r.Features, f)
	}
	r.Features[2].Properties.Nav.Alternatives = []route.Branch{{Heading: 90}, {Heading: 270}, {Roundabout: true, Heading: 45}}
	return r
}

func TestRoundabout(t *testing.T) {
	r := ringRoute()
	got, err := topology.Build(r)
	if err != nil || len(got) != 4 || got[1].Exit != 2 || got[1].Last != 3 || got[1].Distance != 30 || got[2].Action != "exitRoundabout" {
		t.Fatal(err, got)
	}
	r.Features = r.Features[:4]
	got, err = topology.Build(r)
	if err != nil || got[1].Exit != 0 {
		t.Fatal(err, got)
	}
}

func TestHTTPSelection(t *testing.T) {
	h := routes.Web()
	r := ringRoute()
	check := func(query string, status int, algorithm string) {
		t.Helper()
		body, _ := json.Marshal(r)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/api/maneuvers"+query, bytes.NewReader(body)))
		var v struct {
			Algorithm, Locale string
			Maneuvers         []map[string]any
		}
		if json.Unmarshal(w.Body.Bytes(), &v) != nil || w.Code != status || v.Algorithm != algorithm {
			t.Fatal(w.Code, w.Body.String())
		}
		if status != 200 {
			return
		}
		if v.Locale != "zh-CN" || len(v.Maneuvers) == 0 {
			t.Fatal(w.Body.String())
		}
		for _, step := range v.Maneuvers {
			_, hasReason := step["reason"]
			_, hasHeading := step["heading"]
			if hasReason != (algorithm == "topology") || hasHeading || step["instruction"] == nil {
				t.Fatalf("unexpected %s step: %v", algorithm, step)
			}
		}
	}
	check("", 200, "topology")
	check("?algorithm=baseline", 200, "baseline")
	check("?algorithm=oops", 400, "")
	r.Features[2].Properties.Nav.Alternatives[0].Heading = -1
	check("", 422, "")
	r.Features[2].Properties.Nav = nil
	check("", 422, "")
	check("?algorithm=baseline", 200, "baseline")
	for i := range r.Features {
		r.Features[i].Properties.Nav = nil
	}
	check("", 200, "baseline")
	check("?algorithm=topology", 422, "")
}
