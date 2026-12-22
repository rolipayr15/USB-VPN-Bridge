package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

//go:embed pc.json
var config string

//go:embed cloudflare.json
var cloudflare json.RawMessage
var phoneDNS *walk.CheckBox
var root string
var window *walk.MainWindow
var state *walk.Label
var logBox *walk.TextEdit
var pin *walk.LineEdit
var button *walk.PushButton
var cancel context.CancelFunc
var closing bool

func report(s string) {
	window.Synchronize(func() {
		state.SetText(s)
		record(s)
	})
}
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, filepath.Join(root, name), args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return c
}
func adb(args ...string) (string, error) {
	ctx, stop := context.WithTimeout(context.Background(), 7*time.Second)
	defer stop()
	c := command(ctx, "platform-tools/adb.exe", args...)
	var stderr bytes.Buffer
	c.Stderr = &stderr
	b, e := c.Output()
	if e != nil {
		return "", fmt.Errorf("ADB: %v %s", e, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(b)), nil
}

var errDNSCapability = fmt.Errorf("Android не подтвердил USB-DNS1. Установите APK Beta 5 или снимите галочку DNS через Android.")

func probe(code string, requireDNS bool) error {
	c, e := net.DialTimeout("tcp4", "127.0.0.1:28480", 2*time.Second)
	if e != nil {
		return e
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	var b [2]byte
	for i, msg := range []string{"\x05\x01\x02", "\x01\x03usb\x08" + code} {
		if _, e = c.Write([]byte(msg)); e != nil {
			return e
		}
		if _, e = io.ReadFull(c, b[:]); e != nil {
			return e
		}
		if i == 0 && b != [2]byte{5, 2} {
			return fmt.Errorf("protocol")
		}
		if i == 1 && b != [2]byte{1, 0} {
			return fmt.Errorf("pin")
		}
	}
	if requireDNS {
		if _, e = c.Write([]byte{0x55}); e != nil {
			return errDNSCapability
		}
		var reply [8]byte
		if _, e = io.ReadFull(c, reply[:]); e != nil || string(reply[:]) != "USB-DNS1" {
			return errDNSCapability
		}
		record("Android подтвердил USB-DNS1")
	}
	return nil
}
func session(ctx context.Context, code string, androidDNS, system bool) {
	defer window.Synchronize(func() {
		cancel = nil
		if closing {
			window.Close()
			return
		}
		systemStack.SetEnabled(true)
		phoneDNS.SetEnabled(true)
		pin.SetEnabled(true)
		button.SetEnabled(true)
		button.SetText("Подключить")
	})
	report("Beta 6 • Поиск телефона по USB…")
	serial, e := adb("-d", "get-serialno")
	if e != nil || serial == "" || serial == "unknown" {
		report(fmt.Sprintf("Проверьте USB и разрешение отладки. %v", e))
		return
	}
	forward := func() error {
		_, err := adb("-s", serial, "forward", "--no-rebind", "tcp:28480", "tcp:28481")
		return err
	}
	if e = forward(); e != nil {
		report(e.Error())
		return
	}
	record("ADB USB 127.0.0.1:28480 → Android 127.0.0.1:28481")
	defer adb("-s", serial, "forward", "--remove", "tcp:28480")
	if e = probe(code, androidDNS); e != nil {
		if e == errDNSCapability {
			report(e.Error())
			return
		}
		record("SOCKS: " + e.Error())
		report("Проверьте код, VPN и запуск службы на телефоне.")
		return
	}
	report("Телефон авторизован. Запуск TUN…")
	c := command(ctx, "sing-box.exe", "run", "-c", "stdin")
	cfg := config
	if system {
		cfg = strings.Replace(cfg, `"gvisor"`, `"system"`, 1)
		record("TUN stack: system")
	} else {
		record("TUN stack: gvisor")
	}
	if androidDNS {
		record("DNS → Android VPN (USB)")
	} else {
		record("DNS → Cloudflare DoH (USB)")
		var settings map[string]any
		if err := json.Unmarshal([]byte(cfg), &settings); err != nil {
			report(err.Error())
			return
		}
		settings["dns"].(map[string]any)["servers"] = []json.RawMessage{cloudflare}
		raw, err := json.Marshal(settings)
		if err != nil {
			report(err.Error())
			return
		}
		cfg = string(raw)
	}
	c.Stdin = strings.NewReader(strings.Replace(cfg, "PIN", code, 1))
	stream := &debugStream{code: code}
	c.Stderr = stream
	c.Stdout = stream
	if e = c.Start(); e != nil {
		report(e.Error())
		return
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	status := ""
	for {
		select {
		case err := <-done:
			if ctx.Err() != nil {
				report("Отключено")
			} else {
				report(fmt.Sprintf("TUN остановлен: %v", err))
			}
			return
		case <-tick.C:
			if ctx.Err() != nil {
				continue
			}
			next := "USB подключён   •   TUN запущен"
			if e := probe(code, false); e != nil {
				record("SOCKS heartbeat: " + e.Error())
				next = "Нет связи. Повторное подключение…"
				if id, err := adb("-d", "get-serialno"); err == nil && id == serial {
					if forward() == nil && probe(code, false) == nil {
						next = "USB подключён   •   TUN запущен"
					}
				}
			}
			if next != status {
				report(next)
				status = next
			}
		}
	}
}

var ctx context.Context
var systemStack *walk.CheckBox
var domain *walk.LineEdit

func compareClicked() {
	if cancel == nil || ctx.Err() != nil {
		report("Сначала подключите телефон.")
		return
	}
	go comparePaths(ctx, strings.ToLower(strings.TrimSpace(domain.Text())), strings.TrimSpace(pin.Text()), record)
}
func toggle() {
	if cancel != nil {
		button.SetEnabled(false)
		cancel()
		return
	}
	code := strings.TrimSpace(pin.Text())
	if !regexp.MustCompile("^[0-9]{8}$").MatchString(code) {
		report("Введите 8 цифр с телефона.")
		return
	}

	ctx, cancel = context.WithCancel(context.Background())
	pin.SetEnabled(false)
	button.SetText("Отключить")
	phoneDNS.SetEnabled(false)
	systemStack.SetEnabled(false)
	go session(ctx, code, phoneDNS.Checked(), systemStack.Checked())
}
func main() {
	exe, _ := os.Executable()
	root = filepath.Dir(exe)
	err := (MainWindow{AssignTo: &window, Title: "USB Bridge • Beta 6", MinSize: Size{Width: 510, Height: 430}, Size: Size{Width: 780, Height: 650},
		Font:   Font{Family: "Segoe UI", PointSize: 11},
		Layout: VBox{Margins: Margins{Left: 24, Top: 22, Right: 24, Bottom: 22}, Spacing: 12},
		Children: []Widget{
			Label{Text: "USB Bridge", Font: Font{Family: "Segoe UI", PointSize: 23, Bold: true}, TextColor: walk.RGB(13, 99, 104)},
			Label{Text: "ANDROID    →    WINDOWS      /      TCP + UDP", TextColor: walk.RGB(63, 89, 116)},
			Label{Text: "Запустите службу Android и введите код с экрана телефона."},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{
				LineEdit{AssignTo: &pin, MaxLength: 8, PasswordMode: true, Font: Font{Family: "Consolas", PointSize: 18}},
				PushButton{AssignTo: &button, Text: "Подключить", MinSize: Size{Width: 165, Height: 40}, OnClicked: toggle},
			}},
			CheckBox{AssignTo: &phoneDNS, Checked: true, Text: "DNS через Android VPN (если выключено — Cloudflare DoH через USB)"},
			CheckBox{AssignTo: &systemStack, Text: "Системный стек TCP Windows вместо gVisor (для сравнения)"},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{
				LineEdit{AssignTo: &domain, Text: "example.com", MaxLength: 253},
				PushButton{Text: "Сравнить TUN и USB", OnClicked: compareClicked},
			}},
			Label{AssignTo: &state, Text: "Отключено", TextColor: walk.RGB(13, 99, 104)},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{
				PushButton{Text: "HTTPS через USB", OnClicked: testHTTPS},
				PushButton{Text: "Копировать лог", OnClicked: copyJournal},
				PushButton{Text: "Очистить", OnClicked: clearJournal},
			}},
			TextEdit{AssignTo: &logBox, ReadOnly: true, VScroll: true},
			Label{Text: "При закрытии окна обычная маршрутизация ПК восстановится."},
		}}).Create()
	if err != nil {
		walk.MsgBox(nil, "USB Bridge", err.Error(), walk.MsgBoxIconError)
		return
	}
	window.Closing().Attach(func(stop *bool, reason walk.CloseReason) {
		if cancel != nil {
			*stop = true
			closing = true
			cancel()
		}
	})
	go func() {
		for range time.Tick(500 * time.Millisecond) {
			window.Synchronize(refresh)
		}
	}()
	window.Run()
}
