package main

import (
	"fmt"
	"github.com/lxn/walk"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

var history struct {
	sync.Mutex
	lines   []string
	pending bool
}

func record(line string) {
	history.Lock()
	defer history.Unlock()
	if len(line) > 1024 {
		line = line[:1024]
	}
	history.lines = append(history.lines, time.Now().Format("15:04:05.000")+" "+line)
	if len(history.lines) > 1500 {
		history.lines = history.lines[1:]
	}
	history.pending = true
}
func refresh() {
	history.Lock()
	defer history.Unlock()
	if !history.pending {
		return
	}
	history.pending = false
	start := len(history.lines) - 100
	if start < 0 {
		start = 0
	}
	logBox.SetText("")
	logBox.AppendText(strings.Join(history.lines[start:], "\r\n") + "\r\n")
}
func copyJournal() {
	history.Lock()
	text := strings.Join(history.lines, "\r\n")
	history.Unlock()
	if err := walk.Clipboard().SetText(text); err != nil {
		report(err.Error())
	}
}
func clearJournal() {
	history.Lock()
	history.lines = nil
	history.pending = true
	history.Unlock()
}

var ansi = regexp.MustCompile("\\x1b\\[[0-9;]*m")

type debugStream struct {
	code    string
	partial string
}

func (w *debugStream) Write(p []byte) (int, error) {
	lines := strings.Split(w.partial+string(p), "\n")
	w.partial = lines[len(lines)-1]
	if len(w.partial) > 4096 {
		w.partial = ""
	}
	for _, line := range lines[:len(lines)-1] {
		record(strings.ReplaceAll(ansi.ReplaceAllString(strings.TrimSpace(line), ""), w.code, "[hidden]"))
	}
	return len(p), nil
}
func testHTTPS() {
	if cancel == nil {
		report("Сначала подключите телефон.")
		return
	}
	code := strings.TrimSpace(pin.Text())
	go func() {
		proxy := &url.URL{Scheme: "socks5", Host: "127.0.0.1:28480", User: url.UserPassword("usb", code)}
		tr := &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}
		client := &http.Client{Transport: tr, Timeout: 18 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		record("TEST USB SOCKS → 2ip.ru:443 (без TUN и DNS Windows)")
		r, err := client.Get("https://2ip.ru/")
		if err != nil {
			record("TEST USB " + strings.ReplaceAll(err.Error(), code, "[hidden]"))
			return
		}
		defer r.Body.Close()
		record(fmt.Sprintf("TEST USB 2ip.ru TLS OK HTTP %d", r.StatusCode))
	}()
}
