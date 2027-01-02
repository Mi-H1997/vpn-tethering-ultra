package main

// Конфиг sing-box: свой tun, DNS через туннель, исходящие ядра — с меткой coreMark (мимо собственных ip rule).

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	tunIf    = "tun77" // «tun…»: все правила модуля «мимо tun+» (обход, YouTube) действуют и на него; у Android счёт идёт с tun0
	tunAddr4 = "172.31.77.1/30"
	tunDNS4  = "172.31.77.2" // DNS раздачи и телефона: порт 53 ядро забирает себе (hijack-dns), какой бы адрес ни спросили
	tunAddr6 = "fdfe:77:77::1/126"
	tunTable = 1977
	coreMark = 0x00400000 // пакеты ядра: биты 21–28 метки Android не использует (netd Fwmark.h, reserved)
	dnsMark  = 0x00800000 // DNS телефона: в туннель при любой метке netd
	coreGID  = 3988       // группа ядра: мимо AdGuard (nat) и мимо обхода; метку на rmnet стирает qcom_qos_reset
	tunMTU   = 9000
	fakeNet  = "198.18.0.0/15" // Windows принимает (в отличие от 240.0.0.0/4)
	defDNS   = "https://1.1.1.1/dns-query"
)

// Fake-IP: на запрос имени ядро сразу отдаёт условный адрес, имя уходит серверу вместе с соединением. Без этого перед каждым
// новым сайтом — лишний круг до сервера и обратно за DNS. Настоящие адреса нужны, когда по ним делят трафик (российские сети
// напрямую), когда через VPN только выбранные приложения (у телефона один кэш DNS на всех) и когда задан свой DNS
func fakeOK(c Conf) bool {
	return c.on("MYVPN_FAKEIP") && !c.on("MYVPN_RU") && (c["MYVPN_DNS"] == "" || c["MYVPN_DNS"] == defDNS) &&
		!(c.on("MYVPN_PHONE") && c["MYVPN_APPS_MODE"] == "only")
}

// fakeRules — кому всё-таки настоящий адрес, остальным — условный
func fakeRules() []any {
	return []any{
		// проверка сети Android идёт мимо VPN, по ней система выбирает Wi-Fi или мобильную; Windows ждёт точный адрес dns.msftncsi.com
		obj{"domain": []string{"connectivitycheck.gstatic.com", "connectivitycheck.android.com", "www.google.com", "play.googleapis.com", "clients3.google.com",
			"www.google.cn", "connect.rom.miui.com", "www.msftconnecttest.com"},
			// VoWiFi оператора, локальные имена; имя без точки (wpad у Windows) должно получить «нет такого», иначе браузер ждёт
			"domain_suffix": []string{"msftncsi.com", "3gppnetwork.org", "local", "lan", "home.arpa"},
			"domain_regex":  []string{`^[^.]+$`, `^wpad\.`, `(^|\.)stun[0-9]*\.`}, "server": "remote"},
		// срок короткий: VPN выключили — условные адреса быстро забываются
		obj{"query_type": []string{"A", "AAAA", "HTTPS", "SVCB"}, "server": "fake", "rewrite_ttl": 10},
	}
}

// корни Mozilla из самого ядра: /etc/ssl на Android нет, а в Android 8 нет части нынешних корней
var certStore = obj{"store": "mozilla"}

func deep(o obj) obj {
	b, _ := json.Marshal(o)
	var c obj
	json.Unmarshal(b, &c)
	return c
}

func outbounds(s Server, tag, prefix, fragment string) []obj {
	if len(s.Group) > 0 {
		// профиль: каждый сервер отдельно, сверху — выбор самого быстрого; разница меньше 50 мс сервер не меняет
		res, tags := []obj{}, []string{}
		for i, m := range append([]obj{s.Out}, s.Group...) {
			t := fmt.Sprintf("%sm%d", prefix, i)
			tags = append(tags, t)
			res = append(res, outbounds(Server{Out: m}, t, t+"-", fragment)...)
		}
		return append([]obj{{"type": "urltest", "tag": tag, "outbounds": tags, "url": delayURL, "interval": "3m", "tolerance": 50}}, res...)
	}
	o := deep(s.Out)
	o["tag"] = tag
	res := []obj{o}
	if d, _ := o["detour"].(string); d != "" {
		o["detour"] = prefix + d
	}
	for _, e := range s.Extra {
		c := deep(e)
		t, _ := c["tag"].(string)
		c["tag"] = prefix + t
		if d, _ := c["detour"].(string); d != "" {
			c["detour"] = prefix + d
		}
		res = append(res, c)
	}
	// дробление ClientHello — только у соединения, которое видит оператор (последнее звено), и только TCP
	last := res[len(res)-1]
	if t, ok := last["tls"].(obj); ok && last["type"] != "hysteria2" && last["type"] != "tuic" && last["type"] != "hysteria" {
		switch fragment {
		case "1":
			t["record_fragment"] = true
		case "2":
			t["fragment"] = true
		}
	}
	keepAlive(last)
	return res
}

// keepAlive — проверка молчащих соединений с сервером. Сама sing-box начинает через 5 мин и ждёт по 75 с: оператор к тому
// времени мог забыть соединение, а сообщения с сервера терялись бы. Чаще двух минут — лишняя работа модему
func keepAlive(o obj) {
	switch o["type"] {
	case "hysteria2", "hysteria", "tuic": // там QUIC, он проверяет себя сам
		return
	}
	for k, v := range map[string]string{"tcp_keep_alive": "2m", "tcp_keep_alive_interval": "20s"} {
		if _, ok := o[k]; !ok {
			o[k] = v
		}
	}
}

func dnsServer(u, tag, detour string) obj {
	o := obj{"tag": tag}
	if detour != "" {
		o["detour"] = detour
	}
	if !strings.Contains(u, "://") {
		u = "udp://" + u
	}
	p, err := url.Parse(u)
	if err != nil || p.Hostname() == "" {
		p, _ = url.Parse("https://1.1.1.1/dns-query")
	}
	o["type"], o["server"] = p.Scheme, p.Hostname()
	if p.Scheme == "https" && p.Path != "" && p.Path != "/dns-query" {
		o["path"] = p.Path
	}
	if n, _ := strconv.Atoi(p.Port()); n > 0 {
		o["server_port"] = n
	}
	if net.ParseIP(p.Hostname()) == nil {
		o["domain_resolver"] = "boot"
	}
	return o
}

func logLevel(c Conf) string {
	if c.on("LOG_VERBOSE") {
		return "info"
	}
	return "error"
}

func mainConfig(s Server, c Conf, boot string, v6 bool) obj {
	addr := []string{tunAddr4}
	if v6 {
		addr = append(addr, tunAddr6)
	}
	dnsRules := []any{}
	rules := []any{}
	sets := []any{}
	ads := adSet(c)
	if c.on("MYVPN_RU") {
		rules = append(rules, obj{"action": "sniff", "timeout": "300ms"})
	}
	rules = append(rules, obj{"port": 53, "action": "hijack-dns"}, obj{"ip_is_private": true, "outbound": "direct"})
	if c.on("MYVPN_TG") {
		// раньше «приложений мимо VPN» и российских сетей
		if n := append(tgNets(false), tgNets(true)...); len(n) > 0 {
			rules = append(rules, obj{"ip_cidr": n, "outbound": "proxy"})
		}
	}
	fake := fakeOK(c)
	if fake && c.on("MYVPN_PHONE") {
		// приложения «мимо VPN» берут адреса из того же кэша DNS: соединение с условным адресом попадает сюда — выпускаем напрямую
		if u := uniqInts(appUIDs(c["MYVPN_APPS"])); len(u) > 0 {
			rules = append(rules, obj{"user_id": u, "outbound": "direct"})
		}
	}
	if ads != "" {
		sets = append(sets, obj{"type": "local", "tag": "ads", "format": "binary", "path": ads})
		// «нет такого имени» — сразу, без похода к серверу; раньше правил .ru: реклама Яндекса тоже там
		dnsRules = append(dnsRules, obj{"rule_set": "ads", "action": "predefined", "rcode": "NXDOMAIN"})
		if !c.on("MYVPN_RU") { // там имя уже достали у всех соединений
			// раздача со своим DNS приносит готовый адрес: имя берём из первого пакета, только у сайтов — остальным ждать незачем
			rules = append(rules, obj{"port": []int{80, 443}, "action": "sniff", "timeout": "300ms"})
		}
		// no_drop: после многих отказов подряд ядро иначе молча бросает пакеты, и страницы ждали бы рекламу до тайм-аута
		rules = append(rules, obj{"rule_set": "ads", "action": "reject", "no_drop": true})
	}
	if c.on("MYVPN_RU") {
		ru := []string{".ru", ".su", ".xn--p1ai"}
		dnsRules = append(dnsRules, obj{"domain_suffix": ru, "server": "boot"})
		rules = append(rules, obj{"domain_suffix": ru, "outbound": "direct"})
		if p := ruSet(); p != "" {
			rules = append(rules, obj{"rule_set": "ru", "outbound": "direct"})
			sets = append(sets, obj{"type": "local", "tag": "ru", "format": "source", "path": p})
		}
	}
	route := obj{"rules": rules, "final": "proxy", "default_mark": coreMark, "default_domain_resolver": "boot"}
	if len(sets) > 0 {
		route["rule_set"] = sets
	}
	outs := []any{}
	for _, o := range outbounds(s, "proxy", "p-", c["MYVPN_FRAGMENT"]) {
		outs = append(outs, o)
	}
	direct := obj{"type": "direct", "tag": "direct"}
	keepAlive(direct)
	outs = append(outs, direct)
	remote := defDNS
	if f := strings.Fields(c["MYVPN_DNS"]); len(f) > 0 {
		remote = f[0]
	}
	servers := []any{dnsServer(remote, "remote", "proxy"), dnsServer(boot, "boot", "")}
	cfg := obj{
		"certificate": certStore,
		"log":         obj{"level": logLevel(c), "timestamp": false},
		"dns": obj{"servers": servers, "rules": dnsRules,
			// только IPv4: у большинства серверов IPv6 нет, и приложения ждали бы его до тайм-аута
			"final": "remote", "strategy": "ipv4_only",
			// срок записи вышел — отвечаем прежним адресом сразу, новый узнаём в фоне
			"optimistic": obj{"enabled": true, "timeout": "6h"}},
		"inbounds":  []any{obj{"type": "tun", "tag": "tun", "interface_name": tunIf, "address": addr, "mtu": tunMTU, "auto_route": false, "stack": "mixed"}},
		"outbounds": outs,
		"route":     route,
	}
	if fake {
		d := cfg["dns"].(obj)
		d["servers"] = append(servers, obj{"type": "fakeip", "tag": "fake", "inet4_range": fakeNet})
		d["rules"] = append(dnsRules, fakeRules()...)
		// ядро перезапускается при смене сети и сервера, а у клиентов адреса остаются — таблица переживает перезапуск
		cfg["experimental"] = obj{"cache_file": obj{"enabled": true, "path": filepath.Join(dataDir, "fakeip.db"), "store_fakeip": true}}
	}
	return cfg
}

// adSet — рекламные и следящие узлы (dns/ads.srs), когда MYVPN_ADBLOCK включён
func adSet(c Conf) string {
	p := filepath.Join(modDir(), "dns", "ads.srs")
	if _, err := os.Stat(p); err != nil || !c.on("MYVPN_ADBLOCK") {
		return ""
	}
	return p
}

// ruSet — сети России (warp/ru-ipv4.rules, формат iptables-restore) в наборе правил sing-box; пересобирается, когда список новее
func ruSet() string {
	src, dst := filepath.Join(modDir(), "warp", "ru-ipv4.rules"), filepath.Join(dataDir, "ru.json")
	a, err := os.Stat(src)
	if err != nil {
		return ""
	}
	if b, err := os.Stat(dst); err == nil && b.ModTime().After(a.ModTime()) {
		return dst
	}
	f, err := os.Open(src)
	if err != nil {
		return ""
	}
	defer f.Close()
	var nets []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		for _, w := range strings.Fields(sc.Text()) {
			if p, err := netip.ParsePrefix(w); err == nil && p.Addr().Is4() {
				nets = append(nets, p.String())
			}
		}
	}
	if len(nets) == 0 || writeJSON(dst, obj{"version": 3, "rules": []any{obj{"ip_cidr": nets}}}) != nil {
		return ""
	}
	return dst
}

// pingOuts — сервер под именем s<номер>, его запасные — s<номер>r
func pingOuts(s Server, i int, c Conf) []obj {
	r := outbounds(s, fmt.Sprintf("s%d", i), fmt.Sprintf("s%d-", i), c["MYVPN_FRAGMENT"])
	if x, ok := spareOf(s); ok {
		r = append(r, outbounds(x, fmt.Sprintf("s%dr", i), fmt.Sprintf("s%dr-", i), c["MYVPN_FRAGMENT"])...)
	}
	// urltest при запуске проверяет себя сам и на замер в это время отвечает пустотой; список без самопроверки меряется честно
	for j, o := range r {
		if o["type"] == "urltest" {
			r[j] = obj{"type": "selector", "tag": o["tag"], "outbounds": o["outbounds"]}
		}
	}
	return r
}

func pingConfig(list []Server, c Conf, boot string, port int, secret string) obj {
	outs := []any{obj{"type": "direct", "tag": "direct"}}
	for i, s := range list {
		for _, o := range pingOuts(s, i, c) {
			outs = append(outs, o)
		}
	}
	return obj{
		"certificate":  certStore,
		"log":          obj{"level": "fatal", "timestamp": false},
		"dns":          obj{"servers": []any{dnsServer(boot, "boot", "")}, "final": "boot", "strategy": "ipv4_only"},
		"outbounds":    outs,
		"route":        obj{"final": "direct", "default_mark": coreMark, "default_domain_resolver": "boot"},
		"experimental": obj{"clash_api": obj{"external_controller": fmt.Sprintf("127.0.0.1:%d", port), "secret": secret}},
	}
}

func modDir() string {
	if d := os.Getenv("VTVPN_MOD"); d != "" {
		return d
	}
	if e, err := os.Executable(); err == nil {
		return filepath.Dir(filepath.Dir(e))
	}
	return "/data/adb/modules/native-vpn"
}

// ядро лежит рядом, с тем же суффиксом архитектуры: vtvpn-arm64 -> sing-box-arm64
func coreBin() string {
	e, _ := os.Executable()
	n := filepath.Base(e)
	suf := ""
	if i := strings.LastIndexByte(n, '-'); i >= 0 {
		suf = n[i:]
	}
	return filepath.Join(filepath.Dir(e), "sing-box"+suf)
}
