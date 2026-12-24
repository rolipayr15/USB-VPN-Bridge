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
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{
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
	}}
	c, e := d.DialContext(ctx, "tcp4", addr)
	return c, actual, e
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
