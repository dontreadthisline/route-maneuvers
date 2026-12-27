package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestAngles(t *testing.T) {
	for _, c := range []struct {
		in, out float64
		want    string
	}{
		{355, 6, "straight"}, {330, 3, "slightRight"}, {0, 330, "slightLeft"}, {90, 0, "left"}, {0, 90, "right"}, {0, 130, "sharpRight"}, {150, 20, "sharpLeft"}, {180, 0, "uturn"},
	} {
		if got := classify(c.in, c.out); got != c.want {
			t.Error(c, got)
		}
	}
}
func line(id int64, name string, dist float64, coords ...coordinate) feature {
	var f feature
	f.Type = "Feature"
	f.Geometry.Type = "LineString"
	f.Properties.WayID = &id
	f.Properties.Name = name
	f.Properties.Distance = &dist
	for _, p := range coords {
		f.Geometry.Coordinates = append(f.Geometry.Coordinates, []*float64{&p[0], &p[1]})
	}
	return f
}
func TestInstructions(t *testing.T) {
	a, b, c, d := coordinate{0, 0}, coordinate{0, 1}, coordinate{0, 2}, coordinate{1, 2}
	fc := route{"FeatureCollection", []feature{line(0, "", 1, a, a), line(1, "北街", 100, a, b), line(1, "北街", 100, b, c, c), line(2, "东街", 30, c, d), line(2, "东街", 30, d, c)}}
	got, e := build(fc)
	if e != nil || len(got) != 4 || got[0].Instruction != "沿北街向北出发" || got[0].First != 0 || got[0].Last != 2 || got[0].Distance != 201 || got[1].Instruction != "右转进入东街" || got[2].Action != "uturn" || got[3].At != c {
		t.Fatal(got, e)
	}
	fc.Features[1] = line(1, "", 100, b, c)
	if _, e := build(fc); e == nil {
		t.Fatal("disconnected")
	}
}
func TestHTTP(t *testing.T) {
	h := serve()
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
	p := coordinate{116, 40}
	fc := route{"FeatureCollection", []feature{line(0, "", 0, p, p)}}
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
	var fc route
	if err := json.Unmarshal(b, &fc); err != nil {
		t.Fatal(err)
	}
	list, err := build(fc)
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
