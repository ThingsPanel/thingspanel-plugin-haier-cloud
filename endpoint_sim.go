//go:build tpsim

package main

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

func cloudEndpoint(cfg map[string]any) (string, error) {
	raw := value(cfg, "sim_endpoint")
	if raw == "" {
		return "https://uws.haier.net", nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("invalid simulation endpoint")
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	if u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || (host != "sim-haier-cloud" && host != "localhost" && (ip == nil || !ip.IsLoopback())) {
		return "", errors.New("simulation endpoint must be HTTP on sim-haier-cloud or loopback")
	}
	return strings.TrimSuffix(u.String(), "/"), nil
}
func addSimulationSchema(props map[string]any) {
	props["sim_endpoint"] = map[string]any{"type": "string", "title": "仅测试构建：模拟器地址"}
}
