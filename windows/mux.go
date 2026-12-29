package main

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// Wire format matches android/Mux.java. Each direction can have at most
// 16 unacknowledged data frames per stream. Never wait for a local reader
// in the shared receive loop.
const (
	openFrame = iota
	finFrame
	resetFrame
	creditFrame
	pingFrame
	chunk = 16378
)

type stream struct {
	down    chan []byte
	credits chan struct{}
	done    chan struct{}
}
type lane struct {
	net.Conn
	writeMu sync.Mutex
	streams sync.Map
	next    atomic.Uint32
	done    chan struct{}
}

func (l *lane) send(id uint32, kind int, b []byte) error {
	buf := make([]byte, 6+len(b))
	binary.BigEndian.PutUint32(buf, id)
	binary.BigEndian.PutUint16(buf[4:], uint16(kind+len(b)))
	copy(buf[6:], b)
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	l.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, e := l.Write(buf)
	if e != nil {
		l.Close()
	}
	return e
}
func (l *lane) readLoop() {
	defer l.Close()
	defer close(l.done)
	var hdr [6]byte
	for {
		l.SetReadDeadline(time.Now().Add(20 * time.Second))
		if _, e := io.ReadFull(l, hdr[:]); e != nil {
			return
		}
		id := binary.BigEndian.Uint32(hdr[:])
		kind := int(binary.BigEndian.Uint16(hdr[4:]))
		var b []byte
		if kind > pingFrame {
			if kind > chunk+pingFrame {
				return
			}
			b = make([]byte, kind-pingFrame)
			if _, e := io.ReadFull(l, b); e != nil {
				return
			}
		}
		v, ok := l.streams.Load(id)
		if !ok {
			continue
		}
		s := v.(*stream)
		switch kind {
		case creditFrame:
			for i := 0; i < 8; i++ {
				select {
				case <-s.credits:
				default:
					return
				}
			}
		case finFrame:
			b = []byte{}
		case resetFrame:
		default:
			if b == nil {
				return
			}
		}
		if kind != creditFrame {
			select {
			case s.down <- b:
			default:
				return
			}
		}
	}
}
func (l *lane) relay(c net.Conn) {
	id := l.next.Add(1)
	s := &stream{make(chan []byte, 18), make(chan struct{}, 16), make(chan struct{})}
	l.streams.Store(id, s)
	defer l.streams.Delete(id)
	defer close(s.done)
	if l.send(id, openFrame, nil) != nil {
		return
	}
	defer l.send(id, resetFrame, nil)
	failed := make(chan struct{})
	go func() {
		buf := make([]byte, chunk)
		for {
			n, e := c.Read(buf)
			if n > 0 {
				select {
				case s.credits <- struct{}{}:
				case <-s.done:
					return
				}
				if l.send(id, pingFrame, buf[:n]) != nil {
					return
				}
			}
			if e != nil {
				if e == io.EOF {
					l.send(id, finFrame, nil)
				} else {
					close(failed)
				}
				return
			}
		}
	}()
	consumed := 0
	for {
		select {
		case <-failed:
			return
		case <-l.done:
			return
		case b := <-s.down:
			if b == nil {
				return
			}
			if len(b) == 0 {
				c.(*net.TCPConn).CloseWrite()
				continue
			}
			c.SetWriteDeadline(time.Now().Add(30 * time.Second))
			if _, e := c.Write(b); e != nil {
				return
			}
			consumed++
			if consumed%8 == 0 && l.send(id, creditFrame, nil) != nil {
				return
			}
		}
	}
}

type poolSlot struct {
	sync.Mutex
	current *lane
	retry   time.Time
}

func (p *poolSlot) get(ctx context.Context, addr string, id certID, code string) (*lane, error) {
	p.Lock()
	defer p.Unlock()
	if p.current != nil {
		select {
		case <-p.current.done:
			p.current = nil
		default:
			return p.current, nil
		}
	}
	if time.Now().Before(p.retry) {
		return nil, nil
	}
	p.retry = time.Now().Add(time.Second)
	c, _, e := phoneTLS(ctx, addr, &id)
	if e != nil {
		return nil, e
	}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	c.SetDeadline(time.Now().Add(8 * time.Second))
	var reply [5]byte
	if _, e = io.WriteString(c, "\x05\x01\x02\x01\x03usb\x08"+code+"\x57"); e == nil {
		_, e = io.ReadFull(c, reply[:])
	}
	if e != nil || reply != [5]byte{5, 2, 1, 0, 0x57} {
		stop()
		c.Close()
		return nil, errors.New("Wi-Fi MUX: проверьте код и обновите обе программы до Beta 13")
	}
	c.SetDeadline(time.Time{})
	l := &lane{Conn: c, done: make(chan struct{})}
	p.retry = time.Time{}
	p.current = l
	go l.readLoop()
	go func() {
		defer stop()
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-l.done:
				return
			case <-t.C:
				if l.send(0, pingFrame, nil) != nil {
					return
				}
			}
		}
	}()
	return l, nil
}
