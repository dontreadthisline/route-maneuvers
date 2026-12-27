package baseline

import "testing"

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
