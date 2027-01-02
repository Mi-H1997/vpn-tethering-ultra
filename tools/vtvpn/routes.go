package main

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ---- ip rule. Приоритеты 2800–2899: раньше WARP (2969–2981), Firefox VPN (2990), раздачи (3000) и всех правил netd (от 10000)

const prefLo, prefEnd = 2800, 2899

var lan4 = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "169.254.0.0/16", "224.0.0.0/4", "255.255.255.255/32"}
var lan6 = []string{"fc00::/7", "fe80::/10", "ff00::/8"}

func ruleSet(c Conf, v6 bool) []string {
	var r []string
	add := func(p int, s string) { r = append(r, fmt.Sprintf("%s pref %d", s, prefLo+p)) }
	pass := "goto " + strconv.Itoa(prefEnd)
	tbl := "lookup " + strconv.Itoa(tunTable)
	add(0, fmt.Sprintf("fwmark 0x%x/0x%x %s", coreMark, coreMark, pass))
	add(1, "oif "+tunIf+" "+tbl)
	if !v6 {
		add(2, "to 172.31.77.0/30 "+tbl)
	}
	if c.on("MYVPN_TG") {
		// Telegram — в туннель, даже когда приложение или весь телефон идут мимо VPN
		for _, n := range tgNets(v6) {
			add(4, "to "+n+" "+tbl)
		}
	}
	if c.on("MYVPN_PHONE") {
		if !v6 && fakeOK(c) {
			add(2, "to "+fakeNet+" "+tbl) // условные адреса живут только в туннеле — кто бы их ни получил
		}
		add(3, fmt.Sprintf("fwmark 0x%x/0x%x %s", dnsMark, dnsMark, tbl))
		lan := lan4
		if v6 {
			lan = lan6
		}
		// DNS over TLS резолвера Android (uid 1051): в туннель и к серверу в локальной сети не пускаем мимо
		add(4, "iif lo uidrange 1051-1051 "+tbl)
		for _, n := range lan {
			add(5, "to "+n+" "+pass)
		}
		// protectedFromVpn: сокеты, которым система или VPN-приложение разрешили идти мимо VPN (проверка сети, свой туннель другого клиента)
		add(6, "fwmark 0x20000/0x20000 "+pass)
		uids := uniqInts(appUIDs(c["MYVPN_APPS"]))
		if c["MYVPN_APPS_MODE"] == "only" {
			for _, u := range uids {
				add(8, fmt.Sprintf("iif lo uidrange %d-%d %s", u, u, tbl))
			}
		} else {
			for _, u := range uids {
				add(7, fmt.Sprintf("iif lo uidrange %d-%d %s", u, u, pass))
			}
			add(8, "iif lo "+tbl)
		}
	}
	r = append(r, "pref "+strconv.Itoa(prefEnd)+" nop")
	return r
}

// tgNets — сети Telegram (warp/telegram.txt, список самого Telegram)
func tgNets(v6 bool) []string {
	b, _ := os.ReadFile(filepath.Join(modDir(), "warp", "telegram.txt"))
	var out []string
	for _, l := range strings.Fields(string(b)) {
		if p, err := netip.ParsePrefix(l); err == nil && p.Addr().Is6() == v6 {
			out = append(out, p.String())
		}
	}
	return out
}

// uniqInts — у приложений с общим uid (sharedUserId) правило одно: второе такое же ядро отвергает («File exists»),
// и туннель не поднимался бы
func uniqInts(in []int) []int {
	seen := make(map[int]bool)
	var out []int
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// ip rule show переставляет селекторы, добавляет from all и сокращает /32.
func ruleKey(line string) string {
	f := strings.Fields(line)
	if len(f) == 0 {
		return ""
	}
	pref := strings.TrimSuffix(f[0], ":")
	if strings.HasSuffix(f[0], ":") {
		f = f[1:]
	} else {
		for i, k := range f {
			if k == "pref" && i+1 < len(f) {
				pref = f[i+1]
				f = append(f[:i], f[i+2:]...)
				break
			}
		}
	}
	var uid string
	res := []string{pref}
	for i := 0; i < len(f); i++ {
		switch {
		case f[i] == "from" && i+1 < len(f) && f[i+1] == "all":
			i++
		case f[i] == "uidrange" && i+1 < len(f):
			i++
			uid = f[i]
		default:
			res = append(res, strings.TrimSuffix(f[i], "/32"))
		}
	}
	if uid != "" {
		res = append(res, "uidrange", uid)
	}
	return strings.Join(res, " ")
}

const guardPref = "2888"

// На время замены правил закрываем выход для тех же приложений. Пока
// набор неполный, запрет остаётся за lookup и перед правилами netd.
func guards(want []string) []string {
	var g []string
	for _, r := range want {
		if strings.HasPrefix(r, "iif lo ") && strings.HasSuffix(r, " pref 2808") {
			match, _, _ := strings.Cut(r, " lookup ")
			g = append(g, match+" prohibit pref "+guardPref)
		}
	}
	return g
}

func ruleLines(out string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if len(l) > 4 && l[4] == ':' && strings.HasPrefix(l, "28") {
			lines = append(lines, l)
		}
	}
	return lines
}

func matchesRules(out string, want []string, allowGuard bool) bool {
	left := make(map[string]int)
	for _, r := range want {
		left[ruleKey(r)]++
	}
	for _, l := range ruleLines(out) {
		if allowGuard && strings.HasPrefix(l, guardPref+":") {
			continue
		}
		key := ruleKey(l)
		if left[key] == 0 {
			return false
		}
		left[key]--
		if left[key] == 0 {
			delete(left, key)
		}
	}
	return len(left) == 0
}

func routeReady(out string) bool {
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) >= 3 && f[0] == "default" && f[1] == "dev" && f[2] == tunIf {
			return true
		}
	}
	return false
}

// Не удаляем unreachable, пока ядро не подтвердило маршрут в tun.
// Постоянный запрет мешал бы DHCP и сокетам, привязанным к WAN.
func setRoute(f string, hold bool, run func(string) error, show func(string) string) error {
	t := " table " + strconv.Itoa(tunTable)
	if hold {
		if err := run(f + " route replace unreachable default metric 9999" + t); err != nil {
			return err
		}
		if !strings.Contains(show(f+" route show"+t), "unreachable default") {
			return fmt.Errorf("%s: защитный маршрут не подтверждён", f)
		}
		return nil
	}
	if err := run(f + " route replace default dev " + tunIf + " metric 1" + t); err != nil {
		return err
	}
	status := show(f + " route show" + t)
	if !routeReady(status) {
		return fmt.Errorf("%s: нет маршрута через %s", f, tunIf)
	}
	if strings.Contains(status, "unreachable default") {
		return run(f + " route del unreachable default metric 9999" + t)
	}
	return nil
}

func holdRoutes() error {
	for _, f := range families() {
		if err := setRoute(f, true, ipcmd, ipOut); err != nil {
			return err
		}
	}
	return nil
}

func routesOK(f string, show func(string) string) bool {
	status := show(f + " route show table " + strconv.Itoa(tunTable))
	return routeReady(status) && !strings.Contains(status, "unreachable default")
}

// Подмена команд позволяет проверить отказ ip rule без изменения сети хоста.
type routeOps struct {
	run   func(string) error
	show  func(string) string
	clear func(string, bool)
}

func (ops routeOps) installFamily(f string, want []string) error {
	show := f + " rule show"
	cur := ops.show(show)
	if matchesRules(cur, want, false) {
		if routesOK(f, ops.show) {
			return nil
		}
		// При пересоздании tun правила на месте, заменить нужно только маршрут.
		if err := setRoute(f, false, ops.run, ops.show); err == nil {
			return nil
		}
		// Восстановление не удалось. Поставим запрет и повторим под ним.
	}
	present := make(map[string]bool)
	for _, l := range ruleLines(cur) {
		present[ruleKey(l)] = true
	}
	for _, g := range guards(want) {
		if !present[ruleKey(g)] {
			if err := ops.run(f + " rule add " + g); err != nil {
				return err
			}
		}
	}
	if err := setRoute(f, false, ops.run, ops.show); err != nil {
		return err
	}
	ops.clear(f, true)
	for _, r := range want {
		if err := ops.run(f + " rule add " + r); err != nil {
			return err
		}
	}
	cur = ops.show(show)
	if !matchesRules(cur, want, true) || !routesOK(f, ops.show) {
		return fmt.Errorf("%s: правила VPN не прошли проверку", f)
	}
	for _, l := range ruleLines(cur) {
		if strings.HasPrefix(l, guardPref+":") {
			if err := ops.run(f + " rule del pref " + guardPref); err != nil {
				return err
			}
		}
	}
	return nil
}
