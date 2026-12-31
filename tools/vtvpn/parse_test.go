package main

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func one(t *testing.T, s string) Server {
	t.Helper()
	p := parseText(s)
	if len(p.Servers) != 1 {
		t.Fatalf("%s: серверов %d, не понято %v", s, len(p.Servers), p.Bad)
	}
	return p.Servers[0]
}

func js(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestLinks(t *testing.T) {
	cases := []struct {
		in, label, name string
		want            []string
	}{
		{"vless://11111111-2222-3333-4444-555555555555@example.com:443?type=tcp&security=reality&pbk=KEY&sid=ab&sni=ya.ru&fp=chrome&flow=xtls-rprx-vision#%F0%9F%87%B8%F0%9F%87%AA%20Sweden",
			"VLESS · TCP · REALITY", "🇸🇪 Sweden", []string{`"public_key":"KEY"`, `"short_id":"ab"`, `"flow":"xtls-rprx-vision"`, `"server_name":"ya.ru"`}},
		{"vless://u@1.2.3.4:8443?type=ws&security=tls&host=a.com&path=%2Fp%3Fed%3D2048&sni=a.com#x", "VLESS · WS · TLS", "x", []string{`"max_early_data":2048`, `"path":"/p"`, `"Host":"a.com"`}},
		{"trojan://pa%3Ass@h.com:443?type=grpc&serviceName=svc#t", "Trojan · GRPC · TLS", "t", []string{`"password":"pa:ss"`, `"service_name":"svc"`}},
		{"ss://" + base64.StdEncoding.EncodeToString([]byte("aes-256-gcm:p@ss")) + "@1.1.1.1:8388#ss", "Shadowsocks", "ss", []string{`"method":"aes-256-gcm"`, `"password":"p@ss"`}},
		{"ss://" + base64.RawURLEncoding.EncodeToString([]byte("chacha20-ietf-poly1305:pw@h.net:99")), "Shadowsocks", "h.net", []string{`"server_port":99`}},
		{"ss://2022-blake3-aes-128-gcm:AAAA%3D%3D@h.net:99#n", "Shadowsocks", "n", []string{`"password":"AAAA=="`}},
		{"hysteria2://pw@h.com:443,5000-6000/?obfs=salamander&obfs-password=o&insecure=1&sni=s.com#hy", "Hysteria2", "hy", []string{`"server_ports":["443:443","5000:6000"]`, `"salamander"`, `"insecure":true`}},
		{"hy2://a:b@h.com:443#hy", "Hysteria2", "hy", []string{`"password":"a:b"`, `"server_port":443`}},
		{"socks5://user:pw@10.0.2.2:10808#s", "SOCKS", "s", []string{`"username":"user"`}},
		{"socks://" + base64.StdEncoding.EncodeToString([]byte("user:pw")) + "@h:1#s", "SOCKS", "s", []string{`"username":"user"`, `"password":"pw"`}},
		{"http://user:pw@h.com:8080", "HTTP", "h.com", []string{`"type":"http"`}},
		{"vmess://" + base64.StdEncoding.EncodeToString([]byte(`{"v":"2","ps":"VM","add":"v.com","port":"443","id":"uu","aid":"0","net":"ws","host":"h.com","path":"/w","tls":"tls"}`)), "VMess · WS · TLS", "VM", []string{`"server_name":"h.com"`, `"path":"/w"`}},
		{"vless://u@[2001:db8::1]:443?security=none", "VLESS · TCP", "2001:db8::1", []string{`"server":"2001:db8::1"`}},
	}
	for _, c := range cases {
		s := one(t, c.in)
		if label(s) != c.label || s.Name != c.name || s.Err != "" {
			t.Errorf("%s: %q %q err=%q", c.in, label(s), s.Name, s.Err)
		}
		for _, w := range c.want {
			if !strings.Contains(js(s.Out), w) {
				t.Errorf("нет %s в %s", w, js(s.Out))
			}
		}
	}
	if s := one(t, "vless://u@h:443?type=xhttp&security=tls"); s.Err == "" {
		t.Error("xhttp должен быть с пояснением")
	}
}

func TestSubs(t *testing.T) {
	list := "vless://u@a:1?security=none#1\nvless://u@b:1?security=none#2\n"
	if p := parseText(base64.StdEncoding.EncodeToString([]byte(list))); len(p.Servers) != 2 {
		t.Errorf("base64: %+v", p)
	}
	for _, in := range []string{"https://sub.example.com/abc", "happ://add/https://sub.example.com/abc", "sing-box://import-remote-profile?url=https%3A%2F%2Fsub.example.com%2Fabc#My",
		"v2raytun://import/https://sub.example.com/abc", "hiddify://import/https://sub.example.com/abc#My"} {
		p := parseText(in)
		if len(p.Subs) != 1 || p.Subs[0].URL != "https://sub.example.com/abc" {
			t.Errorf("%s: %+v", in, p)
		}
	}
	p := parseText(`{"outbounds":[{"type":"selector","tag":"sel","outbounds":["A"]},{"type":"direct","tag":"d"},
	  {"type":"shadowsocks","tag":"A","method":"none","password":"x","detour":"stls","routing_mark":5},{"type":"shadowtls","tag":"stls","server":"9.9.9.9","server_port":443,"version":3,
	   "tls":{"enabled":true,"certificate_path":"/data/x"}}]} // хвост`)
	if len(p.Servers) != 1 || len(p.Servers[0].Extra) != 1 || strings.Contains(js(p), "certificate_path") || strings.Contains(js(p), "routing_mark") || hostOf(p.Servers[0]) != "9.9.9.9" {
		t.Errorf("json: %s", js(p))
	}
	if p := parseText("просто текст"); len(p.Bad) != 1 {
		t.Errorf("мусор: %+v", p)
	}
}
