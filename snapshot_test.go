// Copyright (C) 2026 ThingsPanel contributors
// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDualOutletAndMissingReadings(t *testing.T) {
	var fields []attribute
	err := json.Unmarshal([]byte(`[
 {"name":"targetTemperature","readable":true,"value":"23.5"},
 {"name":"operationMode","readable":false,"value":"x"},
 {"name":"windSpeedL","readable":true,"value":2},
 {"name":"windSpeedR","readable":true,"value":"4"},
 {"name":"onOffStatus","readable":true,"value":false},
 {"name":"other","readable":true,"value":123}
 ]`), &fields)
	if err != nil {
		t.Fatal(err)
	}
	if ac, err := airConditioner(fields); err != nil || !ac {
		t.Fatal("expected a dual-outlet AC")
	}
	if ac, err := airConditioner(fields[:3]); err != nil || ac {
		t.Fatal("one-sided model accepted")
	}
	got, err := numericReadings(fields)
	if err != nil || len(got) != 4 || got["windSpeedL"] != 2.0 || got["windSpeedR"] != 4.0 || got["targetTemperature"] != 23.5 || got["onOffStatus"] != 0.0 {
		t.Fatalf("unexpected dual-outlet sample %v, %v", got, err)
	}
}

func TestPartialSnapshotDiscarded(t *testing.T) {
	c, err := newHaierClient(testConfig())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("timezone") != "+8" || r.Header.Get("language") != "zh-CN" || len(r.Header.Get("timestamp")) != 13 {
			t.Error("header mismatch")
		}
		if r.Method == "GET" {
			fmt.Fprint(w, `{"retCode":"00000","deviceinfos":[{"deviceId":"first","online":true},{"deviceId":"second","online":true}]}`)
			return
		}
		var query struct {
			Devices []appliance `json:"deviceInfoList"`
		}
		if json.NewDecoder(r.Body).Decode(&query) != nil || len(query.Devices) != 1 {
			t.Error("unexpected model request")
			return
		}
		if query.Devices[0].ID == "second" {
			http.Error(w, "service unavailable", 503)
			return
		}
		model, _ := json.Marshal(map[string]any{"attributes": modelFixture()})
		json.NewEncoder(w).Encode(map[string]any{"retCode": "00000", "detailInfo": map[string]string{"first": string(model)}})
	}))
	defer server.Close()
	c.cfg.base = server.URL
	if values, err := c.collect(context.Background()); err == nil || values != nil {
		t.Fatal("partial snapshot exposed to runtime")
	}
	if devices, err := c.discover(context.Background()); err == nil || devices != nil {
		t.Fatal("partial inventory exposed to runtime")
	}
}
