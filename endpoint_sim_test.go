//go:build tpsim

package main

import (
	"context"
	"testing"
)

func TestExplicitSimulationBuild(t *testing.T) {
	srv := fixtureServer(t, "normal")
	defer srv.Close()
	cfg := testConfig()
	cfg["sim_endpoint"] = srv.URL
	ds, err := Discover(context.Background(), cfg)
	if err != nil || len(ds) != 1 {
		t.Fatal(ds, err)
	}
	data, err := Collect(context.Background(), cfg)
	if err != nil || data["ac-001"]["indoorTemperature"] != 25.5 {
		t.Fatal(data, err)
	}
	for _, endpoint := range []string{"http://evil.example:8080", "https://sim-haier-cloud", "http://u:p@sim-haier-cloud", "http://sim-haier-cloud/x", "http://sim-haier-cloud?token=x"} {
		cfg["sim_endpoint"] = endpoint
		if _, err := newHaierClient(cfg); err == nil {
			t.Fatal("accepted unsafe simulation endpoint")
		}
	}
}
