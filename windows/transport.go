package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
)

//go:embed pc.json
var config string

//go:embed cloudflare.json
var cloudflare json.RawMessage

func endpoint(value string) (string, error) {
	addr, e := netip.ParseAddrPort(strings.TrimSpace(value))
	if e != nil || !addr.Addr().Is4() || !addr.Addr().IsPrivate() || addr.Port() == 0 {
		return "", fmt.Errorf("Введите локальный IPv4 и порт, например 192.168.1.25:37123")
	}
	return addr.String(), nil
}

type adbRunner func(...string) (string, error)

func selectDevice(run adbRunner, wifi string) (string, error) {
	if wifi == "" {
		id, e := run("-d", "get-serialno")
		if e != nil {
			return "", e
		}
		if id == "" || id == "unknown" {
			return "", fmt.Errorf("Телефон по USB не найден")
		}
		return id, nil
	}
	if _, e := endpoint(wifi); e != nil {
		return "", e
	}
	// adb connect can return exit status 0 on failure. Verify this exact transport.
	if _, e := run("connect", wifi); e != nil {
		return "", e
	}
	state, e := run("-s", wifi, "get-state")
	if e != nil || state != "device" {
		return "", fmt.Errorf("Wi-Fi ADB недоступен. Проверьте сопряжение и порт подключения")
	}
	return wifi, nil
}

func makeConfig(code, wifi string, androidDNS, system, direct bool) (string, error) {
	var settings map[string]any
	if err := json.Unmarshal([]byte(config), &settings); err != nil {
		return "", err
	}
	tun := settings["inbounds"].([]any)[0].(map[string]any)
	if !system {
		tun["stack"] = "gvisor"
	}
	if wifi != "" {
		addr, e := endpoint(wifi)
		if e != nil {
			return "", e
		}
		tun["route_exclude_address"] = []string{netip.MustParseAddrPort(addr).Addr().String() + "/32"}
	}
	if !androidDNS {
		var doh map[string]any
		if err := json.Unmarshal(cloudflare, &doh); err != nil {
			return "", err
		}
		settings["dns"].(map[string]any)["servers"] = []any{doh}
	}
	settings["outbounds"].([]any)[0].(map[string]any)["password"] = code
	if direct {
		out := settings["outbounds"].([]any)
		fast := map[string]any{}
		for k, v := range out[0].(map[string]any) {
			fast[k] = v
		}
		fast["tag"] = "priority"
		fast["server_port"] = 28479
		settings["outbounds"] = append(out, fast)
		route := settings["route"].(map[string]any)
		route["rules"] = append(route["rules"].([]any), map[string]any{"port": []int{80, 443}, "action": "route", "outbound": "priority"})
		settings["dns"].(map[string]any)["servers"].([]any)[0].(map[string]any)["detour"] = "priority"
	}
	data, e := json.Marshal(settings)
	return string(data), e
}
