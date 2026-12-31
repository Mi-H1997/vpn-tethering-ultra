package main

// cap — захват пакетов для «Отправить логи» (tcpdump на телефоне нет): сводка по соединениям и место, где каждое встало.
// Слушаем сразу несколько устройств (раздача, туннель, мобильная сеть) сокетами AF_PACKET. Соединение на разных
// устройствах сводим вместе по серверу и порту клиента: MASQUERADE порт обычно сохраняет, номера TCP не меняет никто —
// поэтому видно, на каком переходе внутри телефона пропали байты. Содержимое не пишем: только заголовки и имя из ClientHello.

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	capGroups = 3000 // соединений в памяти
	capEvHead = 24   // пакетов в распечатке одного соединения: первые и последние
	capEvTail = 16
)

type capSide struct { // одно направление одного соединения на одном устройстве
	pkts, bytes, retr int
	ttl               byte
	mss               int
	seen, ackSeen     bool
	max, ack          uint32 // конец отправленных данных; последнее подтверждение встречных
	syn, fin, rst     bool
	lastData          time.Duration
}

type capDev struct {
	name string
	d    [2]capSide // 0 — клиент → сервер, 1 — обратно
}

type capGroup struct {
	proto        byte
	client, serv netip.AddrPort // адрес клиента — как на первом устройстве, где увидели
	devs         []*capDev
	first, last  time.Duration
	hello        []byte
	helloDone    bool
	sni          string
	head, tail   []string
	n            int
	verdict      string
	weight       int
}

type capturer struct {
	sync.Mutex
	t0     time.Time
	order  map[string]int
	groups map[string]*capGroup
	total  map[string]int
	lost   int
	cl     map[string]bool // устройства клиентов раздачи: потерю внутри телефона судим только от них
}

var ownHop, ownHop6 = netip.MustParsePrefix("172.31.77.0/30"), netip.MustParsePrefix("fdfe:77:77::/64")

func seqAfter(a, b uint32) bool { return int32(a-b) > 0 }

func capRun(devs, clients string, sec int) {
	c := &capturer{t0: time.Now(), order: map[string]int{}, groups: map[string]*capGroup{}, total: map[string]int{}, cl: map[string]bool{}}
	for _, d := range strings.Split(clients, ",") {
		c.cl[strings.TrimSpace(d)] = true
	}
	end := c.t0.Add(time.Duration(sec) * time.Second)
	var wg sync.WaitGroup
	n := 0
	for _, dev := range strings.Split(devs, ",") {
		if dev = strings.TrimSpace(dev); dev == "" {
			continue
		}
		if _, dup := c.order[dev]; dup {
			continue
		}
		fd, err := capOpen(dev)
		if err != nil {
			fmt.Printf("%s: не слушаю (%v)\n", dev, err)
			continue
		}
		c.order[dev] = n
		n++
		wg.Add(1)
		go func() { defer wg.Done(); c.read(fd, dev, end) }()
	}
	wg.Wait()
	c.report(sec)
}

func htons(v uint16) uint16 { return v<<8 | v>>8 }

func capOpen(dev string) (int, error) {
	raw, err := os.ReadFile("/sys/class/net/" + dev + "/ifindex")
	if err != nil {
		return -1, err
	}
	idx, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	fd, err := syscall.Socket(syscall.AF_PACKET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, 0) // протокол — при Bind: иначе до него ловит все устройства
	if err != nil {
		return -1, err
	}
	_ = syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, 33, 4<<20) // SO_RCVBUFFORCE
	tv := syscall.NsecToTimeval(int64(300 * time.Millisecond))
	_ = syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv)
	if err = syscall.Bind(fd, &syscall.SockaddrLinklayer{Protocol: htons(syscall.ETH_P_ALL), Ifindex: idx}); err != nil {
		syscall.Close(fd)
		return -1, err
	}
	return fd, nil
}

func (c *capturer) read(fd int, dev string, end time.Time) {
	defer syscall.Close(fd)
	buf := make([]byte, 65536)
	for time.Now().Before(end) {
		n, _, err := syscall.Recvfrom(fd, buf, 0)
		if err != nil {
			if err == syscall.EAGAIN || err == syscall.EINTR {
				continue
			}
			c.Lock()
			fmt.Printf("%s: захват прерван (%v)\n", dev, err)
			c.Unlock()
			return
		}
		c.packet(dev, buf[:n])
	}
}

func (c *capturer) packet(dev string, b []byte) {
	if len(b) < 20 {
		return
	}
	var src, dst netip.Addr
	var proto, ttl byte
	var l4 []byte
	size := len(b) // длина по заголовку IP
	switch b[0] >> 4 {
	case 4:
		h := int(b[0]&15) * 4
		if h < 20 || len(b) < h || binary.BigEndian.Uint16(b[6:])&0x1fff != 0 {
			return
		}
		if t := int(binary.BigEndian.Uint16(b[2:])); t >= h && t <= len(b) {
			size = t
		}
		src, _ = netip.AddrFromSlice(b[12:16])
		dst, _ = netip.AddrFromSlice(b[16:20])
		proto, ttl, l4 = b[9], b[8], b[h:size]
	case 6:
		if len(b) < 40 {
			return
		}
		src, _ = netip.AddrFromSlice(b[8:24])
		dst, _ = netip.AddrFromSlice(b[24:40])
		proto, ttl, l4 = b[6], b[7], b[40:]
	default:
		return
	}
	if src.IsMulticast() || dst.IsMulticast() || dst == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return
	}
	if ownHop.Contains(src) && ownHop.Contains(dst) || ownHop6.Contains(src) && ownHop6.Contains(dst) {
		return // свой VPN: внутренний круг стека sing-box через тот же tun77
	}
	at := time.Since(c.t0)
	c.Lock()
	defer c.Unlock()
	c.total[dev]++
	if (proto != 6 || len(l4) < 20) && (proto != 17 || len(l4) < 8) {
		return
	}
	s := netip.AddrPortFrom(src, binary.BigEndian.Uint16(l4))
	d := netip.AddrPortFrom(dst, binary.BigEndian.Uint16(l4[2:]))
	var flags byte
	if proto == 6 {
		flags = l4[13]
	}
	g, dir := c.find(proto, s, d, flags, at)
	if g == nil {
		return
	}
	var cd *capDev
	for _, x := range g.devs {
		if x.name == dev {
			cd = x
		}
	}
	if cd == nil {
		nearest := true // адрес клиента — с ближайшего к нему устройства, до MASQUERADE
		for _, x := range g.devs {
			nearest = nearest && c.order[dev] < c.order[x.name]
		}
		if nearest && dir == 0 {
			g.client = s
		} else if nearest {
			g.client = d
		}
		cd = &capDev{name: dev}
		g.devs = append(g.devs, cd)
	}
	me := &cd.d[dir]
	me.pkts++
	me.ttl = ttl
	g.last = at
	arrow := ">"
	if dir == 1 {
		arrow = "<"
	}
	if proto == 17 {
		me.bytes += len(l4) - 8
		me.lastData = at
		return
	}
	off := int(l4[12]>>4) * 4
	if off < 20 || off > len(l4) {
		return
	}
	data := l4[off:]
	seq, ack := binary.BigEndian.Uint32(l4[4:]), binary.BigEndian.Uint32(l4[8:])
	e := seq + uint32(len(data))
	if flags&2 != 0 {
		me.syn = true
		me.mss = tcpMSS(l4[20:off])
		e++
	}
	if flags&1 != 0 {
		me.fin = true
		e++
	}
	if flags&4 != 0 {
		me.rst = true
	}
	mark := ""
	if len(data) > 0 {
		if me.seen && !seqAfter(e, me.max) {
			me.retr++
			mark = " повтор"
		} else {
			me.bytes += len(data)
		}
		me.lastData = at
	}
	if flags&4 == 0 && (!me.seen || seqAfter(e, me.max)) {
		me.max, me.seen = e, true
	}
	if flags&16 != 0 && flags&4 == 0 && (!me.ackSeen || seqAfter(ack, me.ack)) {
		me.ack, me.ackSeen = ack, true
	}
	if dir == 0 && len(data) > 0 && !g.helloDone && mark == "" && (len(g.devs) == 1 || g.devs[0] == cd) {
		g.hello = append(g.hello, data...)
		var done bool
		g.sni, done = helloSNI(g.hello)
		if g.helloDone = done || len(g.hello) > 16384; g.helloDone {
			g.hello = nil
		}
	}
	ev := fmt.Sprintf("%8.3f %-12s %s %-4s seq=%d len=%d ack=%d win=%d ttl=%d%s", at.Seconds(), dev, arrow, tcpFlags(flags),
		seq, len(data), ack, binary.BigEndian.Uint16(l4[14:]), ttl, mark)
	g.n++
	if len(g.head) < capEvHead {
		g.head = append(g.head, ev)
	} else {
		if len(g.tail) == capEvTail {
			g.tail = append(g.tail[:0], g.tail[1:]...)
		}
		g.tail = append(g.tail, ev)
	}
}

// find — соединение пакета и направление (0 — от клиента)
func (c *capturer) find(proto byte, s, d netip.AddrPort, flags byte, at time.Duration) (*capGroup, int) {
	key := func(srv netip.AddrPort, port uint16) string { return fmt.Sprintf("%d|%s|%d", proto, srv, port) }
	if g := c.groups[key(d, s.Port())]; g != nil {
		return g, 0
	}
	if g := c.groups[key(s, d.Port())]; g != nil {
		return g, 1
	}
	fromClient := s.Port() > d.Port() // соединение началось до захвата: сервер — у кого порт меньше
	// SYN — только когда порты не говорят сами: стратегии zapret шлют от клиента и поддельный SYN-ACK, раньше настоящего SYN
	if proto == 6 && flags&2 != 0 && (s.Port() < 1024) == (d.Port() < 1024) {
		fromClient = flags&16 == 0
	}
	if len(c.groups) >= capGroups {
		c.lost++
		return nil, 0
	}
	g := &capGroup{proto: proto, client: s, serv: d, first: at, last: at}
	dir := 0
	if !fromClient {
		g.client, g.serv, dir = d, s, 1
	}
	c.groups[key(g.serv, g.client.Port())] = g
	return g, dir
}

func tcpFlags(f byte) string {
	r := ""
	for i, n := range []string{"F", "S", "R", "P", "A"} {
		if f&(1<<i) != 0 {
			r += n
		}
	}
	return r
}

func tcpMSS(o []byte) int {
	for i := 0; i < len(o); {
		switch {
		case o[i] == 0:
			return 0
		case o[i] == 1:
			i++
		case i+1 >= len(o) || o[i+1] < 2 || i+int(o[i+1]) > len(o):
			return 0
		case o[i] == 2 && o[i+1] == 4:
			return int(binary.BigEndian.Uint16(o[i+2:]))
		default:
			i += int(o[i+1])
		}
	}
	return 0
}

// helloSNI — имя сайта из ClientHello; false — пришёл ещё не весь
func helloSNI(b []byte) (string, bool) {
	if len(b) < 5 {
		return "", false
	}
	if b[0] != 22 {
		return "", true
	}
	n := 5 + int(binary.BigEndian.Uint16(b[3:]))
	if len(b) < n {
		return "", false
	}
	p := b[5:n]
	skip := func(k int) bool {
		if k > len(p) {
			return false
		}
		p = p[k:]
		return true
	}
	if len(p) < 39 || p[0] != 1 || !skip(38) || !skip(1+int(p[0])) || len(p) < 2 || !skip(2+int(binary.BigEndian.Uint16(p))) ||
		len(p) < 1 || !skip(1+int(p[0])) || !skip(2) {
		return "", true
	}
	for len(p) >= 4 {
		t, l := binary.BigEndian.Uint16(p), int(binary.BigEndian.Uint16(p[2:]))
		if !skip(4) || l > len(p) {
			return "", true
		}
		if t == 0 && l > 5 {
			if k := int(binary.BigEndian.Uint16(p[3:])); 5+k <= l {
				return string(p[5 : 5+k]), true
			}
		}
		p = p[l:]
	}
	return "", true
}

// judge — где встало. Вес: чем больше, тем выше в отчёте; 0 — в порядке
func (c *capturer) judge(g *capGroup, end time.Duration) (string, int) {
	sort.Slice(g.devs, func(i, j int) bool { return c.order[g.devs[i].name] < c.order[g.devs[j].name] })
	if g.proto == 17 {
		up, dn := 0, 0
		for _, d := range g.devs {
			up, dn = max(up, d.d[0].pkts), max(dn, d.d[1].pkts)
		}
		if dn == 0 && up > 1 {
			return "UDP: ответов нет", 2
		}
		return "", 0
	}
	in := g.devs[0] // ближе к клиенту
	out := g.devs[len(g.devs)-1]
	cl, sv := &in.d[0], &in.d[1]
	if len(g.devs) > 1 && c.cl[in.name] {
		if o := &out.d[0]; cl.seen && (!o.seen || seqAfter(cl.max, o.max)) && !cl.rst {
			return fmt.Sprintf("ПОТЕРЯ В ТЕЛЕФОНЕ: данные клиента вошли в %s, но не вышли в %s", in.name, out.name), 9
		}
		if o := &out.d[1]; o.seen && (!sv.seen || seqAfter(o.max, sv.max)) && !cl.rst {
			return fmt.Sprintf("ПОТЕРЯ В ТЕЛЕФОНЕ: ответ пришёл в %s, но не вышел в %s", out.name, in.name), 9
		}
	}
	quiet := end - g.last
	switch {
	case cl.syn && sv.pkts == 0:
		return fmt.Sprintf("на SYN нет ответа (SYN: %d, последнее устройство %s)", cl.pkts, out.name), 7
	case sv.rst && !cl.fin && !cl.rst:
		return fmt.Sprintf("сервер (или VPN-клиент) сбросил: RST после %d Б ответа", sv.bytes), 6
	case cl.seen && sv.ackSeen && seqAfter(cl.max, sv.ack) && (cl.retr > 0 || end-cl.lastData > 2*time.Second):
		return fmt.Sprintf("та сторона не подтвердила %d Б клиента (повторов %d)", cl.max-sv.ack, cl.retr), 8
	case sv.seen && cl.ackSeen && !cl.fin && !cl.rst && seqAfter(sv.max, cl.ack) && (sv.retr > 0 || end-sv.lastData > 2*time.Second):
		return fmt.Sprintf("клиент не подтвердил %d Б ответа (повторов %d)", sv.max-cl.ack, sv.retr), 8
	case cl.bytes > 0 && cl.lastData > sv.lastData && end-cl.lastData > 2*time.Second && !sv.fin:
		if sv.bytes > 16<<10 { // служебный кадр HTTP/2 после загрузки — тоже «последним писал клиент»
			return fmt.Sprintf("последним писал клиент, тишина %.1f с (пришло %d Б) — простой или ответ встал", (end - cl.lastData).Seconds(), sv.bytes), 4
		}
		return fmt.Sprintf("запрос принят и подтверждён, ответа нет %.1f с (до этого пришло %d Б) — ждём то, что за %s", (end - cl.lastData).Seconds(), sv.bytes, out.name), 8
	case cl.fin && sv.bytes == 0 && cl.bytes > 0:
		return "клиент закрыл, не дождавшись ответа", 5
	case cl.rst && !sv.fin && quiet > 0 && sv.bytes == 0:
		return "клиент сбросил, данных не было", 3
	}
	return "", 0
}

func (c *capturer) report(sec int) {
	c.Lock()
	defer c.Unlock()
	end := time.Since(c.t0)
	names := make([]string, 0, len(c.order))
	for d := range c.order {
		names = append(names, d)
	}
	sort.Slice(names, func(i, j int) bool { return c.order[names[i]] < c.order[names[j]] })
	list := make([]*capGroup, 0, len(c.groups))
	bad := 0
	for _, g := range c.groups {
		if g.verdict, g.weight = c.judge(g, end); g.weight > 0 {
			bad++
		}
		list = append(list, g)
	}
	fmt.Printf("захват %d с; пакетов:", sec)
	for _, d := range names {
		fmt.Printf(" %s %d", d, c.total[d])
	}
	fmt.Printf("; соединений %d, с проблемой %d", len(list), bad)
	if c.lost > 0 {
		fmt.Printf(" (не поместилось пакетов: %d)", c.lost)
	}
	fmt.Println()
	fmt.Println("строка устройства: > от клиента, < к нему: пакетов/байт данных, повторы, TTL, MSS из SYN")
	client := func(g *capGroup) bool { return c.cl[g.devs[0].name] }
	sort.Slice(list, func(i, j int) bool {
		if a, b := client(list[i]), client(list[j]); a != b {
			return a // сначала раздача, потом сам телефон
		}
		if list[i].weight != list[j].weight {
			return list[i].weight > list[j].weight
		}
		return list[i].first < list[j].first
	})
	for i, g := range list {
		if i == 150 {
			fmt.Printf("… ещё %d соединений\n", len(list)-i)
			break
		}
		p := "TCP"
		if g.proto == 17 {
			p = "UDP"
		}
		v := g.verdict
		if v == "" {
			v = "в порядке"
		}
		fmt.Printf("#%d %s %s -> %s %s | %s\n", i+1, p, g.client, g.serv, g.sni, v)
		for _, d := range g.devs {
			fmt.Printf("     %-12s", d.name)
			for k, a := range []string{">", "<"} {
				s := d.d[k]
				fmt.Printf("  %s %d/%d", a, s.pkts, s.bytes)
				if s.retr > 0 {
					fmt.Printf(" повт=%d", s.retr)
				}
				if s.pkts > 0 {
					fmt.Printf(" ttl=%d", s.ttl)
				}
				if s.mss > 0 {
					fmt.Printf(" mss=%d", s.mss)
				}
				if s.fin {
					fmt.Print(" FIN")
				}
				if s.rst {
					fmt.Print(" RST")
				}
			}
			fmt.Println()
		}
	}
	shown := 0
	for i, g := range list {
		if shown == 12 {
			break
		}
		if g.weight < 5 || g.proto != 6 {
			continue
		}
		shown++
		fmt.Printf("\nпакеты #%d %s %s (%s)\n", i+1, g.serv, g.sni, g.verdict)
		for _, e := range g.head {
			fmt.Println(e)
		}
		if k := g.n - len(g.head) - len(g.tail); k > 0 {
			fmt.Printf("     … пропущено %d\n", k)
		}
		for _, e := range g.tail {
			fmt.Println(e)
		}
	}
}
