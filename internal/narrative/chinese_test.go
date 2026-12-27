package narrative

import (
	"testing"

	"route-maneuvers/internal/route"
)

func TestChinese(t *testing.T) {
	uturn := route.Step{Action: "uturn", Road: "北街"}
	if got := Baseline(uturn); got != "掉头进入北街" {
		t.Fatal(got)
	}
	for _, tc := range []struct {
		step route.Step
		want string
	}{
		{uturn, "掉头"},
		{route.Step{Action: "depart", Heading: 359}, "向北出发"},
		{route.Step{Action: "roundabout"}, "进入环岛"},
		{route.Step{Action: "roundabout", Exit: 3}, "进入环岛，从第3个出口驶出"},
		{route.Step{Action: "keepLeft", Road: "北街", StayOn: true}, "靠左行驶，沿北街继续"},
		{route.Step{Action: "exitRight", Destination: "东站;机场"}, "从右侧出口驶出，往东站、机场方向"},
	} {
		if got := Topology(tc.step); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.step.Action, got, tc.want)
		}
	}
}
