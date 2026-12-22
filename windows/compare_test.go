package main

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// A local SOCKS endpoint must see the selected IPv4 address, not a second DNS lookup.
func TestCompareSOCKS(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	done := make(chan bool, 1)
	go func() {
		c, e := l.Accept()
		if e != nil {
			done <- false
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(4 * time.Second))
		read := func(n int) string { b := make([]byte, n); io.ReadFull(c, b); return string(b) }
		if read(4) != "\x05\x02\x00\x02" {
			done <- false
			return
		}
		c.Write([]byte{5, 2})
		if read(14) != "\x01\x03usb\x0812345678" {
			done <- false
			return
		}
		c.Write([]byte{1, 0})
		if read(10) != "\x05\x01\x00\x01\xc0\x00\x02\x01\x01\xbb" {
			done <- false
			return
		}
		c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
		b := make([]byte, 4096)
		n, _ := c.Read(b)
		done <- n > 5 && b[0] == 22 && strings.Contains(string(b[:n]), "example.com")
		c.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
	}()
	result := checkPath(context.Background(), "example.com", "192.0.2.1", "12345678", l.Addr().String())
	if !<-done || !strings.Contains(result, "HTTP response to HTTPS client") || strings.Contains(result, "12345678") {
		t.Fatal(result)
	}
}
