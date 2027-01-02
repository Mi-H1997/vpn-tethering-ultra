// vttgws — Telegram (приложение) напрямую через веб-фронтенд 149.154.167.220.
//
// Модуль перенаправляет (iptables REDIRECT) TCP приложений телефона и раздачи к сетям ДЦ 2 и 4 сюда. Приложение
// говорит с ДЦ напрямую по MTProto с обфускацией obfuscated2 без секрета: ключи — в его же первых 64 байтах.
// Здесь их снимаем, узнаём ДЦ (из заголовка, иначе по адресу) и переносим поток в WebSocket веб-клиента:
// TLS на 149.154.167.220 с именем kwsN.web.telegram.org, путь /apiws, свой заголовок obfuscated2, каждый пакет
// MTProto — отдельным сообщением WebSocket. Тот же путь, что у tg-ws-proxy (Flowseal, MIT), только прозрачно:
// в приложении ничего настраивать не надо. Какие ДЦ отвечают через фронтенд, решает проверка модуля (probe) на
// каждой сети: перенаправляются только их сети. 31.12 (через VPN ПК) ответили все пять; 08.11 на YOTA через WARP
// kws1/kws5 рвали TLS — там проверялся и сертификат, здесь он не нужен.
//
//	vttgws run   -listen 0.0.0.0:18090 [-front 149.154.167.220] [-v]
//	vttgws probe [-front 149.154.167.220] [-dc 2,4]   — req_pq_multi через фронтенд, 0 = ответил каждый ДЦ
//	vttgws check [-dev rmnet_data2] [-dc 1,2,3,4,5]   — где рвётся: адрес, TLS по имени, ответ ДЦ, объём (check.go)
//	vttgws mtp   -to 149.154.167.51:443               — то же напрямую к адресу (проверка стенда через REDIRECT)
//	vttgws relay -listen 0.0.0.0:18091 -dev tun0      — раздача через VPN, который режет чужие соединения (relay.go)
//	vttgws cap   -dev rndis0,tun77,rmnet_data2 -sec 20 — захват для логов: где встало каждое соединение (cap_linux.go)
//	vttgws dnsq  -to 198.18.0.2 -name ya.ru           — адреса A от DNS-сервера, по строке (dnsq.go)
//
// TLS без проверки сертификата: содержимое и так шифрует MTProto, а сервер приложение проверяет само (RSA, DH);
// проверка мешала бы только там, где HTTPS-фильтр (AdGuard) подменяет сертификат.
package main

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// по строке на соединение — только с подробным журналом (LOG_VERBOSE → VT_VERBOSE=1); SESS нужны модулю всегда
func verbosef(f string, a ...any) {
	if os.Getenv("VT_VERBOSE") == "1" {
		log.Printf(f, a...)
	}
}

var (
	tagAbridged     = []byte{0xef, 0xef, 0xef, 0xef}
	tagIntermediate = []byte{0xee, 0xee, 0xee, 0xee}
	tagPadded       = []byte{0xdd, 0xdd, 0xdd, 0xdd}
)

const (
	protoAbridged = iota
	protoIntermediate
	protoPadded
)

// сеанс с ответами от 64 КБ — фронтенд точно возит; меньше 24 КБ при оставшихся без ответа запросах — заморозка
// (у ТСПУ порог около 16 КБ на соединение к зарубежным адресам)
const (
	sessGood   = 64 << 10
	sessFreeze = 24 << 10
)

var (
	front   = "149.154.167.220"
	verbose bool
	nConn   atomic.Int64
	nFail   atomic.Int64
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: vttgws run|probe|check|mtp|relay|dnsq|cap [flags]")
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	listen := fs.String("listen", "0.0.0.0:18090", "адрес для REDIRECT")
	fs.StringVar(&front, "front", front, "адрес веб-фронтенда Telegram")
	dcs := fs.String("dc", "2,4", "probe: какие ДЦ проверить")
	to := fs.String("to", "", "mtp: адрес:порт; dnsq: DNS-сервер")
	qname := fs.String("name", "www.google.com", "dnsq: имя")
	dev := fs.String("dev", "", "relay: интерфейс VPN (без -mark — SO_BINDTODEVICE)")
	mark := fs.String("mark", "", "relay: метка сети VPN (SO_MARK), как у netd")
	clients := fs.String("clients", "", "cap: какие из -dev — устройства раздачи")
	sec := fs.Int("sec", 20, "cap: сколько секунд слушать (устройства — в -dev, от клиента к серверу)")
	timeout := fs.Duration("timeout", 8*time.Second, "probe/mtp: тайм-аут")
	fs.BoolVar(&verbose, "v", false, "каждое соединение в журнал")
	_ = fs.Parse(os.Args[2:])
	log.SetFlags(log.Ldate | log.Ltime)

	switch os.Args[1] {
	case "run":
		run(*listen)
	case "relay":
		m, _ := strconv.ParseInt(*mark, 0, 64)
		relayRun(*listen, *dev, int(m))
	case "probe":
		// все ДЦ разом: закрытый фронтенд — один тайм-аут, а не по одному на ДЦ
		list := strings.Split(*dcs, ",")
		res := make([]string, len(list))
		var wg sync.WaitGroup
		for i, s := range list {
			wg.Add(1)
			go func(i, dc int) {
				defer wg.Done()
				t0 := time.Now()
				if err := probeWS(dc, *timeout); err != nil {
					res[i] = fmt.Sprintf("DC%d FAIL %v", dc, err)
				} else {
					res[i] = fmt.Sprintf("DC%d OK %d ms", dc, time.Since(t0).Milliseconds())
				}
			}(i, func() int { d, _ := strconv.Atoi(strings.TrimSpace(s)); return d }())
		}
		wg.Wait()
		ok := true
		for _, r := range res {
			fmt.Println(r)
			ok = ok && strings.Contains(r, " OK ")
		}
		if !ok {
			os.Exit(1)
		}
	case "check":
		if *dev != "" {
			dialCtl = bindDev(*dev)
		}
		r := checkRun(strings.Split(*dcs, ","), *timeout)
		fmt.Println(r)
		if !strings.HasPrefix(r, "ok ") {
			os.Exit(1)
		}
	case "cap":
		capRun(*dev, *clients, *sec)
	case "dnsq":
		ips, err := dnsQuery(*to, *qname, *timeout)
		if err != nil {
			fmt.Printf("FAIL %v\n", err)
			os.Exit(1)
		}
		for _, ip := range ips {
			fmt.Println(ip)
		}
	case "mtp":
		t0 := time.Now()
		c, err := net.DialTimeout("tcp", *to, *timeout)
		if err == nil {
			err = reqPQ(c, *timeout)
			c.Close()
		}
		if err != nil {
			fmt.Printf("%s FAIL %v\n", *to, err)
			os.Exit(1)
		}
		fmt.Printf("%s OK %d ms\n", *to, time.Since(t0).Milliseconds())
	default:
		fmt.Fprintln(os.Stderr, "usage: vttgws run|probe|check|mtp|relay|dnsq|cap [flags]")
		os.Exit(2)
	}
}

func run(addr string) {
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		log.Fatalf("ERROR listen: %v", err)
	}
	log.Printf("START %s -> %s", addr, front)
	go func() {
		for range time.Tick(5 * time.Minute) {
			log.Printf("STAT conns=%d fails=%d", nConn.Load(), nFail.Load())
		}
	}()
	for {
		c, err := ln.Accept()
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go handle(c.(*net.TCPConn))
	}
}

func ctr(key, iv []byte) cipher.Stream {
	b, _ := aes.NewCipher(key)
	return cipher.NewCTR(b, iv)
}

func reversed(b []byte) []byte {
	r := make([]byte, len(b))
	for i := range b {
		r[len(b)-1-i] = b[i]
	}
	return r
}

// clientSide — шифр приложения: dec — от него, enc — к нему (nil — поток без обфускации)
type clientSide struct {
	dec, enc cipher.Stream
	proto    int
	dc       int // со знаком: минус — медиа; 0 — не указан
	rest     []byte
}

func parseInit(h []byte) (*clientSide, error) {
	switch {
	case h[0] == 0xef:
		return &clientSide{proto: protoAbridged, rest: h[1:]}, nil
	case bytes.Equal(h[:4], tagIntermediate):
		return &clientSide{proto: protoIntermediate, rest: h[4:]}, nil
	case bytes.Equal(h[:4], tagPadded):
		return &clientSide{proto: protoPadded, rest: h[4:]}, nil
	}
	cs := &clientSide{dec: ctr(h[8:40], h[40:56])}
	r := reversed(h[8:56])
	cs.enc = ctr(r[:32], r[32:48])
	d := make([]byte, 64)
	cs.dec.XORKeyStream(d, h)
	switch {
	case bytes.Equal(d[56:60], tagAbridged):
		cs.proto = protoAbridged
	case bytes.Equal(d[56:60], tagIntermediate):
		cs.proto = protoIntermediate
	case bytes.Equal(d[56:60], tagPadded):
		cs.proto = protoPadded
	default:
		return nil, errors.New("не MTProto (нет метки протокола)")
	}
	cs.dc = int(int16(binary.LittleEndian.Uint16(d[60:62])))
	return cs, nil
}

// dcByAddr — ДЦ по адресу, когда приложение не указало его в заголовке. Сети ДЦ 4 — по tdesktop и dc_options.
func dcByAddr(ip net.IP) int {
	ip = ip.To4()
	if ip != nil && ip[0] == 91 && ip[1] == 108 && ip[2] >= 56 && ip[2] <= 59 {
		return 5
	}
	if ip == nil || ip[0] != 149 || ip[1] != 154 {
		return 0
	}
	switch {
	case ip[2] == 167 && (ip[3] == 91 || ip[3] == 92):
		return 4
	case ip[2] == 167:
		return 2
	case ip[2] >= 164 && ip[2] <= 166:
		return 4
	case ip[2] == 175 && ip[3] < 64:
		return 1
	case ip[2] == 175 && ip[3] < 128:
		return 3
	case ip[2] == 171:
		return 5
	}
	return 0
}

// relayInit — свой заголовок obfuscated2 к серверу и шифры (enc — к нему, dec — от него)
func relayInit(proto int, dc int) (init []byte, enc, dec cipher.Stream) {
	tag := [][]byte{tagAbridged, tagIntermediate, tagPadded}[proto]
	rnd := make([]byte, 64)
	for {
		_, _ = rand.Read(rnd)
		if rnd[0] == 0xef {
			continue
		}
		s := string(rnd[:4])
		if s == "HEAD" || s == "POST" || s == "GET " || s == "OPTI" || s == "\x16\x03\x01\x02" ||
			s == "\xee\xee\xee\xee" || s == "\xdd\xdd\xdd\xdd" {
			continue
		}
		if binary.LittleEndian.Uint32(rnd[4:8]) == 0 {
			continue
		}
		break
	}
	enc = ctr(rnd[8:40], rnd[40:56])
	r := reversed(rnd[8:56])
	dec = ctr(r[:32], r[32:48])
	ks := make([]byte, 64)
	enc.XORKeyStream(ks, make([]byte, 64)) // поток шифра: позиция 64 после заголовка, как у сервера
	init = append([]byte(nil), rnd...)
	tail := make([]byte, 8)
	copy(tail, tag)
	binary.LittleEndian.PutUint16(tail[4:6], uint16(int16(dc)))
	_, _ = rand.Read(tail[6:8])
	for i := 0; i < 8; i++ {
		init[56+i] = tail[i] ^ ks[56+i]
	}
	return init, enc, dec
}

// splitter режет открытый поток приложения на пакеты транспорта MTProto: каждый — своим сообщением WebSocket
type splitter struct {
	proto int
	buf   []byte
	bad   bool
}

func (s *splitter) push(plain []byte) [][]byte {
	s.buf = append(s.buf, plain...)
	var out [][]byte
	for len(s.buf) > 0 {
		n := s.next()
		if n < 0 {
			break
		}
		if n == 0 || s.bad { // не разобрать — дальше без нарезки
			s.bad = true
			out = append(out, s.buf)
			s.buf = nil
			break
		}
		out = append(out, append([]byte(nil), s.buf[:n]...))
		s.buf = s.buf[n:]
	}
	return out
}

// next: длина первого пакета; -1 — данных мало; 0 — не разобрать
func (s *splitter) next() int {
	b := s.buf
	if s.bad {
		return 0
	}
	if s.proto == protoAbridged {
		hl, pl := 1, int(b[0]&0x7f)*4
		if b[0]&0x7f == 0x7f {
			if len(b) < 4 {
				return -1
			}
			hl, pl = 4, (int(b[1])|int(b[2])<<8|int(b[3])<<16)*4
		}
		if pl <= 0 {
			return 0
		}
		if len(b) < hl+pl {
			return -1
		}
		return hl + pl
	}
	if len(b) < 4 {
		return -1
	}
	pl := int(binary.LittleEndian.Uint32(b) & 0x7fffffff)
	if pl <= 0 || pl > 16<<20 {
		return 0
	}
	if len(b) < 4+pl {
		return -1
	}
	return 4 + pl
}

func handle(c *net.TCPConn) {
	defer c.Close()
	nConn.Add(1)
	dst, err := origDst(c)
	if err != nil {
		log.Printf("ERROR %v: нет адреса назначения: %v", c.RemoteAddr(), err)
		return
	}
	_ = c.SetReadDeadline(time.Now().Add(15 * time.Second))
	h := make([]byte, 64)
	if _, err := io.ReadFull(c, h); err != nil {
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	cs, err := parseInit(h)
	if err != nil {
		nFail.Add(1)
		log.Printf("ERROR %v -> %v: %v", c.RemoteAddr(), dst, err)
		return
	}
	dc, media := cs.dc, false
	if dc < 0 {
		dc, media = -dc, true
	}
	if dc >= 10000 { // тестовые ДЦ — мимо
		dc = 0
	}
	if dc == 0 || dc > 5 {
		dc = dcByAddr(dst.IP)
	}
	if dc < 1 || dc > 5 {
		nFail.Add(1)
		log.Printf("ERROR %v -> %v: ДЦ %d через фронтенд не ходит", c.RemoteAddr(), dst, cs.dc)
		return
	}
	idx := dc
	if media {
		idx = -dc
	}
	ws, err := dialWS(dc, media, 8*time.Second)
	if err != nil {
		nFail.Add(1)
		log.Printf("FRONTERR %v -> %v DC%d: фронтенд: %v", c.RemoteAddr(), dst, dc, err)
		return
	}
	defer ws.Close()
	init, tgEnc, tgDec := relayInit(cs.proto, idx)
	if err := ws.Send(init); err != nil {
		nFail.Add(1)
		return
	}
	if verbose {
		verbosef("CONN %v -> %v DC%d%s", c.RemoteAddr(), dst, dc, map[bool]string{true: " media"}[media])
	}
	_ = c.SetKeepAlive(true)
	_ = c.SetKeepAlivePeriod(30 * time.Second)

	var once sync.Once
	done := make(chan struct{})
	stop := func() { once.Do(func() { close(done); c.Close(); ws.Close() }) }
	// итог сеанса по настоящему трафику — для модуля (SESS в журнале): проба req_pq мала, а ТСПУ режет и позже
	t0 := time.Now()
	var up, down, lastUp, lastDown atomic.Int64
	defer func() {
		d, u := down.Load(), up.Load()
		res := "-"
		switch {
		case d >= sessGood:
			res = "OK"
		case d < sessFreeze && lastUp.Load() > lastDown.Load() && time.Since(t0) >= 10*time.Second:
			res = "BAD" // запросы шли, ответы встали: похоже на заморозку
		}
		log.Printf("SESS %s DC%d%s down=%d up=%d dur=%ds", res, dc, map[bool]string{true: "m"}[media], d, u, int(time.Since(t0).Seconds()))
	}()

	// приложение -> сервер
	go func() {
		defer stop()
		sp := &splitter{proto: cs.proto}
		send := func(enc []byte) bool {
			plain := enc
			if cs.dec != nil {
				plain = make([]byte, len(enc))
				cs.dec.XORKeyStream(plain, enc)
			}
			up.Add(int64(len(enc)))
			lastUp.Store(time.Now().UnixMilli())
			for _, p := range sp.push(plain) {
				out := make([]byte, len(p))
				tgEnc.XORKeyStream(out, p)
				if ws.Send(out) != nil {
					return false
				}
			}
			return true
		}
		if len(cs.rest) > 0 && !send(cs.rest) {
			return
		}
		buf := make([]byte, 64<<10)
		for {
			n, err := c.Read(buf)
			if n > 0 && !send(buf[:n]) {
				return
			}
			if err != nil {
				return
			}
		}
	}()
	// сервер -> приложение
	go func() {
		defer stop()
		for {
			m, err := ws.Recv()
			if err != nil {
				return
			}
			down.Add(int64(len(m)))
			lastDown.Store(time.Now().UnixMilli())
			tgDec.XORKeyStream(m, m)
			if cs.enc != nil {
				cs.enc.XORKeyStream(m, m)
			}
			if _, err := c.Write(m); err != nil {
				return
			}
		}
	}()
	<-done
}

// ---------------------------------------------------------------- WebSocket (клиент, только то, что нужно)

type wsConn struct {
	c  net.Conn
	br *bufio.Reader
	mu sync.Mutex
}

func dialWS(dc int, media bool, timeout time.Duration) (*wsConn, error) {
	hosts := []string{fmt.Sprintf("kws%d.web.telegram.org", dc)}
	if media {
		hosts = append([]string{fmt.Sprintf("kws%d-1.web.telegram.org", dc)}, hosts...)
	}
	var last error
	for _, host := range hosts {
		w, err := dialWSHost(host, timeout)
		if err == nil {
			return w, nil
		}
		last = err
	}
	return nil, last
}

func dialWSHost(host string, timeout time.Duration) (*wsConn, error) {
	// оператор забыл соединение за время простоя — обрываем через 15 с: Telegram узнает и переподключится, а не будет ждать
	d := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second, Control: userTimeout(15*time.Second, dialCtl)}
	raw, err := d.Dial("tcp4", net.JoinHostPort(front, frontPort))
	if err != nil {
		return nil, fmt.Errorf("tcp: %w", err)
	}
	_ = raw.SetDeadline(time.Now().Add(timeout))
	tc := tls.Client(raw, &tls.Config{ServerName: host, InsecureSkipVerify: true, NextProtos: []string{"http/1.1"}})
	if err := tc.Handshake(); err != nil {
		raw.Close()
		return nil, fmt.Errorf("tls: %w", err)
	}
	key := make([]byte, 16)
	_, _ = rand.Read(key)
	req := "GET /apiws HTTP/1.1\r\nHost: " + host + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + base64.StdEncoding.EncodeToString(key) + "\r\nSec-WebSocket-Version: 13\r\n" +
		"Sec-WebSocket-Protocol: binary\r\n\r\n"
	if _, err := tc.Write([]byte(req)); err != nil {
		tc.Close()
		return nil, fmt.Errorf("ws: %w", err)
	}
	br := bufio.NewReader(tc)
	line, err := br.ReadString('\n')
	if err != nil {
		tc.Close()
		return nil, fmt.Errorf("ws: %w", err)
	}
	if f := strings.Fields(line); len(f) < 2 || f[1] != "101" {
		tc.Close()
		return nil, fmt.Errorf("ws: %s", strings.TrimSpace(line))
	}
	for {
		l, err := br.ReadString('\n')
		if err != nil {
			tc.Close()
			return nil, fmt.Errorf("ws: %w", err)
		}
		if l == "\r\n" || l == "\n" {
			break
		}
	}
	_ = raw.SetDeadline(time.Time{})
	return &wsConn{c: tc, br: br}, nil
}

func (w *wsConn) Close() { w.c.Close() }

func (w *wsConn) frame(op byte, p []byte) error {
	h := []byte{0x80 | op}
	switch n := len(p); {
	case n < 126:
		h = append(h, 0x80|byte(n))
	case n < 65536:
		h = append(h, 0x80|126, byte(n>>8), byte(n))
	default:
		h = append(h, 0x80|127)
		h = binary.BigEndian.AppendUint64(h, uint64(n))
	}
	mask := make([]byte, 4)
	_, _ = rand.Read(mask)
	h = append(h, mask...)
	out := make([]byte, len(h)+len(p))
	copy(out, h)
	for i, b := range p {
		out[len(h)+i] = b ^ mask[i&3]
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	_, err := w.c.Write(out)
	return err
}

func (w *wsConn) Send(p []byte) error { return w.frame(0x2, p) }

func (w *wsConn) Recv() ([]byte, error) {
	var msg []byte
	for {
		var hdr [2]byte
		if _, err := io.ReadFull(w.br, hdr[:]); err != nil {
			return nil, err
		}
		fin, op := hdr[0]&0x80 != 0, hdr[0]&0x0f
		n := uint64(hdr[1] & 0x7f)
		switch n {
		case 126:
			var b [2]byte
			if _, err := io.ReadFull(w.br, b[:]); err != nil {
				return nil, err
			}
			n = uint64(binary.BigEndian.Uint16(b[:]))
		case 127:
			var b [8]byte
			if _, err := io.ReadFull(w.br, b[:]); err != nil {
				return nil, err
			}
			n = binary.BigEndian.Uint64(b[:])
		}
		if n > 16<<20 {
			return nil, errors.New("ws: сообщение больше 16 МБ")
		}
		var mask []byte
		if hdr[1]&0x80 != 0 {
			mask = make([]byte, 4)
			if _, err := io.ReadFull(w.br, mask); err != nil {
				return nil, err
			}
		}
		p := make([]byte, n)
		if _, err := io.ReadFull(w.br, p); err != nil {
			return nil, err
		}
		if mask != nil {
			for i := range p {
				p[i] ^= mask[i&3]
			}
		}
		switch op {
		case 0x8:
			_ = w.frame(0x8, nil)
			return nil, io.EOF
		case 0x9:
			_ = w.frame(0xA, p)
			continue
		case 0xA:
			continue
		}
		msg = append(msg, p...)
		if fin {
			return msg, nil
		}
	}
}

// ---------------------------------------------------------------- проверка: req_pq_multi -> resPQ

func reqPQBody() []byte {
	b := make([]byte, 40)
	binary.LittleEndian.PutUint64(b[8:], uint64(time.Now().Unix())<<32|4)
	binary.LittleEndian.PutUint32(b[16:], 20)
	binary.LittleEndian.PutUint32(b[20:], 0xbe7e8ef1) // req_pq_multi
	_, _ = rand.Read(b[24:40])
	return b
}

func checkResPQ(p []byte) error {
	if len(p) >= 24 && binary.LittleEndian.Uint32(p[20:]) == 0x05162463 {
		return nil
	}
	if len(p) == 4 {
		return fmt.Errorf("ошибка транспорта %d", int32(binary.LittleEndian.Uint32(p)))
	}
	return fmt.Errorf("не resPQ (%d байт)", len(p))
}

// probeWS: заголовок obfuscated2 + req_pq_multi через WebSocket фронтенда
func probeWS(dc int, timeout time.Duration) error {
	ws, err := dialWS(dc, false, timeout)
	if err != nil {
		return err
	}
	defer ws.Close()
	_ = ws.c.SetDeadline(time.Now().Add(timeout))
	init, enc, dec := relayInit(protoIntermediate, dc)
	if err := ws.Send(init); err != nil {
		return err
	}
	body := reqPQBody()
	pkt := binary.LittleEndian.AppendUint32(nil, uint32(len(body)))
	pkt = append(pkt, body...)
	enc.XORKeyStream(pkt, pkt)
	if err := ws.Send(pkt); err != nil {
		return err
	}
	m, err := ws.Recv()
	if err != nil {
		return fmt.Errorf("ответа нет: %w", err)
	}
	dec.XORKeyStream(m, m)
	if len(m) < 4 {
		return errors.New("короткий ответ")
	}
	return checkResPQ(m[4:])
}

// reqPQ: как приложение — obfuscated2 (abridged) по TCP к ДЦ; через REDIRECT модуля это и проверяет vttgws
func reqPQ(c net.Conn, timeout time.Duration) error {
	_ = c.SetDeadline(time.Now().Add(timeout))
	init, enc, dec := relayInit(protoAbridged, 0)
	body := reqPQBody()
	pkt := append([]byte{byte(len(body) / 4)}, body...)
	enc.XORKeyStream(pkt, pkt)
	if _, err := c.Write(append(init, pkt...)); err != nil {
		return err
	}
	hdr := make([]byte, 1)
	if _, err := io.ReadFull(c, hdr); err != nil {
		return fmt.Errorf("ответа нет: %w", err)
	}
	dec.XORKeyStream(hdr, hdr)
	n := int(hdr[0]&0x7f) * 4
	if hdr[0]&0x7f == 0x7f {
		l := make([]byte, 3)
		if _, err := io.ReadFull(c, l); err != nil {
			return err
		}
		dec.XORKeyStream(l, l)
		n = (int(l[0]) | int(l[1])<<8 | int(l[2])<<16) * 4
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(c, p); err != nil {
		return err
	}
	dec.XORKeyStream(p, p)
	return checkResPQ(p)
}
