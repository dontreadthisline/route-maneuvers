package main

import (
	"fmt"
	"strings"
)

func narrate(m instruction, heading float64) string {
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
	return describe(m.Action, road, heading)
}
