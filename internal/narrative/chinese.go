package narrative

import (
	"fmt"
	"math"
	"strings"

	"route-maneuvers/internal/route"
)

var phrases = map[string]string{
	"left": "左转", "right": "右转", "slightLeft": "向左前方行进", "slightRight": "向右前方行进",
	"sharpLeft": "向左急转", "sharpRight": "向右急转", "straight": "直行", "uturn": "掉头",
	"arrive": "到达终点", "approach": "前往终点附近",
}

func describe(action, road string, heading float64) string {
	if action == "depart" {
		compass := [...]string{"北", "东北", "东", "东南", "南", "西南", "西", "西北"}
		prefix := ""
		if road != "" {
			prefix = "沿" + road
		}
		return prefix + "向" + compass[int(math.Round(heading/45))%8] + "出发"
	}
	if road != "" && action != "approach" {
		return phrases[action] + "进入" + road
	}
	return phrases[action]
}

// Baseline retains the road name on U-turns, unlike topology guidance.
func Baseline(m route.Step) string {
	return describe(m.Action, m.Road, m.Heading)
}

func Topology(m route.Step) string {
	road := m.Road
	into := ""
	if road != "" {
		into = "进入" + road
	}
	sign := ""
	if m.Destination != "" {
		sign = "，往" + strings.ReplaceAll(m.Destination, ";", "、") + "方向"
	}
	switch m.Action {
	case "roundabout":
		if m.Exit > 0 {
			return fmt.Sprintf("进入环岛，从第%d个出口驶出", m.Exit)
		}
		return "进入环岛"
	case "exitRoundabout":
		return "驶出环岛" + into
	case "merge":
		if road == "" {
			road = "主路"
		}
		return "汇入" + road
	case "keepLeft", "keepRight", "keepStraight":
		side := map[string]string{"keepLeft": "靠左行驶", "keepRight": "靠右行驶", "keepStraight": "走中间道路"}[m.Action]
		if m.StayOn && road != "" {
			return side + "，沿" + road + "继续" + sign
		}
		if into != "" {
			side += "，" + into
		}
		return side + sign
	case "exitLeft", "exitRight", "rampLeft", "rampRight":
		side := "右"
		if strings.HasSuffix(m.Action, "Left") {
			side = "左"
		}
		if strings.HasPrefix(m.Action, "exit") {
			return "从" + side + "侧出口驶出" + sign
		}
		return "靠" + side + "进入匝道" + sign
	case "uturn":
		return "掉头"
	case "approach":
		return "前往终点附近"
	}
	return describe(m.Action, road, m.Heading)
}
