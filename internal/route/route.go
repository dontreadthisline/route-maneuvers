// Package route defines the GeoJSON input and the steps shared by both algorithms.
package route

import "errors"

type Coordinate [2]float64

type Feature struct {
	Type       string `json:"type"`
	Properties struct {
		Nav      *Junction `json:"nav,omitempty"`
		WayID    *int64    `json:"osm_way_id"`
		Name     string    `json:"name"`
		Distance *float64  `json:"distance"`
	} `json:"properties"`
	Geometry struct {
		Type        string  `json:"type"`
		Coordinates []Point `json:"coordinates"`
	} `json:"geometry"`
}

type Route struct {
	Type     string    `json:"type"`
	Features []Feature `json:"features"`
}

type Step struct {
	Action      string     `json:"action"`
	Instruction string     `json:"instruction"`
	Road        string     `json:"road"`
	Distance    float64    `json:"distance"`
	At          Coordinate `json:"at"`
	First       int        `json:"first"`
	Last        int        `json:"last"`
	Reason      string     `json:"reason,omitempty"`
	Exit        int        `json:"exit,omitempty"`
	Destination string     `json:"destination,omitempty"`
	StayOn      bool       `json:"stay_on,omitempty"`

	// Heading is needed to render the departure, but is not part of the HTTP response.
	Heading float64 `json:"-"`
}

// Headings are in travel order, north = 0, clockwise positive.
// Alternatives are outbound and already filtered for the travel profile.
type Branch struct {
	WayID       int64   `json:"way_id"`
	Name        string  `json:"name"`
	Highway     string  `json:"highway"`
	Ref         string  `json:"ref"`
	Destination string  `json:"destination"`
	Roundabout  bool    `json:"roundabout"`
	Heading     float64 `json:"heading"`
}

type Junction struct {
	Branch
	EndHeading   float64  `json:"end_heading"`
	Node         int64    `json:"node"`
	Profile      string   `json:"profile"`
	Alternatives []Branch `json:"alternatives"`
}

func (r Route) Validate() error {
	if r.Type != "FeatureCollection" || len(r.Features) == 0 {
		return errors.New("需要非空路线 FeatureCollection")
	}
	return nil
}

func (f Feature) ValidLine() bool {
	d := f.Properties.Distance
	return f.Type == "Feature" && f.Geometry.Type == "LineString" && len(f.Geometry.Coordinates) > 0 && d != nil && *d >= 0 && *d <= 1e8
}
