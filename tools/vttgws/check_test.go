package main

import (
	"net"
	"strings"
	"testing"
	"time"
)

// адрес принимает TCP, а на ClientHello молчит или рвёт — это «tls»; закрытый порт — «tcp»
func TestCheckStages(t *testing.T) {
	old, oldPort := front, frontPort
	defer func() { front, frontPort = old, oldPort }()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, frontPort, _ = net.SplitHostPort(l.Addr().String())
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { b := make([]byte, 1); _, _ = c.Read(b); c.Close() }()
		}
	}()
	front = "127.0.0.1"
	if r := checkRun([]string{"2", "4"}, time.Second); !strings.HasPrefix(r, "tls ") {
		t.Fatal(r)
	}
	l.Close()
	if r := checkRun([]string{"2"}, time.Second); !strings.HasPrefix(r, "tcp ") {
		t.Fatal(r)
	}
}
