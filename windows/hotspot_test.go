package main

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestJavaProxy(t *testing.T) {
	if os.Getenv("HOTSPOT") != "1" {
		t.Skip("launched by tests/check.py")
	}
	ctx := context.Background()
	addr := "127.0.0.1:28485"
	if os.Getenv("REVERSE") == "1" {
		var stop func()
		var err error
		ctx, stop, err = reverseContext(ctx, "127.0.0.1", "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		defer stop()
		addr = "127.0.0.1:1"
	}
	c, id, err := phoneTLS(ctx, addr, nil)
	for i := 0; err != nil && i < 20; i++ {
		time.Sleep(200 * time.Millisecond)
		c, id, err = phoneTLS(ctx, addr, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	wrong := id
	wrong[31] ^= 1
	if c, _, e := phoneTLS(ctx, addr, &wrong); e == nil {
		c.Close()
		t.Fatal("accepted different fingerprint")
	}
	stop, e := forwardTLS(ctx, addr, id, "12345678", func(s string) { t.Log(s) })
	if e != nil {
		t.Fatal(e)
	}
	defer stop()
	var h heartbeat
	defer h.close()
	for i := 0; i < 3; i++ {
		if err := h.ping("12345678"); err != nil {
			t.Fatal(err)
		}
	}
	// Tear down one transport while the priority heartbeat remains live.
	var testSlot poolSlot
	first, e := testSlot.get(ctx, addr, id, "12345678")
	if e != nil {
		t.Fatal(e)
	}
	first.Close()
	select {
	case <-first.done:
	case <-time.After(3 * time.Second):
		t.Fatal("lane stuck")
	}
	second, e := testSlot.get(ctx, addr, id, "12345678")
	if e != nil || second == nil || second == first {
		t.Fatal("reopen", e)
	}
	defer second.Close()
	if e = h.ping("12345678"); e != nil {
		t.Fatal(e)
	}
	fmt.Println("ready")
	time.Sleep(time.Minute)
}
