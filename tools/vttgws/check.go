package main

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// dialCtl — check с -dev: соединения только через сеть оператора, мимо поднятого VPN
var dialCtl func(network, address string, c syscall.RawConn) error

var frontPort = "443" // меняет только тест

// объём, после которого обрыва «на 16–20 КБ» уже нет
const checkBytes = 24 << 10

// checkRun — доступен ли веб-фронтенд Telegram, ступенями. Одна строка: «<итог> <мс> <байт> <ДЦ через запятую или ->».
// Итог: ok; tcp — адрес не отвечает (стратегии обхода не помогут); tls — рвут по имени сайта; proto — TLS прошёл, а ДЦ
// молчат; data — ДЦ отвечают, но передача встала.
func checkRun(list []string, timeout time.Duration) string {
	t0 := time.Now()
	line := func(stage string, n int, dcs string) string {
		return fmt.Sprintf("%s %d %d %s", stage, time.Since(t0).Milliseconds(), n, dcs)
	}
	var err error
	for i := 0; i < 2; i++ { // один потерянный SYN — ещё не блокировка по адресу
		var c net.Conn
		if c, err = (&net.Dialer{Timeout: timeout / 2, Control: dialCtl}).Dial("tcp4", net.JoinHostPort(front, frontPort)); err == nil {
			c.Close()
			break
		}
	}
	if err != nil {
		return line("tcp", 0, "-")
	}
	errs := make([]error, len(list))
	var (
		wg   sync.WaitGroup
		n    int
		full bool
		derr error
	)
	for i, s := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dc, _ := strconv.Atoi(strings.TrimSpace(s))
			errs[i] = probeWS(dc, timeout)
		}()
	}
	wg.Add(1)
	go func() { defer wg.Done(); n, full, derr = checkData(timeout) }()
	wg.Wait()
	var ok []string
	tlsPassed := false
	for i, e := range errs {
		if e == nil {
			ok = append(ok, strings.TrimSpace(list[i]))
		} else if !strings.HasPrefix(e.Error(), "tls:") && !strings.HasPrefix(e.Error(), "tcp:") {
			tlsPassed = true
		}
	}
	switch {
	case len(ok) == 0 && !tlsPassed:
		return line("tls", n, "-")
	case len(ok) == 0:
		return line("proto", n, "-")
	case derr != nil && !full && n > 0 && n < checkBytes:
		return line("data", n, strings.Join(ok, ","))
	}
	// страница не отдалась вовсе (свой адрес фронтенда без сайта) — ДЦ ответили, объём проверить нечем
	return line("ok", n, strings.Join(ok, ","))
}

// checkData качает страницу веб-версии (~34 КБ) с того же адреса и с тем же именем kws2, что у приложения
func checkData(timeout time.Duration) (n int, full bool, err error) {
	raw, err := (&net.Dialer{Timeout: timeout, Control: dialCtl}).Dial("tcp4", net.JoinHostPort(front, frontPort))
	if err != nil {
		return 0, false, err
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(timeout))
	tc := tls.Client(raw, &tls.Config{ServerName: "kws2.web.telegram.org", InsecureSkipVerify: true, NextProtos: []string{"http/1.1"}})
	if _, err = io.WriteString(tc, "GET /k/ HTTP/1.1\r\nHost: web.telegram.org\r\nConnection: close\r\n\r\n"); err != nil {
		return 0, false, err
	}
	r, err := http.ReadResponse(bufio.NewReader(tc), nil)
	if err != nil {
		return 0, false, err
	}
	defer r.Body.Close()
	m, err := io.Copy(io.Discard, r.Body)
	return int(m), err == nil, err
}
