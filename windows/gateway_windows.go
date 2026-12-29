package main

import (
	"context"
	"errors"
	"github.com/lxn/walk"
	"golang.org/x/sys/windows"
	"io"
	"net"
	"unsafe"
)

func gateway() (string, error) {
	size := uint32(16384)
	for tries := 0; tries < 3; tries++ {
		buf := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_INET, windows.GAA_FLAG_INCLUDE_GATEWAYS, 0, first, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if err != nil {
			return "", err
		}
		for a := first; a != nil; a = a.Next {
			if a.OperStatus != windows.IfOperStatusUp || a.IfType != windows.IF_TYPE_IEEE80211 {
				continue
			}
			for g := a.FirstGatewayAddress; g != nil; g = g.Next {
				if ip := g.Address.IP(); ip.To4() != nil && ip.IsPrivate() {
					return net.JoinHostPort(ip.String(), "28482"), nil
				}
			}
		}
		break
	}
	return "", errors.New("Подключитесь к точке доступа или введите IP шлюза в настройках")
}

func startHotspot(ctx context.Context, addr, code string) (func(), error) {
	report("Подключение к телефону " + addr + "…")
	discovery, id, err := phoneTLS(ctx, addr, nil)
	if err != nil {
		record("TLS " + addr + " " + err.Error())
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, errors.New("TCP подключён, но связь оборвалась до проверки TLS. Проверьте журнал LAN и TLS на телефоне")
		}
		return nil, err
	}
	ip := discovery.LocalAddr().(*net.TCPAddr).IP
	ctx = context.WithValue(ctx, localKey{}, ip)
	record("LAN IPv4 ПК " + ip.String())
	discovery.Close()
	answer := make(chan bool, 1)
	window.Synchronize(func() {
		if ctx.Err() != nil {
			answer <- false
			return
		}
		answer <- walk.MsgBox(window, "Проверка телефона", "Отпечаток сертификата\n\n"+id.display()+"\n\nОн совпадает с отпечатком на телефоне?", walk.MsgBoxYesNo|walk.MsgBoxDefButton2|walk.MsgBoxIconQuestion) == walk.DlgCmdYes
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case ok := <-answer:
		if !ok {
			return nil, errors.New("Подключение отменено")
		}
	}
	return forwardTLS(ctx, addr, id, code, record)
}

func wifiPC(addr string) (string, error) {
	c, e := net.Dial("udp4", addr)
	if e != nil {
		return "", e
	}
	defer c.Close()
	ip := c.LocalAddr().(*net.UDPAddr).IP
	if !ip.IsPrivate() {
		return "", errors.New("Нет локального IPv4 ПК")
	}
	return ip.String(), nil
}
func showPC() {
	if !reverseBox.Checked() {
		return
	}
	addr, e := gateway()
	if e != nil {
		report(e.Error())
		return
	}
	ip, e := wifiPC(addr)
	if e != nil {
		report(e.Error())
		return
	}
	report("Введите на телефоне IPv4 ПК " + ip + " и запустите службу")
}
