// Copyright (C) 2026 ThingsPanel contributors
// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
)

type attribute struct {
	Name     string          `json:"name"`
	Readable *bool           `json:"readable"`
	Value    json.RawMessage `json:"value"`
}

func airConditioner(fields []attribute) (bool, error) {
	has := map[string]bool{}
	for _, a := range fields {
		if strings.TrimSpace(a.Name) == "" || has[a.Name] {
			return false, errors.New("missing or duplicate model attribute")
		}
		has[a.Name] = true
	}
	fan := has["windSpeed"] || has["windSpeedL"] && has["windSpeedR"]
	return fan && has["operationMode"] && has["targetTemperature"], nil
}

func numericReadings(fields []attribute) (map[string]any, error) {
	values := map[string]any{}
	for _, a := range fields {
		if a.Readable == nil || !*a.Readable || len(a.Value) == 0 || string(a.Value) == "null" {
			continue
		}
		var raw any
		if json.Unmarshal(a.Value, &raw) != nil {
			return nil, errors.New("invalid measurement")
		}
		enum := false
		switch a.Name {
		case "targetTemperature", "indoorTemperature":
		case "windSpeed", "windSpeedL", "windSpeedR", "operationMode":
			enum = true
		case "onOffStatus":
			switch raw {
			case true, "true", "1", float64(1):
				values[a.Name] = float64(1)
			case false, "false", "0", float64(0):
				values[a.Name] = float64(0)
			default:
				return nil, errors.New("invalid power state")
			}
			continue
		default:
			continue
		}
		n, ok := raw.(float64)
		if str, isString := raw.(string); isString {
			var err error
			n, err = strconv.ParseFloat(str, 64)
			ok = err == nil
		}
		if !ok || math.IsInf(n, 0) || math.IsNaN(n) || enum && math.Trunc(n) != n {
			return nil, errors.New("invalid numeric reading")
		}
		values[a.Name] = n
	}
	return values, nil
}
