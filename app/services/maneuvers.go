// Package services selects an algorithm for a whole route and renders its steps.
package services

import (
	"errors"

	"route-maneuvers/internal/baseline"
	"route-maneuvers/internal/narrative"
	"route-maneuvers/internal/route"
	"route-maneuvers/internal/topology"
)

var ErrAlgorithm = errors.New("algorithm 仅支持 topology 或 baseline")

type Result struct {
	Algorithm string       `json:"algorithm"`
	Locale    string       `json:"locale"`
	Maneuvers []route.Step `json:"maneuvers"`
}

// Generate never silently falls back when only part of a route has navigation data.
func Generate(fc route.Route, algorithm string) (Result, error) {
	if algorithm == "" {
		algorithm = "baseline"
		for _, f := range fc.Features {
			if f.Properties.Nav != nil {
				algorithm = "topology"
				break
			}
		}
	}
	var steps []route.Step
	var err error
	var render func(route.Step) string
	switch algorithm {
	case "baseline":
		steps, err = baseline.Build(fc)
		render = narrative.Baseline
	case "topology":
		steps, err = topology.Build(fc)
		render = narrative.Topology
	default:
		return Result{}, ErrAlgorithm
	}
	if err != nil {
		return Result{}, err
	}
	for i := range steps {
		steps[i].Instruction = render(steps[i])
	}
	return Result{Algorithm: algorithm, Locale: "zh-CN", Maneuvers: steps}, nil
}
