//go:build !tpsim

package main

import "errors"

func cloudEndpoint(cfg map[string]any) (string, error) {
	if _, ok := cfg["sim_endpoint"]; ok {
		return "", errors.New("sim_endpoint requires explicit tpsim build")
	}
	return "https://uws.haier.net", nil
}
func addSimulationSchema(map[string]any) {}
