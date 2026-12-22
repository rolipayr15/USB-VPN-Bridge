package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Both requests use the same destination, SNI, HTTP Host and TLS settings.
func checkPath(ctx context.Context, host, ip, code string, proxy string) string {
	tr := &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{ServerName: host}}
	if proxy != "" {
		tr.Proxy = http.ProxyURL(&url.URL{Scheme: "socks5", Host: proxy, User: url.UserPassword("usb", code)})
	} else {
		d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP("172.29.90.1")}}
		tr.DialContext = d.DialContext
	}
	client := http.Client{Timeout: 14 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "HEAD", "https://"+ip+"/", nil)
	if err != nil {
		return "URL error"
	}
	req.Host = host
	resp, err := client.Do(req)
	if err != nil {
		return strings.ReplaceAll(err.Error(), code, "[hidden]")
	}
	resp.Body.Close()
	return fmt.Sprintf("TLS OK, HTTP %d", resp.StatusCode)
}

var domainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

func comparePaths(parent context.Context, host, code string, log func(string)) {
	ctx, stop := context.WithTimeout(parent, 40*time.Second)
	defer stop()
	if len(host) > 253 || !domainPattern.MatchString(host) {
		log("TEST Введите домен без https:// и пути")
		return
	}
	addrs, err := net.InterfaceAddrs()
	ready := false
	for _, a := range addrs {
		if a.String() == "172.29.90.1/30" {
			ready = true
		}
	}
	if err != nil || !ready {
		log("TEST Дождитесь запуска TUN")
		return
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	if err != nil || len(ips) == 0 {
		log(fmt.Sprintf("TEST DNS %s: %v", host, err))
		return
	}
	ip := ips[0].String()
	log("TEST " + host + " " + ip + " • сравнение TCP/443")
	tun := checkPath(ctx, host, ip, code, "")
	usb := checkPath(ctx, host, ip, code, "127.0.0.1:28480")
	log("TEST " + host + " " + ip + " TUN: " + tun)
	log("TEST " + host + " " + ip + " USB SOCKS: " + usb)
}
