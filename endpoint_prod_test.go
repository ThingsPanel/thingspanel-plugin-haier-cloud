//go:build !tpsim

package main

import "testing"

func TestProductionEndpointLocked(t *testing.T) {
	cfg := testConfig()
	cfg["sim_endpoint"] = "http://sim-haier-cloud:8080"
	if _, err := newHaierClient(cfg); err == nil {
		t.Fatal("production accepted simulation override")
	}
	cfg = testConfig()
	c, err := newHaierClient(cfg)
	if err != nil || c.cfg.base != "https://uws.haier.net" {
		t.Fatal("unsafe endpoint")
	}
	if _, ok := Schema()["properties"].(map[string]any)["sim_endpoint"]; ok {
		t.Fatal("production advertises simulation")
	}
}
