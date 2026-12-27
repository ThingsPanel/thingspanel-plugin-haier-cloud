// Copyright (C) 2026 Feiyu
// Copyright (C) 2026 ThingsPanel contributors
// SPDX-License-Identifier: GPL-3.0-only
// Modified 2026-12-27: port authorized-session read-only Haier HTTP API to Go;
// restrict to air conditioners and add validation, deadlines and bounded responses.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

const devicesPath = "/uds/v1/protected/deviceinfos"
const modelPath = "/shadow/v1/devdigitalmodels"
const maxResponse = 2 << 20
const maxDevices = 64

type haierConfig struct {
	token, appID, appKey, clientID, base string
	timeout                              time.Duration
}
type haierClient struct {
	cfg  haierConfig
	http *http.Client
}
type cloudDevice struct {
	id, name string
	online   bool
}
type attribute struct {
	Name     string          `json:"name"`
	Readable *bool           `json:"readable"`
	Value    json.RawMessage `json:"value"`
}

func Schema() map[string]any {
	props := map[string]any{
		"source_id":    map[string]any{"type": "string", "title": "接入点唯一编号"},
		"access_token": map[string]any{"type": "string", "title": "已授权 accessToken（失效后更新）", "format": "password"},
		"app_id":       map[string]any{"type": "string", "title": "会话对应的 appId"},
		"app_key":      map[string]any{"type": "string", "title": "已授权应用 appKey", "format": "password"},
		"client_id":    map[string]any{"type": "string", "title": "授权会话 clientId"},
		"timeout_ms":   map[string]any{"type": "integer", "title": "单轮采集总超时（毫秒）", "minimum": 100, "maximum": 10000, "default": 10000},
	}
	addSimulationSchema(props)
	return map[string]any{"type": "object", "required": []string{"source_id", "access_token", "app_id", "app_key", "client_id"}, "properties": props}
}

func configFor(cfg map[string]any) (haierConfig, error) {
	c := haierConfig{token: value(cfg, "access_token"), appID: value(cfg, "app_id"), appKey: value(cfg, "app_key"), clientID: value(cfg, "client_id"), timeout: 10 * time.Second}
	for _, key := range []string{"source_id", "access_token", "app_id", "app_key", "client_id"} {
		s, ok := cfg[key].(string)
		if !ok || strings.TrimSpace(s) == "" || len(s) > 4096 || strings.ContainsAny(s, "\r\n\x00") {
			return c, fmt.Errorf("invalid or missing %s", key)
		}
		if s != strings.TrimSpace(s) {
			return c, fmt.Errorf("surrounding whitespace in %s", key)
		}
	}
	if v, ok := cfg["timeout_ms"]; ok {
		var n float64
		switch x := v.(type) {
		case int:
			n = float64(x)
		case float64:
			n = x
		case json.Number:
			n, _ = x.Float64()
		default:
			return c, errors.New("timeout_ms must be an integer")
		}
		if math.IsNaN(n) || math.IsInf(n, 0) || n < 100 || n > 10000 || math.Trunc(n) != n {
			return c, errors.New("timeout_ms must be between 100 and 10000")
		}
		c.timeout = time.Duration(n) * time.Millisecond
	}
	var err error
	c.base, err = cloudEndpoint(cfg)
	return c, err
}

func newHaierClient(cfg map[string]any) (*haierClient, error) {
	c, err := configFor(cfg)
	if err != nil {
		return nil, err
	}
	return &haierClient{cfg: c, http: &http.Client{Timeout: c.timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := newHaierClient(cfg)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.cfg.timeout)
	defer cancel()
	return c.discover(ctx)
}
func (c *haierClient) discover(ctx context.Context) ([]Device, error) {
	list, err := c.devices(ctx)
	if err != nil {
		return nil, err
	}
	out := []Device{}
	for _, d := range list {
		if !d.online {
			continue
		}
		attrs, err := c.snapshot(ctx, d.id)
		if err != nil {
			return nil, err
		}
		if !isAC(attrs) {
			continue
		}
		name := d.name
		if name == "" {
			name = "海尔空调"
		}
		out = append(out, Device{ID: d.id, Name: name, Description: "海尔智家空调 · 只读数字模型"})
	}
	return out, nil
}
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := newHaierClient(cfg)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.cfg.timeout)
	defer cancel()
	return c.collect(ctx)
}
func (c *haierClient) collect(ctx context.Context) (map[string]map[string]any, error) {
	list, err := c.devices(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]any{}
	for _, d := range list {
		if !d.online {
			continue
		}
		attrs, err := c.snapshot(ctx, d.id)
		if err != nil {
			return nil, err
		}
		if !isAC(attrs) {
			continue
		}
		readings, err := numericReadings(attrs)
		if err != nil {
			return nil, err
		}
		if len(readings) == 0 {
			return nil, errors.New("air conditioner has no readable numeric measurements")
		}
		out[d.id] = readings
	}
	return out, nil
}
func isAC(attrs []attribute) bool {
	names := map[string]bool{}
	for _, a := range attrs {
		names[a.Name] = true
	}
	return names["targetTemperature"] && names["operationMode"] && (names["windSpeed"] || (names["windSpeedL"] && names["windSpeedR"]))
}
func numericReadings(attrs []attribute) (map[string]any, error) {
	out := map[string]any{}
	for _, a := range attrs {
		switch a.Name {
		case "indoorTemperature", "targetTemperature", "operationMode", "windSpeed", "windSpeedL", "windSpeedR", "onOffStatus":
		default:
			continue
		}
		if a.Readable == nil || !*a.Readable || len(a.Value) == 0 || string(a.Value) == "null" {
			continue
		}
		raw := strings.TrimSpace(string(a.Value))
		var s string
		if json.Unmarshal(a.Value, &s) == nil {
			raw = strings.TrimSpace(s)
		}
		if a.Name == "onOffStatus" {
			if raw == "true" {
				raw = "1"
			}
			if raw == "false" {
				raw = "0"
			}
		}
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return nil, errors.New("invalid numeric air-conditioner attribute")
		}
		if (a.Name == "onOffStatus" && (n != 0 && n != 1)) || ((a.Name == "operationMode" || strings.HasPrefix(a.Name, "windSpeed")) && math.Trunc(n) != n) {
			return nil, errors.New("invalid discrete air-conditioner attribute")
		}
		out[a.Name] = n
	}
	return out, nil
}
func object(raw json.RawMessage) (map[string]json.RawMessage, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return nil, errors.New("invalid Haier response object")
	}
	return obj, nil
}

// Haier may encode a singleton array as one object.
func objects(raw json.RawMessage) ([]json.RawMessage, error) {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return nil, errors.New("missing Haier list")
	}
	if t[0] == '{' {
		return []json.RawMessage{t}, nil
	}
	var list []json.RawMessage
	if err := json.Unmarshal(t, &list); err != nil || list == nil {
		return nil, errors.New("invalid Haier list")
	}
	return list, nil
}
func text(raw json.RawMessage) (string, error) {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", errors.New("invalid Haier string")
	}
	return s, nil
}
func (c *haierClient) devices(ctx context.Context) ([]cloudDevice, error) {
	obj, err := c.request(ctx, http.MethodGet, devicesPath, nil)
	if err != nil {
		return nil, err
	}
	rows, err := objects(obj["deviceinfos"])
	if err != nil {
		return nil, err
	}
	if len(rows) > maxDevices {
		return nil, errors.New("Haier device count exceeds limit of 64")
	}
	out := []cloudDevice{}
	seen := map[string]bool{}
	for _, row := range rows {
		d, err := object(row)
		if err != nil {
			return nil, err
		}
		id, err := text(d["deviceId"])
		if err != nil || strings.TrimSpace(id) == "" || len(id) > 256 || seen[id] {
			return nil, errors.New("invalid or duplicate Haier device ID")
		}
		seen[id] = true
		name := ""
		if raw, ok := d["deviceName"]; ok {
			name, err = text(raw)
			if err != nil {
				return nil, err
			}
		}
		online, err := onlineValue(d["online"])
		if err != nil {
			return nil, err
		}
		out = append(out, cloudDevice{id: id, name: name, online: online})
	}
	return out, nil
}
func onlineValue(raw json.RawMessage) (bool, error) {
	s := strings.TrimSpace(string(raw))
	var decoded string
	if json.Unmarshal(raw, &decoded) == nil {
		s = decoded
	}
	switch s {
	case "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	default:
		return false, errors.New("missing or invalid Haier online status")
	}
}
func (c *haierClient) snapshot(ctx context.Context, id string) ([]attribute, error) {
	body, err := asciiJSON(map[string]any{"deviceInfoList": []map[string]string{{"deviceId": id}}})
	if err != nil {
		return nil, err
	}
	obj, err := c.request(ctx, http.MethodPost, modelPath, body)
	if err != nil {
		return nil, err
	}
	detail, err := object(obj["detailInfo"])
	if err != nil {
		return nil, err
	}
	raw, err := text(detail[id])
	if err != nil || raw == "" {
		return nil, errors.New("missing Haier digital model for requested device")
	}
	model, err := object([]byte(raw))
	if err != nil {
		return nil, err
	}
	rows, err := objects(model["attributes"])
	if err != nil {
		return nil, err
	}
	if len(rows) > 2048 {
		return nil, errors.New("too many Haier model attributes")
	}
	attrs := []attribute{}
	seen := map[string]bool{}
	for _, row := range rows {
		var a attribute
		if json.Unmarshal(row, &a) != nil || a.Name == "" || seen[a.Name] {
			return nil, errors.New("invalid or duplicate Haier model attribute")
		}
		seen[a.Name] = true
		attrs = append(attrs, a)
	}
	return attrs, nil
}

// Match the upstream compact ASCII JSON; sign exactly the bytes sent.
func asciiJSON(v any) ([]byte, error) {
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(v)
	b := encoded.Bytes()
	if err != nil {
		return nil, errors.New("cannot encode Haier request")
	}
	var out strings.Builder
	for _, r := range string(b) {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			continue
		}
		if r <= 127 {
			out.WriteRune(r)
			continue
		}
		if r <= 0xffff {
			fmt.Fprintf(&out, "\\u%04x", r)
		} else {
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(&out, "\\u%04x\\u%04x", hi, lo)
		}
	}
	return []byte(out.String()), nil
}
func requestSign(path string, body []byte, appID, appKey, timestamp string) string {
	sum := sha256.Sum256([]byte(path + string(body) + appID + appKey + timestamp))
	return hex.EncodeToString(sum[:])
}
func (c *haierClient) request(ctx context.Context, method, path string, body []byte) (map[string]json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("cannot create Haier request")
	}
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	var random [4]byte
	if _, err = rand.Read(random[:]); err != nil {
		return nil, errors.New("cannot create Haier request sequence")
	}
	seq := time.Now().Format("20060102150405") + fmt.Sprintf("%06d", 100000+binary.BigEndian.Uint32(random[:])%900000)
	headers := map[string]string{"accessToken": c.cfg.token, "appId": c.cfg.appID, "appKey": c.cfg.appKey, "clientId": c.cfg.clientID, "sequenceId": seq, "timestamp": ts, "timezone": "+8", "language": "zh-CN", "sign": requestSign(path, body, c.cfg.appID, c.cfg.appKey, ts)}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("Haier request stopped: %w", ctx.Err())
		}
		return nil, errors.New("Haier connection failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return nil, errors.New("Haier authorization rejected; update authorized session")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Haier HTTP status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return nil, errors.New("cannot read Haier response")
	}
	if len(data) > maxResponse {
		return nil, errors.New("Haier response exceeds size limit")
	}
	obj, err := object(data)
	if err != nil {
		return nil, err
	}
	code, err := text(obj["retCode"])
	if err != nil {
		return nil, errors.New("missing or invalid Haier retCode")
	}
	if code != "00000" {
		switch code {
		case "43005", "43004", "43001", "401", "403", "10003":
			return nil, errors.New("Haier session expired or unauthorized; update authorized session")
		}
		return nil, errors.New("Haier API rejected request")
	}
	return obj, nil
}
