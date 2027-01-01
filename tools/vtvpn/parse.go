package main

// Разбор того, что вставляет пользователь: ссылки серверов, base64-подписки, JSON sing-box, ссылки «добавить в приложение».
// Итог — готовый outbound sing-box. Чего sing-box не умеет (XHTTP, mKCP), остаётся в списке с пояснением, а не пропадает.

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type obj = map[string]any

type Server struct {
	ID       string `json:"id"`
	Sub      string `json:"sub,omitempty"` // подписка; пусто — добавлен отдельно
	Name     string `json:"name"`
	Link     string `json:"link,omitempty"` // исходная ссылка; у добавленных из JSON её нет
	Out      obj    `json:"out,omitempty"`
	Extra    []obj  `json:"extra,omitempty"` // outbound, на которые ссылается detour (ShadowTLS)
	Group    []obj  `json:"group,omitempty"` // профиль из нескольких серверов: остальные основные, работает самый быстрый
	Spare    []obj  `json:"spare,omitempty"` // его запасные: когда не отвечает ни один основной
	Err      string `json:"err,omitempty"`   // почему подключиться нельзя
	Ping     int    `json:"ping,omitempty"`  // мс; -1 — не ответил; 0 — не проверяли
	Insecure bool   `json:"insecure,omitempty"`
}

// типы outbound, которые можно взять из чужого JSON: остальные (ssh с ключами из файлов, direct, группы) — нет
var jsonTypes = map[string]bool{"vless": true, "vmess": true, "trojan": true, "shadowsocks": true, "hysteria": true, "hysteria2": true,
	"tuic": true, "anytls": true, "socks": true, "http": true, "shadowtls": true}

func b64(s string) (string, bool) {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '\r', '\n', ' ', '\t':
			return -1
		case '-':
			return '+'
		case '_':
			return '/'
		}
		return r
	}, s)
	s = strings.TrimRight(s, "=")
	b, err := base64.RawStdEncoding.DecodeString(s)
	if err != nil || len(b) == 0 {
		return "", false
	}
	for _, c := range b {
		if c < 9 {
			return "", false
		}
	}
	return string(b), true
}

var linkRe = regexp.MustCompile(`(?i)^(vless|vmess|trojan|ss|hysteria2|hy2|tuic|anytls|socks|socks4|socks5|http|https)://`)

// Parsed — итог разбора: серверы и адреса подписок.
type Parsed struct {
	Servers []Server
	Subs    []SubRef
	Bad     []string // строки, которые не поняли (первые символы, без секретов)
}
type SubRef struct{ URL, Name string }

func parseText(text string) Parsed {
	var p Parsed
	parseInto(&p, strings.TrimPrefix(strings.TrimSpace(text), "\ufeff"), 0)
	return p
}

func parseInto(p *Parsed, text string, depth int) {
	text = strings.TrimSpace(text)
	if text == "" || depth > 3 {
		return
	}
	if text[0] == '{' || text[0] == '[' {
		var v any
		if err := json.Unmarshal([]byte(stripJSONComments(text)), &v); err == nil {
			parseJSON(p, v)
			return
		}
	}
	// вся вставка — один base64 (так отдают подписки)
	if !strings.Contains(text, "://") {
		if d, ok := b64(text); ok && (strings.Contains(d, "://") || strings.HasPrefix(strings.TrimSpace(d), "{")) {
			parseInto(p, d, depth+1)
			return
		}
		if strings.Contains(text, "proxies:") {
			p.Bad = append(p.Bad, "Clash YAML")
			return
		}
	}
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		if !linkRe.MatchString(line) {
			if u, name, ok := unwrap(line); ok {
				if linkRe.MatchString(u) || !strings.Contains(u, "\n") {
					before := len(p.Servers) + len(p.Subs)
					parseLine(p, u, name)
					if len(p.Servers)+len(p.Subs) > before {
						continue
					}
				}
			}
			if d, ok := b64(line); ok && strings.Contains(d, "://") {
				parseInto(p, d, depth+1)
				continue
			}
			p.Bad = append(p.Bad, cut(line, 24))
			continue
		}
		// несколько ссылок в одной строке через пробел
		if f := strings.Fields(line); len(f) > 1 && allLinks(f) {
			for _, x := range f {
				parseLine(p, x, "")
			}
			continue
		}
		parseLine(p, line, "")
	}
}

func allLinks(f []string) bool {
	for _, x := range f {
		if !linkRe.MatchString(x) {
			return false
		}
	}
	return true
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// Ссылки «добавить в приложение»: внутри — адрес подписки или ссылка сервера, как есть, в %-кодировке или в base64.
func unwrap(s string) (string, string, bool) {
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" {
		return "", "", false
	}
	name := u.Fragment
	if n := u.Query().Get("name"); n != "" {
		name = n
	}
	for _, k := range []string{"url", "link", "config"} {
		if v := u.Query().Get(k); linkRe.MatchString(v) {
			return v, name, true
		}
	}
	rest := s[strings.Index(s, "://")+3:]
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		tail := rest[i+1:]
		for _, t := range []string{tail, strings.TrimPrefix(tail, "import/"), strings.TrimPrefix(tail, "url=")} {
			if linkRe.MatchString(t) {
				return t, name, true
			}
			if d, err := url.PathUnescape(t); err == nil && linkRe.MatchString(d) {
				return d, name, true
			}
			if d, ok := b64(strings.SplitN(t, "#", 2)[0]); ok && linkRe.MatchString(d) {
				return strings.TrimSpace(d), name, true
			}
		}
	}
	return "", "", false
}

func parseLine(p *Parsed, line, name string) {
	low := strings.ToLower(line)
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
		u, err := url.Parse(line)
		if err != nil || u.Host == "" {
			p.Bad = append(p.Bad, cut(line, 24))
			return
		}
		// прокси — только с логином и без пути; всё остальное с http(s) — подписка
		if u.User == nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
			if name == "" {
				name = u.Fragment
			}
			u.Fragment = ""
			p.Subs = append(p.Subs, SubRef{u.String(), name})
			return
		}
	}
	s, err := parseLink(line)
	if err != nil {
		p.Bad = append(p.Bad, cut(line, 24)+": "+err.Error())
		return
	}
	if name != "" && s.Name == "" {
		s.Name = name
	}
	p.Servers = append(p.Servers, finish(s))
}

func finish(s Server) Server {
	if s.Name = strings.TrimSpace(s.Name); s.Name == "" {
		h, _ := s.Out["server"].(string)
		s.Name = h
	}
	s.Name = cut(strings.Join(strings.Fields(s.Name), " "), 80)
	for _, o := range append(append([]obj{s.Out}, s.Group...), s.Spare...) {
		if t, ok := o["tls"].(obj); ok {
			if b, _ := t["insecure"].(bool); b {
				s.Insecure = true
			}
		}
	}
	s.ID = serverID(s)
	return s
}

// ID — от самого подключения и подписки, не от имени: переименование и обновление подписки его не меняют
func serverID(s Server) string {
	c := obj{}
	for k, v := range s.Out {
		if k != "tag" {
			c[k] = v
		}
	}
	b, _ := json.Marshal(c)
	// Имена detour нормализованы в hop1, hop2… Адреса и настройки звеньев живут в Extra.
	if len(s.Extra) != 0 {
		b, _ = json.Marshal([]any{c, s.Extra})
	}
	if len(s.Group)+len(s.Spare) != 0 {
		b, _ = json.Marshal([]any{c, s.Group, s.Spare})
	}
	h := sha256.Sum256(append(b, []byte("|"+s.Sub+"|"+s.Err)...))
	if s.Out == nil {
		h = sha256.Sum256([]byte(s.Link + "|" + s.Sub))
	}
	return hex.EncodeToString(h[:5])
}

func parseJSON(p *Parsed, v any) {
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			parseJSON(p, e)
		}
	case obj:
		outs, ok := x["outbounds"].([]any)
		if ok && isXray(x) {
			parseXray(p, x)
			return
		}
		if !ok {
			if _, has := x["type"]; has {
				addOutbound(p, x, nil)
			} else {
				p.Bad = append(p.Bad, "JSON без outbounds")
			}
			return
		}
		all := map[string]obj{}
		used := map[string]bool{}
		for _, e := range outs {
			if o, ok := e.(obj); ok {
				if t, _ := o["tag"].(string); t != "" {
					all[t] = o
				}
				if d, _ := o["detour"].(string); d != "" {
					used[d] = true
				}
			}
		}
		for _, e := range outs {
			if o, ok := e.(obj); ok {
				if t, _ := o["tag"].(string); used[t] {
					continue // звено цепочки, само по себе не сервер
				}
				addOutbound(p, o, all)
			}
		}
	}
}

func addOutbound(p *Parsed, o obj, all map[string]obj) {
	t, _ := o["type"].(string)
	if !jsonTypes[t] || t == "shadowtls" {
		return
	}
	name, _ := o["tag"].(string)
	s := Server{Name: name, Out: cleanOut(o)}
	// цепочка detour — копируем звенья под своими именами
	cur, seen := s.Out, 0
	for {
		d, _ := cur["detour"].(string)
		if d == "" {
			break
		}
		n, ok := all[d]
		nt, _ := n["type"].(string)
		if !ok || seen > 3 || !jsonTypes[nt] {
			delete(cur, "detour")
			break
		}
		seen++
		c := cleanOut(n)
		c["tag"] = fmt.Sprintf("hop%d", seen)
		cur["detour"] = c["tag"]
		s.Extra = append(s.Extra, c)
		cur = c
	}
	p.Servers = append(p.Servers, finish(s))
}

// Поля, которые в нашем конфиге либо чужие (метки, интерфейсы, резолвер), либо читают файлы телефона, — убираем
func cleanOut(o obj) obj {
	c := obj{}
	for k, v := range o {
		switch k {
		case "tag", "routing_mark", "bind_interface", "inet4_bind_address", "inet6_bind_address", "domain_resolver", "domain_strategy", "netns", "protect_path",
			"fallback_delay", "network_strategy", "network_type", "fallback_network_type":
			continue
		}
		c[k] = v
	}
	if t, ok := c["tls"].(obj); ok {
		n := obj{}
		for k, v := range t {
			if !strings.HasSuffix(k, "_path") {
				n[k] = v
			}
		}
		c["tls"] = n
	}
	return c
}

func stripJSONComments(s string) string {
	var b strings.Builder
	str, esc := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if str {
			b.WriteByte(c)
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				str = false
			}
			continue
		}
		if c == '"' {
			str = true
		} else if c == '/' && i+1 < len(s) && s[i+1] == '/' {
			for i < len(s) && s[i] != '\n' {
				i++
			}
			if i >= len(s) {
				break
			}
			c = '\n'
		} else if c == '/' && i+1 < len(s) && s[i+1] == '*' {
			j := strings.Index(s[i+2:], "*/")
			if j < 0 {
				break
			}
			i += j + 3
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func parseLink(link string) (Server, error) {
	s := Server{Link: link}
	scheme := strings.ToLower(link[:strings.Index(link, "://")])
	body := link[len(scheme)+3:]
	switch scheme {
	case "vmess":
		if d, ok := b64(strings.SplitN(body, "#", 2)[0]); ok && strings.HasPrefix(strings.TrimSpace(d), "{") {
			return parseVmessJSON(s, d)
		}
	case "ss":
		return parseSS(s, body)
	}
	u, err := url.Parse(fixPorts(link))
	if err != nil {
		return s, fmt.Errorf("не похоже на ссылку сервера")
	}
	host := u.Hostname()
	port, _ := strconv.Atoi(u.Port())
	if host == "" {
		return s, fmt.Errorf("нет адреса сервера")
	}
	if port == 0 {
		switch scheme {
		case "socks", "socks5", "socks4":
			port = 1080
		case "http":
			port = 80
		default:
			port = 443
		}
	}
	s.Name = u.Fragment
	q := u.Query()
	o := obj{"server": host, "server_port": port}
	user := u.User.Username()
	pass, hasPass := u.User.Password()
	s.Out = o
	switch scheme {
	case "vless":
		if user == "" {
			return s, fmt.Errorf("нет UUID")
		}
		o["type"], o["uuid"] = "vless", user
		if f := q.Get("flow"); f != "" && f != "none" {
			if strings.HasPrefix(f, "xtls-rprx-vision") {
				f = "xtls-rprx-vision"
			}
			o["flow"] = f
		}
		if e := q.Get("encryption"); e != "" && e != "none" {
			s.Err = "Шифрование VLESS (encryption) ядро sing-box не поддерживает"
		}
		pe := q.Get("packetEncoding")
		if pe == "" {
			pe = "xudp"
		}
		if pe != "none" {
			o["packet_encoding"] = pe
		}
		tlsFrom(o, q, host, false)
		transportFrom(&s, o, q)
	case "vmess":
		o["type"], o["uuid"], o["security"], o["alter_id"] = "vmess", user, "auto", 0
		if e := q.Get("encryption"); e != "" {
			o["security"] = e
		}
		tlsFrom(o, q, host, false)
		transportFrom(&s, o, q)
	case "trojan":
		if hasPass {
			user += ":" + pass
		}
		if user == "" {
			return s, fmt.Errorf("нет пароля")
		}
		o["type"], o["password"] = "trojan", user
		tlsFrom(o, q, host, true)
		transportFrom(&s, o, q)
	case "hysteria2", "hy2":
		if hasPass {
			user += ":" + pass
		}
		o["type"], o["password"] = "hysteria2", user
		if ps := portRange(link, q.Get("mport")); len(ps) > 0 {
			o["server_ports"] = ps
			delete(o, "server_port")
		}
		if ob := q.Get("obfs"); ob != "" && ob != "none" {
			o["obfs"] = obj{"type": ob, "password": q.Get("obfs-password")}
		}
		tlsFrom(o, q, host, true)
		t := o["tls"].(obj)
		delete(t, "utls") // QUIC отпечатка браузера не имеет
		if _, ok := t["alpn"]; !ok {
			t["alpn"] = []string{"h3"}
		}
	case "tuic":
		o["type"], o["uuid"], o["password"] = "tuic", user, pass
		if c := q.Get("congestion_control"); c != "" {
			o["congestion_control"] = c
		}
		if m := q.Get("udp_relay_mode"); m != "" {
			o["udp_relay_mode"] = m
		}
		tlsFrom(o, q, host, true)
		delete(o["tls"].(obj), "utls")
	case "anytls":
		if hasPass {
			user += ":" + pass
		}
		o["type"], o["password"] = "anytls", user
		tlsFrom(o, q, host, true)
	case "socks", "socks5", "socks4", "http", "https":
		if d, ok := b64(user); ok && !hasPass && strings.Contains(d, ":") {
			user, pass, _ = strings.Cut(d, ":")
		}
		o["type"] = "socks"
		if strings.HasPrefix(scheme, "http") {
			o["type"] = "http"
			if scheme == "https" {
				tlsFrom(o, q, host, true)
			}
		} else if scheme == "socks4" {
			o["version"] = "4a"
		}
		if user != "" {
			o["username"] = user
			if pass != "" {
				o["password"] = pass
			}
		}
	default:
		return s, fmt.Errorf("такой протокол не поддерживается")
	}
	return s, nil
}

// hysteria2://…@host:443,5000-6000/ — url.Parse не принимает список портов
var multiPort = regexp.MustCompile(`^([a-z0-9]+://(?:[^@/?#]*@)?(?:\[[^\]]+\]|[^:/?#]+)):([0-9]+)([,-][0-9,\-]+)`)

func fixPorts(l string) string { return multiPort.ReplaceAllString(l, "$1:$2") }

func portRange(link, mport string) []string {
	if mport == "" {
		if m := multiPort.FindStringSubmatch(link); m != nil {
			mport = m[2] + m[3]
		}
	}
	var out []string
	for _, x := range strings.Split(mport, ",") {
		a, b, r := strings.Cut(strings.TrimSpace(x), "-")
		if a == "" {
			continue
		}
		if !r {
			b = a
		}
		out = append(out, a+":"+b)
	}
	return out
}

func truthy(s string) bool { return s == "1" || strings.EqualFold(s, "true") }

func tlsFrom(o obj, q url.Values, host string, always bool) {
	sec := strings.ToLower(q.Get("security"))
	if !always && sec != "tls" && sec != "reality" && sec != "xtls" {
		return
	}
	if always && sec == "none" {
		return
	}
	t := obj{"enabled": true}
	sni := q.Get("sni")
	if sni == "" {
		sni = q.Get("peer")
	}
	if sni == "" && net.ParseIP(host) == nil {
		sni = host
	}
	if sni == "" {
		sni = q.Get("host")
	}
	if sni != "" {
		t["server_name"] = sni
	}
	if truthy(q.Get("allowInsecure")) || truthy(q.Get("insecure")) || truthy(q.Get("allow_insecure")) {
		t["insecure"] = true
	}
	if a := q.Get("alpn"); a != "" {
		t["alpn"] = strings.Split(a, ",")
	}
	fp := q.Get("fp")
	if sec == "reality" {
		if fp == "" {
			fp = "chrome" // REALITY без отпечатка браузера sing-box не запустит
		}
		r := obj{"enabled": true, "public_key": q.Get("pbk")}
		if sid := q.Get("sid"); sid != "" {
			r["short_id"] = sid
		}
		t["reality"] = r
	}
	if fp != "" && fp != "none" {
		t["utls"] = obj{"enabled": true, "fingerprint": utlsName(fp)}
	}
	o["tls"] = t
}

func utlsName(f string) string {
	switch f = strings.ToLower(f); f {
	case "chrome", "firefox", "edge", "safari", "360", "qq", "ios", "android", "random", "randomized":
		return f
	}
	return "chrome"
}

func transportFrom(s *Server, o obj, q url.Values) {
	typ := strings.ToLower(q.Get("type"))
	if typ == "" {
		typ = strings.ToLower(q.Get("net"))
	}
	host, path := q.Get("host"), q.Get("path")
	switch typ {
	case "", "tcp", "raw":
		if h := q.Get("headerType"); h == "http" {
			s.Err = "Маскировку TCP под HTTP ядро sing-box не поддерживает"
		}
	case "ws":
		t := obj{"type": "ws"}
		if i := strings.Index(path, "?ed="); i >= 0 {
			if n, err := strconv.Atoi(strings.SplitN(path[i+4:], "&", 2)[0]); err == nil && n > 0 {
				t["max_early_data"], t["early_data_header_name"] = n, "Sec-WebSocket-Protocol"
			}
			path = path[:i]
		}
		if path != "" {
			t["path"] = path
		}
		if host != "" {
			t["headers"] = obj{"Host": host}
		}
		o["transport"] = t
	case "grpc", "gun":
		n := q.Get("serviceName")
		if n == "" {
			n = path
		}
		o["transport"] = obj{"type": "grpc", "service_name": n}
	case "httpupgrade":
		t := obj{"type": "httpupgrade"}
		if host != "" {
			t["host"] = host
		}
		if path != "" {
			t["path"] = path
		}
		o["transport"] = t
	case "http", "h2":
		t := obj{"type": "http"}
		if host != "" {
			t["host"] = strings.Split(host, ",")
		}
		if path != "" {
			t["path"] = path
		}
		o["transport"] = t
	case "quic":
		o["transport"] = obj{"type": "quic"}
	case "xhttp", "splithttp":
		o["transport"] = obj{"type": "xhttp"}
		s.Err = "Транспорт XHTTP ядро sing-box не поддерживает — попросите у провайдера другую ссылку (TCP REALITY, WS, gRPC)"
	default:
		o["transport"] = obj{"type": typ}
		s.Err = "Транспорт " + typ + " ядро sing-box не поддерживает"
	}
}

func parseVmessJSON(s Server, d string) (Server, error) {
	var v obj
	if json.Unmarshal([]byte(d), &v) != nil {
		return s, fmt.Errorf("испорченная ссылка vmess")
	}
	g := func(k string) string {
		switch x := v[k].(type) {
		case string:
			return x
		case float64:
			return strconv.Itoa(int(x))
		}
		return ""
	}
	port, _ := strconv.Atoi(g("port"))
	aid, _ := strconv.Atoi(g("aid"))
	if g("add") == "" || port == 0 || g("id") == "" {
		return s, fmt.Errorf("в ссылке vmess нет адреса, порта или UUID")
	}
	s.Name = g("ps")
	sc := g("scy")
	if sc == "" {
		sc = "auto"
	}
	o := obj{"type": "vmess", "server": g("add"), "server_port": port, "uuid": g("id"), "security": sc, "alter_id": aid}
	q := url.Values{}
	q.Set("type", g("net"))
	q.Set("host", g("host"))
	q.Set("path", g("path"))
	q.Set("security", g("tls"))
	q.Set("sni", g("sni"))
	q.Set("alpn", g("alpn"))
	q.Set("fp", g("fp"))
	q.Set("headerType", g("type"))
	q.Set("allowInsecure", g("allowInsecure"))
	if g("net") == "grpc" {
		q.Set("serviceName", g("path"))
	}
	s.Out = o
	if q.Get("sni") == "" && g("host") != "" && g("net") != "tcp" {
		q.Set("sni", strings.Split(g("host"), ",")[0])
	}
	tlsFrom(o, q, g("add"), false)
	transportFrom(&s, o, q)
	return s, nil
}

func parseSS(s Server, body string) (Server, error) {
	body, frag, _ := strings.Cut(body, "#")
	if n, err := url.PathUnescape(frag); err == nil {
		s.Name = n
	}
	body, query, _ := strings.Cut(body, "?")
	body = strings.TrimSuffix(body, "/")
	at := strings.LastIndex(body, "@")
	if at < 0 { // всё в base64
		d, ok := b64(body)
		if !ok {
			return s, fmt.Errorf("испорченная ссылка ss")
		}
		body = d
		if at = strings.LastIndex(body, "@"); at < 0 {
			return s, fmt.Errorf("в ссылке ss нет адреса")
		}
	}
	cred, hp := body[:at], body[at+1:]
	if un, err := url.PathUnescape(cred); err == nil {
		cred = un
	}
	if !strings.Contains(cred, ":") {
		d, ok := b64(cred)
		if !ok {
			return s, fmt.Errorf("в ссылке ss нет шифра и пароля")
		}
		cred = d
	}
	method, pass, _ := strings.Cut(cred, ":")
	host, ps, err := net.SplitHostPort(hp)
	port, _ := strconv.Atoi(ps)
	if err != nil || port == 0 {
		return s, fmt.Errorf("в ссылке ss нет порта")
	}
	o := obj{"type": "shadowsocks", "server": host, "server_port": port, "method": strings.ToLower(method), "password": pass}
	if q, err := url.ParseQuery(query); err == nil {
		if pl := q.Get("plugin"); pl != "" {
			n, opts, _ := strings.Cut(pl, ";")
			switch n {
			case "obfs-local", "simple-obfs":
				o["plugin"], o["plugin_opts"] = "obfs-local", opts
			case "v2ray-plugin":
				o["plugin"], o["plugin_opts"] = n, opts
			default:
				s.Err = "Плагин Shadowsocks «" + cut(n, 20) + "» не поддерживается"
			}
		}
	}
	s.Out = o
	return s, nil
}

// label — «VLESS · TCP · REALITY» под именем сервера
func label(s Server) string {
	t, _ := s.Out["type"].(string)
	names := map[string]string{"vless": "VLESS", "vmess": "VMess", "trojan": "Trojan", "shadowsocks": "Shadowsocks", "hysteria": "Hysteria", "hysteria2": "Hysteria2",
		"tuic": "TUIC", "anytls": "AnyTLS", "socks": "SOCKS", "http": "HTTP"}
	parts := []string{names[t]}
	if t == "vless" || t == "vmess" || t == "trojan" {
		tr := "TCP"
		if x, ok := s.Out["transport"].(obj); ok {
			if n, _ := x["type"].(string); n != "" {
				tr = strings.ToUpper(n)
			}
		}
		parts = append(parts, tr)
	}
	if x, ok := s.Out["tls"].(obj); ok {
		if r, ok := x["reality"].(obj); ok && r != nil {
			parts = append(parts, "REALITY")
		} else if t != "hysteria2" && t != "tuic" && t != "hysteria" {
			parts = append(parts, "TLS")
		}
	}
	for _, e := range s.Extra {
		if e["type"] == "shadowtls" {
			parts = append(parts, "ShadowTLS")
		}
	}
	if n := len(s.Group) + 1; n > 1 {
		parts = append(parts, plural(n, "сервер", "сервера", "серверов"))
	}
	if n := len(s.Spare); n > 0 {
		parts = append(parts, plural(n, "запасной", "запасных", "запасных"))
	}
	return strings.Join(parts, " · ")
}

func plural(n int, one, few, many string) string {
	w := many
	if d := n % 10; n%100 < 11 || n%100 > 14 {
		if d == 1 {
			w = one
		} else if d >= 2 && d <= 4 {
			w = few
		}
	}
	return fmt.Sprintf("%d %s", n, w)
}

func hostOf(s Server) string {
	h, _ := s.Out["server"].(string)
	if len(s.Extra) > 0 {
		if x, _ := s.Extra[len(s.Extra)-1]["server"].(string); x != "" {
			h = x
		}
	}
	return h
}

func sortedKeys(m map[string]bool) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}
