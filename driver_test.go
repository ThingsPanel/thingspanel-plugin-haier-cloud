// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testConfig() map[string]any {
	return map[string]any{"source_id": "test-source", "access_token": "test-authorized-token", "app_id": "test-app", "app_key": "test-app-key", "client_id": "test-client", "timeout_ms": 1000}
}
func modelFixture() []attribute {
	b := true
	return []attribute{{Name: "targetTemperature", Readable: &b, Value: json.RawMessage(`"26"`)}, {Name: "operationMode", Readable: &b, Value: json.RawMessage(`1`)}, {Name: "windSpeed", Readable: &b, Value: json.RawMessage(`"3"`)}, {Name: "indoorTemperature", Readable: &b, Value: json.RawMessage(`25.5`)}, {Name: "onOffStatus", Readable: &b, Value: json.RawMessage(`true`)}}
}
func fixtureServer(t *testing.T, mode string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("accessToken") != "test-authorized-token" || r.Header.Get("clientId") != "test-client" || r.Header.Get("appId") != "test-app" || r.Header.Get("appKey") != "test-app-key" || r.Header.Get("sign") != requestSign(r.URL.Path, body, "test-app", "test-app-key", r.Header.Get("timestamp")) || len(r.Header.Get("sequenceId")) != 20 {
			t.Error("incorrect authorized signed request")
			http.Error(w, "bad", 401)
			return
		}
		if mode == "delay" {
			time.Sleep(150 * time.Millisecond)
		}
		w.Header().Set("Content-Type", "application/json")
		switch mode {
		case "http401":
			w.WriteHeader(401)
			fmt.Fprint(w, `{"retInfo":"test-authorized-token"}`)
			return
		case "retcode":
			fmt.Fprint(w, `{"retCode":"43005","retInfo":"test-authorized-token"}`)
			return
		case "badjson":
			fmt.Fprint(w, `oops test-authorized-token`)
			return
		case "nocode":
			fmt.Fprint(w, `{"deviceinfos":[]}`)
			return
		case "oversize":
			fmt.Fprint(w, strings.Repeat("x", maxResponse+1))
			return
		case "redirect":
			w.Header().Set("Location", "http://127.0.0.1:1/leak")
			w.WriteHeader(302)
			return
		}
		switch r.URL.Path {
		case devicesPath:
			if r.Method != "GET" || len(body) != 0 {
				t.Error("wrong list request")
			}
			device := map[string]any{"deviceId": "ac-001", "deviceName": "测试空调", "online": true}
			if mode == "offline" {
				device["online"] = false
			}
			if mode == "noonline" {
				delete(device, "online")
			}
			var list any = []any{device}
			if mode == "singleton" {
				list = device
			}
			if mode == "duplicate" {
				list = []any{device, device}
			}
			json.NewEncoder(w).Encode(map[string]any{"retCode": "00000", "deviceinfos": list})
		case modelPath:
			if r.Method != "POST" || string(body) != `{"deviceInfoList":[{"deviceId":"ac-001"}]}` {
				t.Errorf("wrong model request %s", body)
			}
			attrs := modelFixture()
			if mode == "nonac" {
				attrs = attrs[3:]
			}
			if mode == "badvalue" {
				attrs[0].Value = json.RawMessage(`"NaN"`)
			}
			if mode == "duplicateattr" {
				attrs = append(attrs, attrs[0])
			}
			model, _ := json.Marshal(map[string]any{"attributes": attrs})
			if mode == "malformedmodel" {
				model = []byte(`invalid`)
			}
			detail := map[string]any{"ac-001": string(model)}
			if mode == "wrongdevice" {
				detail = map[string]any{"other": string(model)}
			}
			json.NewEncoder(w).Encode(map[string]any{"retCode": "00000", "detailInfo": detail})
		default:
			t.Error("unexpected API")
			w.WriteHeader(404)
		}
	}))
}
func fixtureClient(t *testing.T, mode string) *haierClient {
	t.Helper()
	srv := fixtureServer(t, mode)
	t.Cleanup(srv.Close)
	c, err := newHaierClient(testConfig())
	if err != nil {
		t.Fatal(err)
	}
	// Only this test helper replaces the base; production exposes no endpoint override.
	c.cfg.base = srv.URL
	return c
}
func TestDiscoverAndCollectAuthorizedAirConditioner(t *testing.T) {
	for _, mode := range []string{"normal", "singleton"} {
		t.Run(mode, func(t *testing.T) {
			c := fixtureClient(t, mode)
			devices, err := c.discover(context.Background())
			if err != nil || len(devices) != 1 || devices[0].ID != "ac-001" {
				t.Fatalf("discover: %+v %v", devices, err)
			}
			data, err := c.collect(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]float64{"targetTemperature": 26, "indoorTemperature": 25.5, "operationMode": 1, "windSpeed": 3, "onOffStatus": 1}
			if len(data) != 1 || len(data["ac-001"]) != len(want) {
				t.Fatalf("unexpected data %+v", data)
			}
			for key, n := range want {
				if data["ac-001"][key] != n {
					t.Errorf("wrong %s", key)
				}
			}
		})
	}
}
func TestRejectedCloudResponses(t *testing.T) {
	for _, mode := range []string{"http401", "retcode", "badjson", "nocode", "oversize", "redirect", "duplicate", "noonline", "badvalue", "duplicateattr", "malformedmodel", "wrongdevice"} {
		t.Run(mode, func(t *testing.T) {
			c := fixtureClient(t, mode)
			data, err := c.collect(context.Background())
			if err == nil || data != nil {
				t.Fatalf("accepted invalid %s: %+v %v", mode, data, err)
			}
			if strings.Contains(err.Error(), "test-authorized-token") || strings.Contains(err.Error(), "test-app-key") {
				t.Fatal("credential leaked")
			}
		})
	}
}
func TestOfflineAndUnsupportedSkipped(t *testing.T) {
	for _, mode := range []string{"offline", "nonac"} {
		t.Run(mode, func(t *testing.T) {
			c := fixtureClient(t, mode)
			d, err := c.discover(context.Background())
			if err != nil || len(d) != 0 {
				t.Fatalf("unexpected discovery %+v %v", d, err)
			}
			data, err := c.collect(context.Background())
			if err != nil || len(data) != 0 {
				t.Fatalf("fabricated readings %+v %v", data, err)
			}
		})
	}
}
func TestRequestCancellation(t *testing.T) {
	c := fixtureClient(t, "delay")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := c.collect(ctx)
	if err == nil || time.Since(start) > 100*time.Millisecond {
		t.Fatal("deadline not honored", err)
	}
}
func TestConfigValidation(t *testing.T) {
	for _, key := range []string{"source_id", "access_token", "app_id", "app_key", "client_id"} {
		cfg := testConfig()
		delete(cfg, key)
		if _, err := newHaierClient(cfg); err == nil {
			t.Fatal("missing", key)
		}
	}
	for _, v := range []any{99, 10001, 1.5, "1000", nil} {
		cfg := testConfig()
		cfg["timeout_ms"] = v
		if _, err := newHaierClient(cfg); err == nil {
			t.Fatal("accepted timeout", v)
		}
	}
	cfg := testConfig()
	cfg["access_token"] = "secret\r\ninjected"
	if _, err := newHaierClient(cfg); err == nil {
		t.Fatal("accepted header injection")
	}
	raw := testConfig()
	raw["timeout_ms"] = "1000"
	normalized, err := driverConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = newHaierClient(normalized); err != nil {
		t.Fatal(err)
	}
}
func TestNumericValidationAndUnreadable(t *testing.T) {
	for _, s := range []string{`"NaN"`, `"Inf"`, `{}`, `[]`, `"bad"`} {
		attrs := modelFixture()
		attrs[0].Value = json.RawMessage(s)
		if _, err := numericReadings(attrs); err == nil {
			t.Fatal("accepted nonnumeric", s)
		}
	}
	attrs := modelFixture()
	f := false
	attrs[0].Readable = &f
	attrs[1].Readable = nil
	attrs[2].Value = json.RawMessage(`null`)
	data, err := numericReadings(attrs)
	if err != nil || len(data) != 2 {
		t.Fatal("did not skip absent/unreadable", data, err)
	}
	attrs = modelFixture()
	attrs[1].Value = json.RawMessage(`1.2`)
	if _, err := numericReadings(attrs); err == nil {
		t.Fatal("fractional enum")
	}
	attrs = modelFixture()
	attrs[4].Value = json.RawMessage(`2`)
	if _, err := numericReadings(attrs); err == nil {
		t.Fatal("invalid boolean")
	}
}
func TestASCIIRequestBody(t *testing.T) {
	b, err := asciiJSON(map[string]string{"id": "空调😀"})
	if err != nil || string(b) != `{"id":"\u7a7a\u8c03\ud83d\ude00"}` {
		t.Fatalf("%s %v", b, err)
	}
}
