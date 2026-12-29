package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

type localKey struct{}
type cacheKey struct{}
type certID [sha256.Size]byte

func (id certID) display() string {
	return fmt.Sprintf("%X %X %X %X", id[:2], id[2:4], id[4:6], id[6:8])
}

// Discovery exchanges no application data. The user authenticates the
// fingerprint before dialing any connection carrying SOCKS credentials.
func phoneTLS(ctx context.Context, addr string, expected *certID) (net.Conn, certID, error) {
	var actual certID
	cfg := &tls.Config{
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true, // private AndroidKeyStore certificate, pinned below
		VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) == 0 {
				return errors.New("нет сертификата")
			}
			actual = sha256.Sum256(s.PeerCertificates[0].Raw)
			if expected != nil && actual != *expected {
				return errors.New("сертификат телефона изменился")
			}
			return nil
		},
	}
	if expected != nil {
		cfg.ClientSessionCache, _ = ctx.Value(cacheKey{}).(tls.ClientSessionCache)
	}
	var raw net.Conn
	if incoming, ok := ctx.Value(reverseKey{}).(chan net.Conn); ok {
		wait := 8 * time.Second
		if expected == nil {
			wait = 30 * time.Second
		}
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case raw = <-incoming:
			if raw == nil {
				return nil, actual, net.ErrClosed
			}
		case <-ctx.Done():
			return nil, actual, ctx.Err()
		case <-timer.C:
			return nil, actual, errors.New("Нет входящего TCP от телефона. Проверьте IP, Bypass LAN и брандмауэр Windows")
		}
		raw.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if _, e := raw.Write([]byte{0x42}); e != nil {
			raw.Close()
			return nil, actual, e
		}
		raw.SetWriteDeadline(time.Time{})
	} else {
		var e error
		dial := &net.Dialer{Timeout: 5 * time.Second}
		if ip, ok := ctx.Value(localKey{}).(net.IP); ok {
			dial.LocalAddr = &net.TCPAddr{IP: ip}
		}
		raw, e = dial.DialContext(ctx, "tcp4", addr)
		if e != nil {
			return nil, actual, fmt.Errorf("TCP до телефона не установлен. Попробуйте обратный Wi-Fi (%w)", e)
		}
	}
	hs, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	c := tls.Client(raw, cfg)
	if e := c.HandshakeContext(hs); e != nil {
		raw.Close()
		return nil, actual, fmt.Errorf("TLS после TCP (%s) %w", raw.LocalAddr(), e)
	}
	return c, actual, nil
}

// Separate listeners reserve handshake capacity before the phone sees SOCKS.
func forwardTLS(ctx context.Context, addr string, id certID, code string, log func(string)) (func(), error) {
	regular, e := net.Listen("tcp4", "127.0.0.1:28480")
	if e != nil {
		return nil, e
	}
	priority, e := net.Listen("tcp4", "127.0.0.1:28479")
	if e != nil {
		regular.Close()
		return nil, e
	}
	ctx, cancel := context.WithCancel(context.WithValue(ctx, cacheKey{}, tls.NewLRUClientSessionCache(8)))
	serve := func(l net.Listener, n, limit int) {
		lanes := make([]poolSlot, n)
		active := make(chan struct{}, limit)
		i := 0
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			select {
			case active <- struct{}{}:
			default:
				c.Close()
				continue
			}
			slot := &lanes[i%n]
			i++
			go func() {
				defer func() { <-active }()
				defer c.Close()
				lane, e := slot.get(ctx, addr, id, code)
				if e != nil && ctx.Err() == nil {
					log(e.Error())
				}
				if lane != nil {
					lane.relay(c)
				}
			}()
		}
	}
	go serve(regular, 4, 240)
	go serve(priority, 2, 64)
	return func() { cancel(); regular.Close(); priority.Close() }, nil
}

// Keep a single authenticated control socket alive across traffic bursts.
type heartbeat struct{ conn net.Conn }

func (h *heartbeat) close() {
	if h.conn != nil {
		h.conn.Close()
		h.conn = nil
	}
}
func (h *heartbeat) ping(code string) (err error) {
	defer func() {
		if err != nil {
			h.close()
		}
	}()
	if h.conn == nil {
		h.conn, err = net.DialTimeout("tcp4", "127.0.0.1:28479", 2*time.Second)
		if err != nil {
			return err
		}
		h.conn.SetDeadline(time.Now().Add(10 * time.Second))
		if _, err = io.WriteString(h.conn, "\x05\x01\x02\x01\x03usb\x08"+code); err != nil {
			return err
		}
		var auth [4]byte
		if _, err = io.ReadFull(h.conn, auth[:]); err != nil {
			return err
		}
		if auth != [4]byte{5, 2, 1, 0} {
			return errors.New("Wi-Fi auth failed")
		}
	}
	h.conn.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err = h.conn.Write([]byte{0x56}); err != nil {
		return err
	}
	var b [1]byte
	if _, err = io.ReadFull(h.conn, b[:]); err != nil {
		return err
	}
	if b[0] != 0x56 {
		return errors.New("Wi-Fi heartbeat protocol")
	}
	return nil
}

type reverseKey struct{}

func reverseContext(parent context.Context, local, phone string) (context.Context, func(), error) {
	l, err := net.Listen("tcp4", net.JoinHostPort(local, "28486"))
	if err != nil {
		return parent, nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	incoming := make(chan net.Conn)
	go func() {
		defer close(incoming)
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			if !c.RemoteAddr().(*net.TCPAddr).IP.Equal(net.ParseIP(phone)) {
				c.Close()
				continue
			}
			select {
			case incoming <- c:
			case <-ctx.Done():
				c.Close()
				return
			}
		}
	}()
	return context.WithValue(ctx, reverseKey{}, incoming), func() { cancel(); l.Close() }, nil
}
