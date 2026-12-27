// Copyright (C) 2026 ThingsPanel contributors
// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
)

func Schema() map[string]any {
	fields := map[string]any{
		"source_id":    map[string]any{"type": "string", "title": "接入点唯一编号"},
		"access_token": map[string]any{"type": "string", "format": "password", "title": "已授权的 accessToken"},
		"app_key":      map[string]any{"type": "string", "format": "password", "title": "应用密钥 appKey"},
		"app_id":       map[string]any{"type": "string", "title": "应用编号 appId"},
		"client_id":    map[string]any{"type": "string", "title": "会话客户端 clientId"},
		"timeout_ms":   map[string]any{"type": "integer", "title": "单轮请求总时限（毫秒）", "minimum": 100, "maximum": 10000, "default": 10000},
	}
	addSimulationSchema(fields)
	return map[string]any{"type": "object", "properties": fields, "required": []string{"source_id", "access_token", "app_id", "app_key", "client_id"}}
}

type session struct {
	base, token, application, key, client string
	budget                                time.Duration
}
type haierClient struct{ cfg session }

func newHaierClient(input map[string]any) (*haierClient, error) {
	url, err := cloudEndpoint(input)
	if err != nil {
		return nil, err
	}
	for _, field := range Schema()["required"].([]string) {
		v, _ := input[field].(string)
		if v == "" || v != strings.TrimSpace(v) || strings.IndexFunc(v, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
			return nil, errors.New("invalid field: " + field)
		}
	}
	ms := 10000
	if v, present := input["timeout_ms"]; present {
		switch n := v.(type) {
		case int:
			ms = n
		case float64:
			if n != math.Trunc(n) {
				return nil, errors.New("timeout_ms must be an integer")
			}
			ms = int(n)
		default:
			return nil, errors.New("invalid timeout_ms")
		}
		if ms < 100 || ms > 10000 {
			return nil, errors.New("timeout_ms out of range")
		}
	}
	return &haierClient{session{base: url, application: value(input, "app_id"), key: value(input, "app_key"),
		token: value(input, "access_token"), client: value(input, "client_id"), budget: time.Duration(ms) * time.Millisecond}}, nil
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := newHaierClient(cfg)
	if err != nil {
		return nil, err
	}
	return c.discover(ctx)
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := newHaierClient(cfg)
	if err != nil {
		return nil, err
	}
	return c.collect(ctx)
}

func (c *haierClient) discover(ctx context.Context) ([]Device, error) {
	devices := []Device{}
	err := c.visit(ctx, func(d Device, _ []attribute) error {
		devices = append(devices, d)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return devices, nil
}
func (c *haierClient) collect(ctx context.Context) (map[string]map[string]any, error) {
	samples := make(map[string]map[string]any)
	err := c.visit(ctx, func(d Device, attrs []attribute) error {
		values, err := numericReadings(attrs)
		if err == nil && len(values) > 0 {
			samples[d.ID] = values
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return samples, nil
}

// One deadline covers the entire account. Never publish a partial account snapshot.
func (c *haierClient) visit(parent context.Context, accept func(Device, []attribute) error) error {
	ctx, cancel := context.WithTimeout(parent, c.cfg.budget)
	defer cancel()
	var inventory struct {
		Items deviceList `json:"deviceinfos"`
	}
	if err := c.request(ctx, devicesPath, nil, &inventory); err != nil {
		return err
	}
	if inventory.Items == nil || len(inventory.Items) > 64 {
		return errors.New("invalid device list")
	}
	seen := map[string]bool{}
	for _, item := range inventory.Items {
		if item.ID == "" || strings.TrimSpace(item.ID) != item.ID || seen[item.ID] || item.Online == nil {
			return errors.New("missing or duplicate device identity or online state")
		}
		seen[item.ID] = true
	}
	for _, item := range inventory.Items {
		if !*item.Online {
			continue
		}
		attrs, err := c.model(ctx, item.ID)
		if err != nil {
			return err
		}
		ac, err := airConditioner(attrs)
		if err != nil {
			return err
		}
		if !ac {
			continue
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = item.ID
		}
		d := Device{ID: item.ID, Name: name, Description: "海尔智家空调"}
		if err := accept(d, attrs); err != nil {
			return err
		}
	}
	return ctx.Err()
}
