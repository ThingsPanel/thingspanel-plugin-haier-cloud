// Copyright (C) 2026 ThingsPanel contributors
// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"time"
	"unicode/utf16"
)

const (
	devicesPath = "/uds/v1/protected/deviceinfos"
	modelPath   = "/shadow/v1/devdigitalmodels"
	maxResponse = 2 << 20
)

var cloudHTTP = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func requestSign(path string, body []byte, app, key, stamp string) string {
	hash := sha256.New()
	io.WriteString(hash, path)
	hash.Write(body)
	io.WriteString(hash, app)
	io.WriteString(hash, key)
	io.WriteString(hash, stamp)
	return hex.EncodeToString(hash.Sum(nil))
}

// The signature covers the transmitted JSON, including all Unicode escape sequences.
func asciiJSON(v any) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	for _, r := range string(data) {
		if r < 128 {
			out.WriteByte(byte(r))
			continue
		}
		for _, u := range utf16.Encode([]rune{r}) {
			fmt.Fprintf(&out, "\\u%04x", u)
		}
	}
	return out.Bytes(), nil
}

func (c *haierClient) request(ctx context.Context, path string, body []byte, dest any) error {
	verb := http.MethodGet
	if body != nil {
		verb = http.MethodPost
	}
	s := c.cfg
	req, err := http.NewRequestWithContext(ctx, verb, s.base+path, bytes.NewReader(body))
	if err != nil {
		return errors.New("cannot prepare cloud request")
	}
	seq, err := rand.Int(rand.Reader, new(big.Int).Exp(big.NewInt(10), big.NewInt(20), nil))
	if err != nil {
		return errors.New("cannot allocate sequence ID")
	}
	stamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("accessToken", s.token)
	req.Header.Set("appId", s.application)
	req.Header.Set("appKey", s.key)
	req.Header.Set("clientId", s.client)
	req.Header.Set("sequenceId", fmt.Sprintf("%020d", seq))
	req.Header.Set("timestamp", stamp)
	req.Header.Set("timezone", "+8")
	req.Header.Set("language", "zh-CN")
	req.Header.Set("sign", requestSign(path, body, s.application, s.key, stamp))
	res, err := cloudHTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("cloud request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("cloud returned HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse {
		return errors.New("cloud response incomplete or too large")
	}
	var status struct {
		Code string `json:"retCode"`
	}
	if json.Unmarshal(data, &status) != nil || status.Code != "00000" {
		return errors.New("cloud request rejected or invalid response")
	}
	if json.Unmarshal(data, dest) != nil {
		return errors.New("unexpected cloud response structure")
	}
	return nil
}

type appliance struct {
	ID     string `json:"deviceId"`
	Name   string `json:"deviceName"`
	Online *bool  `json:"online"`
}

type deviceList []appliance

// A single-device account may return an object in place of an array.
func (items *deviceList) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '{' {
		b = append(append([]byte{'['}, b...), ']')
	}
	return json.Unmarshal(b, (*[]appliance)(items))
}

func (c *haierClient) model(ctx context.Context, id string) ([]attribute, error) {
	b, err := asciiJSON(map[string][]map[string]string{"deviceInfoList": {{"deviceId": id}}})
	if err != nil {
		return nil, errors.New("invalid device ID")
	}
	var result struct {
		Models map[string]string `json:"detailInfo"`
	}
	if err := c.request(ctx, modelPath, b, &result); err != nil {
		return nil, err
	}
	var model struct {
		Fields []attribute `json:"attributes"`
	}
	if len(result.Models) != 1 || json.Unmarshal([]byte(result.Models[id]), &model) != nil || model.Fields == nil || len(model.Fields) > 2048 {
		return nil, errors.New("invalid device model")
	}
	return model.Fields, nil
}
