package main

// Профили Xray (так отдают подписки Happ, v2rayNG, v2RayTun): в одном профиле — несколько серверов, правила и балансировщики.
// Берём то, куда уходит весь обычный трафик: группу (ядро выбирает самый быстрый) и запасные на случай, если она молчит.
// Остальные правила профиля (реклама, сайты напрямую) не переносим: у модуля свои настройки.

import (
	"fmt"
	"net/url"
	"strings"
)

func str(o obj, k string) string { s, _ := o[k].(string); return s }
func sub(o obj, k string) obj    { x, _ := o[k].(obj); return x }

func objs(v any) []obj {
	var r []obj
	l, _ := v.([]any)
	for _, e := range l {
		if o, ok := e.(obj); ok {
			r = append(r, o)
		}
	}
	return r
}

// строка или список строк
func strs(v any) []string {
	if s, ok := v.(string); ok {
		return []string{s}
	}
	var r []string
	l, _ := v.([]any)
	for _, e := range l {
		if s, ok := e.(string); ok {
			r = append(r, s)
		}
	}
	return r
}

func num(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case string:
		n := 0
		fmt.Sscan(x, &n)
		return n
	}
	return 0
}

func isXray(o obj) bool {
	for _, e := range objs(o["outbounds"]) {
		if str(e, "protocol") != "" {
			return true
		}
	}
	return false
}

var xrayProxy = map[string]bool{"vless": true, "vmess": true, "trojan": true, "shadowsocks": true, "socks": true, "http": true, "hysteria": true, "wireguard": true}

// xrayOut — один сервер; Err — почему его не взять
func xrayOut(x obj, all map[string]obj) Server {
	proto, set := str(x, "protocol"), sub(x, "settings")
	s := Server{Name: str(x, "tag")}
	at := set // новый вид: адрес и ключ прямо в settings
	for _, k := range []string{"vnext", "servers"} {
		if l := objs(set[k]); len(l) > 0 {
			at = l[0]
		}
	}
	user := at
	if l := objs(at["users"]); len(l) > 0 {
		user = l[0]
	}
	host, port := str(at, "address"), num(at["port"])
	if host == "" || port <= 0 || port > 65535 {
		s.Err = "В профиле нет адреса сервера"
		return s
	}
	o := obj{"server": host, "server_port": port}
	s.Out = o
	st := sub(x, "streamSettings")
	q := url.Values{}
	q.Set("type", str(st, "network"))
	if q.Get("type") == "" {
		q.Set("type", str(st, "method"))
	}
	q.Set("security", str(st, "security"))
	for _, k := range []string{"tlsSettings", "realitySettings"} {
		t := sub(st, k)
		if t == nil || !strings.HasPrefix(k, str(st, "security")) {
			continue
		}
		q.Set("sni", str(t, "serverName"))
		q.Set("fp", str(t, "fingerprint"))
		q.Set("alpn", strings.Join(strs(t["alpn"]), ","))
		if b, _ := t["allowInsecure"].(bool); b {
			q.Set("allowInsecure", "1")
		}
		if q.Set("pbk", str(t, "publicKey")); q.Get("pbk") == "" {
			q.Set("pbk", str(t, "password")) // новое имя того же поля
		}
		q.Set("sid", str(t, "shortId"))
	}
	for _, k := range []string{"rawSettings", "tcpSettings", "wsSettings", "grpcSettings", "httpupgradeSettings", "httpSettings"} {
		t := sub(st, k)
		if t == nil {
			continue
		}
		q.Set("path", str(t, "path"))
		q.Set("host", strings.Join(strs(t["host"]), ","))
		if h := sub(t, "headers"); q.Get("host") == "" && h != nil {
			q.Set("host", strings.Join(strs(h["Host"]), ","))
		}
		q.Set("serviceName", str(t, "serviceName"))
		q.Set("headerType", str(sub(t, "header"), "type"))
	}
	switch proto {
	case "vless":
		o["type"], o["uuid"], o["packet_encoding"] = "vless", str(user, "id"), "xudp"
		if f := str(user, "flow"); strings.HasPrefix(f, "xtls-rprx-vision") {
			o["flow"] = "xtls-rprx-vision"
		} else if f != "" && f != "none" {
			o["flow"] = f
		}
		if e := str(user, "encryption"); e != "" && e != "none" {
			s.Err = "Шифрование VLESS (encryption) ядро sing-box не поддерживает"
		}
	case "vmess":
		sec := str(user, "security")
		if sec == "" {
			sec = "auto"
		}
		o["type"], o["uuid"], o["security"], o["alter_id"] = "vmess", str(user, "id"), sec, num(user["alterId"])
	case "trojan":
		o["type"], o["password"] = "trojan", str(at, "password")
	case "shadowsocks":
		o["type"], o["method"], o["password"] = "shadowsocks", strings.ToLower(str(at, "method")), str(at, "password")
	case "socks", "http":
		o["type"] = proto
		if u := str(user, "user"); u != "" {
			o["username"], o["password"] = u, str(user, "pass")
		}
	default:
		s.Err = "Протокол " + proto + " из профиля Xray не поддерживается"
		return s
	}
	if id, need := o["uuid"]; need && id == "" {
		s.Err = "В профиле нет UUID"
		return s
	}
	tlsFrom(o, q, host, false)
	if proto == "vless" || proto == "vmess" || proto == "trojan" {
		transportFrom(&s, o, q)
	}
	// через другой сервер; «freedom» — это дробление, оно у модуля своё
	if d := str(sub(st, "sockopt"), "dialerProxy"); d != "" && xrayProxy[str(all[d], "protocol")] {
		s.Err = "Цепочки серверов из профиля Xray не поддерживаются"
	}
	return s
}

type xrayProfile struct {
	all       map[string]obj
	order     []obj
	rules     []obj
	balancers map[string]obj
	loop      map[string]bool // входы loopback: правила для них — не для обычного трафика
}

func (p *xrayProfile) target(r obj) bool {
	return str(r, "outboundTag") != "" || str(r, "balancerTag") != ""
}

// всё ли подряд попадает под правило: есть только сеть и вход
func catchAll(r obj) bool {
	for k := range r {
		switch k {
		case "type", "network", "inboundTag", "outboundTag", "balancerTag", "ruleTag", "domainMatcher":
		default:
			return false
		}
	}
	n := strings.Join(strs(r["network"]), ",")
	return n == "" || strings.Contains(n, "tcp")
}

// follow — куда ведёт правило: основные серверы и запасные
func (p *xrayProfile) follow(r obj, depth int) (main, spare []obj) {
	if depth > 4 {
		return
	}
	if t := str(r, "balancerTag"); t != "" {
		b := p.balancers[t]
		for _, o := range p.order {
			for _, sel := range strs(b["selector"]) {
				if strings.HasPrefix(str(o, "tag"), sel) && xrayProxy[str(o, "protocol")] {
					main = append(main, o)
					break
				}
			}
		}
		if f := str(b, "fallbackTag"); f != "" {
			m, s := p.follow(obj{"outboundTag": f}, depth+1)
			spare = append(m, s...)
		}
		return
	}
	o := p.all[str(r, "outboundTag")]
	if xrayProxy[str(o, "protocol")] {
		return []obj{o}, nil
	}
	if str(o, "protocol") == "loopback" {
		in := str(sub(o, "settings"), "inboundTag")
		for _, x := range p.rules {
			for _, t := range strs(x["inboundTag"]) {
				if t == in && p.target(x) {
					return p.follow(x, depth+1)
				}
			}
		}
	}
	return
}

func parseXray(p *Parsed, c obj) {
	x := xrayProfile{all: map[string]obj{}, balancers: map[string]obj{}, loop: map[string]bool{}, order: objs(c["outbounds"])}
	var proxies []obj
	for _, o := range x.order {
		x.all[str(o, "tag")] = o
		if xrayProxy[str(o, "protocol")] {
			proxies = append(proxies, o)
		}
		if str(o, "protocol") == "loopback" {
			x.loop[str(sub(o, "settings"), "inboundTag")] = true
		}
	}
	r := sub(c, "routing")
	x.rules = objs(r["rules"])
	for _, b := range objs(r["balancers"]) {
		x.balancers[str(b, "tag")] = b
	}
	name := str(c, "remarks")
	if name == "" && len(x.rules) == 0 { // просто список серверов
		for _, o := range proxies {
			p.Servers = append(p.Servers, finish(xrayOut(o, x.all)))
		}
		if len(proxies) == 0 {
			p.Bad = append(p.Bad, "JSON Xray без серверов")
		}
		return
	}
	var main, spare []obj
	found := false
	for _, q := range x.rules {
		in := strs(q["inboundTag"])
		if !x.target(q) || !catchAll(q) || len(in) > 0 && x.loop[in[0]] {
			continue
		}
		main, spare = x.follow(q, 0)
		found = true
		break
	}
	if !found && len(x.order) > 0 { // без правил всё идёт в первый outbound
		main, spare = x.follow(obj{"outboundTag": str(x.order[0], "tag")}, 0)
	}
	if len(main)+len(spare) == 0 {
		main = proxies
	}
	if len(main)+len(spare) == 0 {
		p.Bad = append(p.Bad, "профиль «"+cut(name, 24)+"» без серверов")
		return
	}
	seen := map[string]bool{}
	var failed *Server
	pick := func(l []obj) (r []obj) {
		for _, o := range l {
			if t := str(o, "tag"); seen[t] {
				continue
			} else {
				seen[t] = true
			}
			s := xrayOut(o, x.all)
			if s.Err != "" {
				if failed == nil {
					failed = &s
				}
				continue
			}
			r = append(r, s.Out)
		}
		return
	}
	a, b := pick(main), pick(spare)
	if len(a) == 0 {
		a, b = b, nil
	}
	if len(a) == 0 { // ни одного подходящего: показываем в списке с причиной
		if failed.Name = name; name == "" {
			failed.Name = str(main[0], "tag")
		}
		p.Servers = append(p.Servers, finish(*failed))
		return
	}
	s := Server{Name: name, Out: a[0], Group: a[1:], Spare: b}
	p.Servers = append(p.Servers, finish(s))
}

// spareOf — запасные серверы профиля как отдельный сервер с тем же именем и ID
func spareOf(s Server) (Server, bool) {
	if len(s.Spare) == 0 {
		return s, false
	}
	s.Out, s.Group, s.Spare, s.Extra, s.Link = s.Spare[0], s.Spare[1:], nil, nil, ""
	return s, true
}
