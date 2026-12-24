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
	stop, e := forwardTLS(ctx, addr, id)
	if e != nil {
		t.Fatal(e)
	}
	defer stop()
	fmt.Println("ready")
	time.Sleep(time.Minute)
}
