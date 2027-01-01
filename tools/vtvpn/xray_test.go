package main

import (
	"fmt"
	"strings"
	"testing"
)

func xv(tag, host, net, sec string) string {
	return fmt.Sprintf(`{"tag":"%s","protocol":"vless","settings":{"vnext":[{"address":"%s","port":443,"users":[{"id":"11111111-2222-3333-4444-555555555555","encryption":"none","flow":"%s"}]}]},
	 "streamSettings":{"network":"%s","security":"%s","realitySettings":{"serverName":"r.example","fingerprint":"chrome","publicKey":"KEY","shortId":"ab"},"tlsSettings":{"serverName":"t.example","fingerprint":"hellochrome_120","alpn":["h2"]},"sockopt":{"tcpUserTimeout":20000}}}`,
		tag, host, map[bool]string{true: "xtls-rprx-vision", false: ""}[sec == "reality"], net, sec)
}

func profile(name string, outs []string, routing string) string {
	return fmt.Sprintf(`{"remarks":"%s","dns":{},"inbounds":[{"tag":"socks"}],"outbounds":[%s],"routing":%s}`, name,
		strings.Join(append(outs, `{"tag":"direct","protocol":"freedom"}`, `{"tag":"block","protocol":"blackhole"}`, `{"tag":"dns-out","protocol":"dns"}`), ","), routing)
}

const balanced = `{"balancers":[{"tag":"t1","selector":["main-"],"strategy":{"type":"leastPing"},"fallbackTag":"to-t2"},{"tag":"WL","selector":["wl-"],"fallbackTag":"main-a"}],
 "rules":[{"type":"field","port":"53","outboundTag":"dns-out"},{"type":"field","inboundTag":["lb"],"balancerTag":"WL"},{"type":"field","ip":["geoip:private"],"outboundTag":"direct"},{"type":"field","network":"tcp,udp","balancerTag":"t1"}]}`

func sample() string {
	loop := `{"tag":"to-t2","protocol":"loopback","settings":{"inboundTag":"lb"}}`
	return "[" + strings.Join([]string{
		profile("⚡ Авто", []string{loop, xv("main-a", "a.example", "tcp", "reality"), xv("main-b", "b.example", "tcp", "reality"), xv("wl-a", "c.example", "tcp", "reality"), xv("wl-x", "x.example", "xhttp", "tls")}, balanced),
		profile("Один", []string{xv("Один", "d.example", "tcp", "reality")}, `{"rules":[{"type":"field","port":"53","outboundTag":"dns-out"},{"type":"field","inboundTag":["socks","http"],"outboundTag":"Один"}]}`),
		profile("Только XHTTP", []string{loop, xv("main-x", "x.example", "xhttp", "tls"), xv("wl-x", "y.example", "xhttp", "tls")}, balanced),
		profile("Без правил", []string{xv("p", "e.example", "ws", "tls"), xv("q", "f.example", "tcp", "reality")}, `{}`),
	}, ",") + "]"
}

func TestXray(t *testing.T) {
	p := parseText(sample())
	if len(p.Servers) != 4 || len(p.Bad) != 0 {
		t.Fatalf("профилей %d, не понято %v", len(p.Servers), p.Bad)
	}
	a := p.Servers[0]
	if a.Name != "⚡ Авто" || a.Err != "" || len(a.Group) != 1 || len(a.Spare) != 1 || a.Spare[0]["server"] != "c.example" || label(a) != "VLESS · TCP · REALITY · 2 сервера · 1 запасной" {
		t.Errorf("группа: %s | %s", label(a), js(a))
	}
	for _, w := range []string{`"flow":"xtls-rprx-vision"`, `"public_key":"KEY"`, `"short_id":"ab"`, `"server_name":"r.example"`} {
		if !strings.Contains(js(a.Out), w) {
			t.Errorf("нет %s в %s", w, js(a.Out))
		}
	}
	if b := p.Servers[1]; b.Err != "" || hostOf(b) != "d.example" || len(b.Group)+len(b.Spare) != 0 {
		t.Errorf("один: %s", js(b))
	}
	if c := p.Servers[2]; !strings.Contains(c.Err, "XHTTP") || c.Name != "Только XHTTP" {
		t.Errorf("xhttp: %s", js(c))
	}
	if d := p.Servers[3]; hostOf(d) != "e.example" || !strings.Contains(js(d.Out), `"fingerprint":"chrome"`) {
		t.Errorf("без правил — первый outbound: %s", js(d))
	}
	// ID: имя не влияет, состав влияет
	x, y := a, a
	x.Name, y.Spare = "другое", nil
	if serverID(x) != a.ID || serverID(y) == a.ID {
		t.Error("ID группы")
	}
	s, ok := spareOf(a)
	if !ok || hostOf(s) != "c.example" || s.ID != a.ID || s.Name != a.Name {
		t.Errorf("запасные: %s", js(s))
	}
}

func TestGroupConfig(t *testing.T) {
	a := parseText(sample()).Servers[0]
	c := Conf{"MYVPN_FRAGMENT": "1"}
	o := outbounds(a, "proxy", "p-", "1")
	if len(o) != 3 || o[0]["type"] != "urltest" || js(o[0]["outbounds"]) != `["p-m0","p-m1"]` || o[2]["tag"] != "p-m1" || !strings.Contains(js(o[1]), "record_fragment") {
		t.Errorf("группа в настройках: %s", js(o))
	}
	if r := pingOuts(a, 0, c); len(r) != 4 || r[0]["type"] != "selector" || r[3]["tag"] != "s0r" {
		t.Errorf("замер: %s", js(r))
	}
	if js(a.Out["tls"]) != js(parseText(sample()).Servers[0].Out["tls"]) {
		t.Error("сборка настроек испортила сервер")
	}
}

func TestIsHTML(t *testing.T) {
	if !isHTML("text/html; charset=utf-8", []byte("<!DOCTYPE html>")) || !isHTML("text/plain", []byte(" <html>")) || isHTML("text/html", []byte("vless://u@h:1")) || isHTML("text/plain", []byte("dmxlc3M6Ly8=")) {
		t.Error("isHTML")
	}
}
