package main

import (
	"bufio"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

//go:embed pc.json
var config string

func adb(args ...string) (string, error) {
	ctx, stop := context.WithTimeout(context.Background(), 12*time.Second)
	defer stop()
	c := exec.CommandContext(ctx, "adb", append([]string{"-d"}, args...)...)
	c.Stderr = os.Stderr
	b, e := c.Output()
	if e != nil {
		return "", fmt.Errorf("ADB: %w", e)
	}
	return strings.TrimSpace(string(b)), nil
}

func verify(addr, code string) error {
	c, e := net.DialTimeout("tcp4", addr, 3*time.Second)
	if e != nil {
		return e
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	for _, pair := range [][2]string{{"\x05\x01\x02", "\x05\x02"}, {"\x01\x03usb\x08" + code, "\x01\x00"}, {"U", "USB-DNS1"}} {
		if _, e = io.WriteString(c, pair[0]); e != nil {
			return e
		}
		b := make([]byte, len(pair[1]))
		if _, e = io.ReadFull(c, b); e != nil {
			return e
		}
		if string(b) != pair[1] {
			return errors.New("проверьте код и версию Android Beta 5")
		}
	}
	return nil
}

func run() error {
	path, e := os.Executable()
	if e != nil {
		return e
	}
	engine := filepath.Join(filepath.Dir(path), "sing-box")
	if _, e = os.Stat(engine); e != nil {
		return e
	}
	if _, e = adb("get-state"); e != nil {
		return e
	}
	if os.Geteuid() != 0 {
		c := exec.Command("sudo", "-v")
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		if e = c.Run(); e != nil {
			return e
		}
	}
	fmt.Fprint(os.Stderr, "Код Android (8 цифр): ")
	code, e := bufio.NewReader(os.Stdin).ReadString('\n')
	if e != nil {
		return e
	}
	code = strings.TrimSpace(code)
	if !regexp.MustCompile("^[0-9]{8}$").MatchString(code) {
		return errors.New("ожидалось 8 цифр")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	if _, e = adb("forward", "--no-rebind", "tcp:28480", "tcp:28481"); e != nil {
		return e
	}
	defer adb("forward", "--remove", "tcp:28480")
	check := func() error { return verify("127.0.0.1:28480", code) }
	if e = check(); e != nil {
		return fmt.Errorf("служба Android: %w", e)
	}
	args := []string{engine, "run", "-c", "stdin"}
	if os.Geteuid() != 0 {
		args = append([]string{"sudo", "-n", "--"}, args...)
	}
	c := exec.Command(args[0], args[1:]...)
	c.Stdin = strings.NewReader(strings.Replace(config, "PIN", code, 1))
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	if e = c.Start(); e != nil {
		return e
	}
	fmt.Fprintln(os.Stderr, "USB-DNS1 OK • запуск TUN • Ctrl+C для выхода")
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case e := <-done:
			return e
		case <-ctx.Done():
			c.Process.Signal(syscall.SIGTERM)
			<-done
			return nil
		case <-tick.C:
			if e = check(); e != nil {
				c.Process.Signal(syscall.SIGTERM)
				<-done
				return fmt.Errorf("связь с телефоном потеряна: %w", e)
			}
		}
	}
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("USB Bridge 1.0")
		return
	}
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
