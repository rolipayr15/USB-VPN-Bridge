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
		raw, e = (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp4", addr)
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

func forwardTLS(ctx context.Context, addr string, id certID) (func(), error) {
	l, e := net.Listen("tcp4", "127.0.0.1:28480")
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		for {
			local, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer local.Close()
				remote, _, err := phoneTLS(ctx, addr, &id)
				if err != nil {
					return
				}
				defer remote.Close()
				stop := context.AfterFunc(ctx, func() { local.Close(); remote.Close() })
				defer stop()
				go func() {
					_, err := io.Copy(remote, local)
					if err != nil {
						remote.Close()
						return
					}
					remote.(*tls.Conn).CloseWrite()
				}()
				io.Copy(local, remote)
			}()
		}
	}()
	return func() { cancel(); l.Close() }, nil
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
