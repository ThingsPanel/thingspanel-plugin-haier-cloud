//go:build tpsim

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Exercise the checked-in standard-library Python simulator using the real public
// driver functions and checked-in case, without Docker or changes to host DNS.
func TestPythonSimulatorCase(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python 3 unavailable; Go wire fixtures still tested")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "live/sim.py", "--port", "0")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() {
		t.Fatal("simulator did not start")
	}
	prefix := "sim-haier-cloud fixture listening on 0.0.0.0:"
	line := scanner.Text()
	if !strings.HasPrefix(line, prefix) {
		t.Fatal("unexpected simulator startup")
	}
	var fixture struct {
		Config   map[string]any     `json:"config"`
		RemoteID string             `json:"remote_id"`
		Expected map[string]float64 `json:"expected"`
	}
	raw, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	fixture.Config["sim_endpoint"] = fmt.Sprintf("http://127.0.0.1:%s", strings.TrimPrefix(line, prefix))
	devices, err := Discover(ctx, fixture.Config)
	if err != nil || len(devices) != 1 || devices[0].ID != fixture.RemoteID {
		t.Fatalf("discover %+v %v", devices, err)
	}
	data, err := Collect(ctx, fixture.Config)
	if err != nil {
		t.Fatal(err)
	}
	if len(data[fixture.RemoteID]) != len(fixture.Expected) {
		t.Fatal("unexpected measurement count")
	}
	for key, want := range fixture.Expected {
		if data[fixture.RemoteID][key] != want {
			t.Errorf("%s: got %v want %v", key, data[fixture.RemoteID][key], want)
		}
	}
	fixture.Config["access_token"] = "invalid-fixture-token"
	if data, err = Collect(ctx, fixture.Config); err == nil || data != nil {
		t.Fatal("simulator accepted unauthorized session")
	}
}
