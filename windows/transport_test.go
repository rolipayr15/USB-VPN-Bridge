package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestDevice(t *testing.T) {
	for _, s := range []string{"127.0.0.1:1234", "192.168.1.1:0", "1.2.3.4:53", "localhost:8080", "-s", "10.0.0.1", "10.0.0.1:65536"} {
		if _, e := endpoint(s); e == nil {
			t.Fatal(s)
		}
	}
	const ip = "192.168.1.25:38110"
	state := "device"
	run := func(a ...string) (string, error) {
		switch strings.Join(a, " ") {
		case "connect " + ip:
			return "already connected", nil
		case "-s " + ip + " get-state":
			return state, nil
		case "-d get-serialno":
			return "usb1", nil
		default:
			t.Fatal(a)
			return "", nil
		}
	}
	if id, e := selectDevice(run, ip); e != nil || id != ip {
		t.Fatal(id, e)
	}
	if id, e := selectDevice(run, ""); e != nil || id != "usb1" {
		t.Fatal(id, e)
	}
	state = "offline"
	if _, e := selectDevice(run, ip); e == nil {
		t.Fatal("offline accepted")
	}
}
func TestConfigurations(t *testing.T) {
	for _, wifi := range []string{"", "10.0.0.2:37001"} {
		for _, dns := range []bool{false, true} {
			for _, system := range []bool{false, true} {
				cfg, e := makeConfig("00112233", wifi, dns, system, wifi != "")
				if e != nil || strings.Contains(cfg, "10.0.0.2/32") != (wifi != "") || strings.Contains(cfg, "192.0.2.53") != dns || strings.Contains(cfg, `"stack":"system"`) != system || !strings.Contains(cfg, "00112233") {
					t.Fatal(e, cfg)
				}
				if sb := os.Getenv("SB"); sb != "" {
					c := exec.Command(sb, "check", "-c", "stdin")
					c.Stdin = strings.NewReader(cfg)
					if b, e := c.CombinedOutput(); e != nil {
						t.Fatal(string(b), e)
					}
				}
			}
		}
	}
}
