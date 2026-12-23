package main

import (
	"github.com/lxn/walk"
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
