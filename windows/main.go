package main

import (
	"bytes"
	"context"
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

var errDNSCapability = fmt.Errorf("Android не подтвердил USB-DNS1. Установите APK Beta 13.")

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
func session(ctx context.Context, code, wifi string, androidDNS, system, direct, reverse bool) {
	defer window.Synchronize(func() {
		cancel = nil
		if closing {
			window.Close()
			return
		}
		transportControls.SetEnabled(true)
		systemStack.SetEnabled(true)
		gatewayInput.SetEnabled(true)
		phoneDNS.SetEnabled(true)
		pin.SetEnabled(true)
		button.SetEnabled(true)
		button.SetText("Подключить")
	})
	mode := "Точка доступа"
	var e error
	var serial string
	var forward func() error
	if direct {
		if wifi == "" {
			wifi, e = gateway()
			if e != nil {
				report(e.Error())
				return
			}
		}
		if reverse {
			local, err := wifiPC(wifi)
			if err != nil {
				report(err.Error())
				return
			}
			phone, _, _ := net.SplitHostPort(wifi)
			var stop func()
			ctx, stop, err = reverseContext(ctx, local, phone)
			if err != nil {
				report(err.Error())
				return
			}
			defer stop()
			report("Ожидаю телефон на " + local + ":28486")
		}
		closeTunnel, err := startHotspot(ctx, wifi, code)
		if err != nil {
			report(err.Error())
			return
		}
		defer closeTunnel()
	} else {
		mode = "USB"
		if wifi != "" {
			mode = "Wi-Fi"
		}
		report("Подключение по " + mode + "…")
		serial, e = selectDevice(adb, wifi)
		if e != nil {
			report(e.Error())
			return
		}
		forward = func() error {
			_, err := adb("-s", serial, "forward", "--no-rebind", "tcp:28480", "tcp:28481")
			return err
		}
		if e = forward(); e != nil {
			report(e.Error())
			return
		}
		record("ADB " + mode + " 127.0.0.1:28480 → Android 127.0.0.1:28481")
		defer adb("-s", serial, "forward", "--remove", "tcp:28480")
	}
	if e = probe(code, androidDNS); e != nil {
		if e == errDNSCapability {
			report(e.Error())
			return
		}
		record("SOCKS: " + e.Error())
		report("Проверьте код и VPN. После пяти ошибок подождите 30 секунд.")
		return
	}
	var h heartbeat
	defer h.close()
	check := func() error { return probe(code, false) }
	if direct {
		check = func() error { return h.ping(code) }
		if err := check(); err != nil {
			record(err.Error())
			report("Нет контрольного канала. Проверьте APK Beta 13 и Wi-Fi")
			return
		}
	}
	report("Телефон авторизован. Запуск TUN…")
	c := command(ctx, "sing-box.exe", "run", "-c", "stdin")
	cfg, e := makeConfig(code, wifi, androidDNS, system, direct)
	if e != nil {
		report(e.Error())
		return
	}
	c.Stdin = strings.NewReader(cfg)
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
			next := mode + "   •   TUN запущен"
			if e := check(); e != nil {
				record("SOCKS heartbeat: " + e.Error())
				next = "Нет связи. Повторное подключение…"
				if !direct {
					if id, err := selectDevice(adb, wifi); err == nil && id == serial {
						if probe(code, false) == nil || (forward() == nil && probe(code, androidDNS) == nil) {
							next = mode + "   •   TUN запущен"
						}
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

var systemStack *walk.CheckBox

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

	wifi := ""
	if hotspot.Checked() {
		if ip := strings.TrimSpace(gatewayInput.Text()); ip != "" {
			var err error
			wifi, err = endpoint(ip + ":28482")
			if err != nil {
				report("Введите локальный IPv4 телефона без порта.")
				return
			}
		}
	} else if wireless.Checked() {
		var err error
		wifi, err = endpoint(connectAddr.Text())
		if err != nil {
			report(err.Error())
			return
		}
	}
	transportControls.SetEnabled(false)
	var ctx context.Context
	ctx, cancel = context.WithCancel(context.Background())
	pin.SetEnabled(false)
	button.SetText("Отключить")
	gatewayInput.SetEnabled(false)
	phoneDNS.SetEnabled(false)
	systemStack.SetEnabled(false)
	go session(ctx, code, wifi, phoneDNS.Checked(), systemStack.Checked(), hotspot.Checked(), reverseBox.Checked())
}
func main() {
	exe, _ := os.Executable()
	root = filepath.Dir(exe)
	err := (MainWindow{AssignTo: &window, Title: "USB Bridge • Beta 13", MinSize: Size{Width: 510, Height: 430}, Size: Size{Width: 640, Height: 490},
		Font:   Font{Family: "Segoe UI", PointSize: 11},
		Layout: VBox{Margins: Margins{Left: 24, Top: 22, Right: 24, Bottom: 22}, Spacing: 12},
		Children: []Widget{
			Label{Text: "USB Bridge", Font: Font{Family: "Segoe UI", PointSize: 23, Bold: true}, TextColor: walk.RGB(13, 99, 104)},
			Composite{AssignTo: &transportControls, Layout: VBox{MarginsZero: true}, Children: []Widget{
				CheckBox{AssignTo: &hotspot, Name: "hotspot", Checked: true, Text: "Точка доступа телефона без ADB"},
				CheckBox{AssignTo: &reverseBox, Visible: Bind("hotspot.Checked"), Text: "Обратный Wi-Fi (телефон подключается к ПК)", OnCheckedChanged: showPC},
				Composite{Visible: Bind("!hotspot.Checked"), Layout: VBox{MarginsZero: true}, Children: []Widget{
					CheckBox{AssignTo: &wireless, Name: "wireless", Text: "Подключиться по Wi-Fi вместо USB"},
					Composite{Visible: Bind("wireless.Checked"), Layout: VBox{MarginsZero: true}, Children: []Widget{
						CheckBox{Name: "pairing", Text: "Первое подключение — сопряжение ADB"},
						Composite{Visible: Bind("pairing.Checked"), Layout: HBox{MarginsZero: true}, Children: []Widget{
							LineEdit{AssignTo: &pairAddr, CueBanner: "IP:порт сопряжения"},
							LineEdit{AssignTo: &pairCode, MaxLength: 6, PasswordMode: true, CueBanner: "6 цифр ADB"},
							PushButton{Text: "Сопрячь", OnClicked: pairPhone},
						}},
						Label{Text: "IP и порт на главном экране беспроводной отладки"},
						LineEdit{AssignTo: &connectAddr, CueBanner: "IP:порт подключения"},
					}},
				}},
			}},
			Label{Text: "Запустите службу Android и введите код с экрана телефона."},
			Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{
				LineEdit{AssignTo: &pin, MaxLength: 8, PasswordMode: true, Font: Font{Family: "Consolas", PointSize: 18}},
				PushButton{AssignTo: &button, Text: "Подключить", MinSize: Size{Width: 165, Height: 40}, OnClicked: toggle},
			}},
			CheckBox{Name: "options", Text: "Настройки"},
			Composite{Visible: Bind("options.Checked"), Layout: VBox{MarginsZero: true}, Children: []Widget{
				LineEdit{AssignTo: &gatewayInput, Visible: Bind("hotspot.Checked"), CueBanner: "IPv4 телефона (пусто — автоматически)"},
				CheckBox{AssignTo: &phoneDNS, Checked: true, Text: "DNS через VPN Android (иначе Cloudflare DoH)"},
				CheckBox{AssignTo: &systemStack, Checked: true, Text: "Системный стек TCP Windows (иначе gVisor)"},
			}},
			Label{AssignTo: &state, Text: "Отключено", TextColor: walk.RGB(13, 99, 104)},
			CheckBox{Name: "journal", Text: "Журнал"},
			Composite{Visible: Bind("journal.Checked"), Layout: HBox{MarginsZero: true}, Children: []Widget{
				PushButton{Text: "Копировать лог", OnClicked: copyJournal},
				PushButton{Text: "Очистить", OnClicked: clearJournal},
			}},
			TextEdit{Visible: Bind("journal.Checked"), AssignTo: &logBox, ReadOnly: true, VScroll: true},
			VSpacer{},
		}}).Create()
	if err != nil {
		walk.MsgBox(nil, "USB Bridge", err.Error(), walk.MsgBoxIconError)
		return
	}
	window.Closing().Attach(func(stop *bool, reason walk.CloseReason) {
		if pairingNow {
			*stop = true
			closing = true
			return
		}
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

var wireless, hotspot *walk.CheckBox
var reverseBox *walk.CheckBox
var gatewayInput *walk.LineEdit
var transportControls *walk.Composite
var pairAddr, pairCode, connectAddr *walk.LineEdit

var pairingNow bool

func pairPhone() {
	addr, e := endpoint(pairAddr.Text())
	if e != nil {
		report(e.Error())
		return
	}
	code := strings.TrimSpace(pairCode.Text())
	if !regexp.MustCompile("^[0-9]{6}$").MatchString(code) {
		report("Введите 6 цифр из окна сопряжения Android.")
		return
	}
	pairCode.SetText("")
	pairingNow = true
	button.SetEnabled(false)
	transportControls.SetEnabled(false)
	report("Сопряжение ADB…")
	go func() {
		timeout, stop := context.WithTimeout(context.Background(), 25*time.Second)
		defer stop()
		c := command(timeout, "platform-tools/adb.exe", "pair", addr)
		c.Stdin = strings.NewReader(code + "\n")
		result, err := c.CombinedOutput()
		msg := "Сопряжение не удалось. Проверьте адрес, код и версию ADB."
		if err == nil && strings.Contains(string(result), "Successfully paired") {
			msg = "Сопряжено. Введите порт подключения с главного экрана отладки."
		}
		report(msg)
		window.Synchronize(func() {
			pairingNow = false
			if closing {
				window.Close()
				return
			}
			transportControls.SetEnabled(true)
			button.SetEnabled(true)
		})
	}()
}
