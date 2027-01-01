package main

// Замер задержки: отдельный экземпляр ядра без tun, у каждого сервера свой outbound; спрашиваем через clash API на 127.0.0.1
// (случайный порт и пароль, живёт несколько секунд). Соединения — с меткой ядра, поэтому и при включённом VPN идут напрямую.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const testURL = "http://www.gstatic.com/generate_204"
const delayURL = "https://www.gstatic.com/generate_204" // clash API с 1.14 меряет только по https

func randHex(n int) string { b := make([]byte, n); rand.Read(b); return hex.EncodeToString(b) }

func freePort() int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 39077
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func coreCmd(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, coreBin(), args...)
	c.Dir = dataDir
	c.SysProcAttr = coreAttr()
	// корни для проверки задержки: она берёт системные, а /etc/ssl на Android нет
	c.Env = append(os.Environ(), "HOME="+dataDir, "SSL_CERT_FILE="+caFile())
	return c
}

var badOut = regexp.MustCompile(`outbounds?\[(\d+)\]`)
var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// validate — какие серверы ядро не принимает: негодный один не должен ронять замер остальных
func validate(list []Server) error {
	if len(list) == 0 {
		return nil
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("каталог VPN: %w", err)
	}
	bad := map[string]string{}
	work := []Server{}
	for _, s := range list {
		if s.Err == "" {
			work = append(work, s)
		}
	}
	c := loadConf()
	// Каждый проход убирает один негодный сервер. В больших подписках их бывают десятки — это не повод отказать всей подписке:
	// не успели за минуту — остальные остаются непроверенными
	end := time.Now().Add(time.Minute)
	for len(work) > 0 {
		if time.Now().After(end) {
			logf("WARNING", "проверка серверов: за минуту не успели, без проверки %d", len(work))
			break
		}
		f := filepath.Join(dataDir, "check-"+randHex(3)+".json")
		cfg := pingConfig(work, c, "1.1.1.1", 39077, "x")
		if err := writeJSON(f, cfg); err != nil {
			return fmt.Errorf("запись конфигурации для проверки: %w", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		cmd := coreCmd(ctx, "check", "-c", f)
		out, err := cmd.CombinedOutput()
		cancel()
		os.Remove(f)
		if err == nil {
			break
		}
		msg := lastLine(string(out))
		m := badOut.FindStringSubmatch(msg)
		if m == nil {
			if msg == "" {
				msg = err.Error()
			}
			return fmt.Errorf("не удалось проверить серверы: %s", cut(msg, 200))
		}
		n, _ := strconv.Atoi(m[1])
		// номер outbound -> сервер (у цепочек их несколько, первый — direct)
		at, idx := 1, -1
		for i, s := range work {
			k := len(pingOuts(s, i, c))
			if n < at+k {
				idx = i
				break
			}
			at += k
		}
		if idx < 0 || n == 0 {
			return errors.New("ошибка проверки конфигурации ядра")
		}
		if i := strings.LastIndex(msg, "]: "); i >= 0 {
			msg = msg[i+3:]
		} else if i := strings.Index(msg, "]."); i >= 0 {
			msg = msg[i+2:]
		}
		bad[work[idx].ID] = "Ядро не приняло настройки: " + cut(msg, 140)
		work = append(work[:idx:idx], work[idx+1:]...)
	}
	for i := range list {
		if e := bad[list[i].ID]; e != "" {
			list[i].Err = e
		}
	}
	return nil
}

func lastLine(s string) string {
	l := strings.Split(strings.TrimSpace(ansi.ReplaceAllString(s, "")), "\n")
	return strings.TrimSpace(l[len(l)-1])
}

// pingAll — задержка каждого сервера, мс; -1 — не ответил
func pingAll(list []Server, timeout time.Duration) (map[string]int, error) {
	res := map[string]int{}
	var work []Server
	for _, s := range list {
		if s.Err == "" {
			work = append(work, s)
		}
	}
	for len(work) > 0 {
		n := min(len(work), 60)
		if err := pingChunk(work[:n], timeout, res); err != nil {
			return res, err
		}
		work = work[n:]
	}
	return res, nil
}

func pingChunk(work []Server, timeout time.Duration, res map[string]int) error {
	c := loadConf()
	hosts := make([]string, len(work))
	for i, s := range work {
		hosts[i] = hostOf(s)
	}
	boot := pickBoot(c, hosts)
	port, secret := freePort(), randHex(16)
	f := filepath.Join(dataDir, "ping-"+randHex(3)+".json")
	if err := writeJSON(f, pingConfig(work, c, boot, port, secret)); err != nil {
		return err
	}
	defer os.Remove(f)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := coreCmd(ctx, "run", "-c", f)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Start(); err != nil {
		return errors.New("ядро не запускается: " + err.Error())
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	defer func() { cancel(); <-done }()
	api := fmt.Sprintf("http://127.0.0.1:%d", port)
	hc := &http.Client{Timeout: timeout + 3*time.Second, Transport: &http.Transport{Proxy: nil}}
	get := func(p string) (int, []byte) {
		r, _ := http.NewRequest("GET", api+p, nil)
		r.Header.Set("Authorization", "Bearer "+secret)
		x, err := hc.Do(r)
		if err != nil {
			return 0, nil
		}
		defer x.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(x.Body, 4096))
		return x.StatusCode, b
	}
	for i := 0; ; i++ {
		if st, _ := get("/version"); st == 200 {
			break
		}
		select {
		case <-done:
			return errors.New("ядро: " + cut(lastLine(buf.String()), 200))
		case <-time.After(60 * time.Millisecond):
		}
		if i > 150 {
			return errors.New("ядро не отвечает")
		}
	}
	// у группы меряем всех и берём лучшего: сам выбор ядро сделает позже
	delay := func(tag string, group bool) int {
		kind, best := "proxies", -1
		if group {
			kind = "group"
		}
		st, b := get(fmt.Sprintf("/%s/%s/delay?timeout=%d&url=%s", kind, tag, timeout.Milliseconds(), url.QueryEscape(delayURL)))
		v := map[string]any{}
		if st == 200 && json.Unmarshal(b, &v) == nil {
			for _, x := range v {
				if ms := num(x); ms > 0 && (best < 0 || ms < best) {
					best = ms
				}
			}
		}
		return best
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 12)
	for i, s := range work {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ms := -1
			for try := 0; try < 2 && ms < 0; try++ {
				ms = delay(fmt.Sprintf("s%d", i), len(s.Group) > 0)
			}
			if ms < 0 && len(s.Spare) > 0 {
				ms = delay(fmt.Sprintf("s%dr", i), len(s.Spare) > 1)
			}
			mu.Lock()
			res[s.ID] = ms
			mu.Unlock()
		}()
	}
	wg.Wait()
	return nil
}

// ---- начальный DNS: у каких серверов сейчас спрашивать адрес VPN-сервера

func sysDNS() []string {
	out, _ := sh("dumpsys", "connectivity")
	var r []string
	for _, m := range regexp.MustCompile(`DnsAddresses: \[([^\]]*)\]`).FindAllStringSubmatch(out, -1) {
		for _, a := range strings.Split(m[1], ",") {
			a = strings.Trim(strings.TrimSpace(a), "/")
			if ip := net.ParseIP(a); ip != nil && ip.To4() != nil && !strings.HasPrefix(a, "172.31.77.") {
				r = append(r, a)
			}
		}
	}
	return r
}

func askA(server, host string, mark int) bool {
	if !strings.Contains(server, ":") {
		server += ":53"
	}
	c, err := dialer(mark, "").Dial("udp4", server)
	if err != nil {
		return false
	}
	defer c.Close()
	q := make([]byte, 12, 64)
	rand.Read(q[:2])
	q[2], q[5] = 1, 1
	for _, l := range strings.Split(strings.TrimSuffix(host, "."), ".") {
		if len(l) == 0 || len(l) > 63 {
			return false
		}
		q = append(append(q, byte(len(l))), l...)
	}
	q = append(q, 0, 0, 1, 0, 1)
	for i := 0; i < 2; i++ {
		c.Write(q)
		c.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
		b := make([]byte, 1500)
		if n, err := c.Read(b); err == nil && n > 12 && b[0] == q[0] && b[1] == q[1] {
			return b[3]&15 == 0 && binary.BigEndian.Uint16(b[6:8]) > 0
		}
	}
	return false
}

// pickBoot — первый по порядку DNS, который отвечает: на части сетей чужой DNS закрыт, тогда — DNS самой сети
func pickBoot(c Conf, hosts []string) string {
	name := "ya.ru"
	for _, h := range hosts {
		if net.ParseIP(h) == nil && h != "" {
			name = h
			break
		}
	}
	list := append(strings.Fields(c["DNS_BOOTSTRAP"]), sysDNS()...)
	ok := make([]chan bool, len(list))
	for i, s := range list {
		ok[i] = make(chan bool, 1)
		go func() { ok[i] <- askA(s, name, coreMark) }()
	}
	for i, s := range list {
		if <-ok[i] {
			return s
		}
	}
	if len(list) > 0 {
		return list[0]
	}
	return "77.88.8.8"
}
