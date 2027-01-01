// vtvpn — свой VPN модуля VPN Tethering Ultra (GPL-3.0): серверы и подписки, запуск ядра sing-box на собственном tun от root,
// маршруты телефона, сторож туннеля. Ответы команд — JSON одной строкой (для приложения и webctl.sh vpn).
package main

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var version = "dev"

func out(v any) int {
	e := json.NewEncoder(os.Stdout)
	e.SetEscapeHTML(false)
	e.Encode(v)
	return 0
}

func fail(err error) int {
	out(obj{"ok": false, "err": err.Error()})
	return 1
}

func arg(i int) string {
	if len(os.Args) > i {
		return os.Args[i]
	}
	return ""
}

// text — аргумент в base64 (ссылки и имена бывают с чем угодно)
func text(i int) string {
	b, err := base64.StdEncoding.DecodeString(arg(i))
	if err != nil {
		return ""
	}
	return string(b)
}

func main() { os.Exit(run()) }

func run() int {
	verbose = loadConf().on("LOG_VERBOSE")
	switch arg(1) {
	case "run":
		return cmdRun()
	case "up":
		return cmdUp(arg(2))
	case "down":
		stopSuper()
		return out(obj{"ok": true})
	case "reload":
		if p := supervisorPid(); p != 0 {
			kill(p, syscall.SIGHUP)
		}
		return out(obj{"ok": true})
	case "sync": // демон: привести к настройке MYVPN_ENABLE (загрузка телефона, упавший супервизор, импорт настроек)
		on, p := loadConf().on("MYVPN_ENABLE"), supervisorPid()
		if on && p == 0 {
			if st, err := loadStore(); err == nil && st.find(st.Selected) != nil {
				spawn()
			}
		} else if !on && p != 0 {
			stopSuper()
		}
		autoUpdate()
		return 0
	case "status":
		s := readState()
		rx, tx := totals(s.API)
		s.API = ""
		return out(struct {
			State
			Running bool  `json:"running"`
			Rx      int64 `json:"rx"`
			Tx      int64 `json:"tx"`
			Now     int64 `json:"now"`
		}{s, s.Pid > 0, rx, tx, now()})
	case "list":
		return cmdList()
	case "add":
		return cmdAdd(text(2))
	case "add-file":
		b, err := os.ReadFile(arg(2))
		if err != nil {
			return fail(err)
		}
		return cmdAdd(string(b))
	case "sub-update":
		return cmdSubUpdate(arg(2))
	case "rm":
		return edit(func(s *Store) error {
			if s.removeServers(func(x Server) bool { return x.ID == arg(2) }) == 0 {
				return fmt.Errorf("такого сервера нет")
			}
			return nil
		})
	case "rm-sub":
		return edit(func(s *Store) error {
			id := arg(2)
			s.removeServers(func(x Server) bool { return x.Sub == id })
			if id == "" {
				return nil // «Серверы»: добавленные отдельно
			}
			for i, x := range s.Subs {
				if x.ID == id {
					s.Subs = append(s.Subs[:i], s.Subs[i+1:]...)
					return nil
				}
			}
			return fmt.Errorf("такой подписки нет")
		})
	case "rename":
		return edit(func(s *Store) error {
			n := strings.TrimSpace(cut(text(3), 80))
			if n == "" {
				return fmt.Errorf("пустое имя")
			}
			if x := s.find(arg(2)); x != nil {
				x.Name = n
				if u, _, ok := strings.Cut(x.Link, "#"); ok || (x.Link != "" && !strings.HasPrefix(x.Link, "vmess://")) {
					x.Link = u + "#" + url.PathEscape(n)
				}
				return nil
			}
			if x := s.sub(arg(2)); x != nil {
				x.Name, x.Renamed = n, true
				return nil
			}
			return fmt.Errorf("не найдено")
		})
	case "select":
		err := withStore(func(s *Store) error {
			x := s.find(arg(2))
			if x == nil {
				return fmt.Errorf("такого сервера нет")
			}
			if x.Err != "" {
				return fmt.Errorf("%s", x.Err)
			}
			s.Selected = x.ID
			return nil
		})
		if err != nil {
			return fail(err)
		}
		if p := supervisorPid(); p != 0 {
			markConnecting()
			kill(p, syscall.SIGHUP)
		}
		return out(obj{"ok": true})
	case "share":
		return cmdShare(arg(2))
	case "ping":
		return cmdPing(arg(2))
	case "version":
		b, _ := exec.Command(coreBin(), "version").Output()
		c := strings.TrimPrefix(strings.SplitN(string(b), "\n", 2)[0], "sing-box version ")
		return out(obj{"ok": true, "vtvpn": version, "core": strings.TrimSpace(c)})
	}
	fmt.Fprintln(os.Stderr, "vtvpn: up [ID] | down | reload | sync | status | list | add B64 | add-file ФАЙЛ | sub-update [ID] | rm ID | rm-sub ID | rename ID B64 | select ID | share ID | ping [ID|sub:ID] | version")
	return 2
}

func edit(f func(*Store) error) int {
	before, _ := loadStore()
	if err := withStore(f); err != nil {
		return fail(err)
	}
	afterEdit(before)
	return out(obj{"ok": true})
}

// afterEdit — выбранный сервер сменился или удалён: работающий VPN перечитать, серверов не осталось — выключить
func afterEdit(before *Store) {
	p := supervisorPid()
	if p == 0 || before == nil {
		return
	}
	s, err := loadStore()
	if err != nil {
		return
	}
	if s.Selected == "" {
		stopSuper()
	} else if s.Selected != before.Selected {
		kill(p, syscall.SIGHUP)
	}
}

func markConnecting() {
	st := readState()
	st.State, st.Err, st.Since, st.Latency, st.Fallback, st.Main = "connecting", "", 0, 0, false, ""
	b, _ := json.Marshal(st)
	writeFile(pathState(), b)
}

func spawn() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	writeFile(pathState(), []byte(`{"state":"connecting"}`))
	c := exec.Command(exe, "run")
	c.Dir = "/"
	c.SysProcAttr = daemonAttr()
	if err := c.Start(); err != nil {
		return err
	}
	pid := c.Process.Pid
	go c.Wait()
	for i := 0; i < 60; i++ { // пока не запишет свой pid, status считал бы VPN выключенным
		if supervisorPid() == pid {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	return nil
}

func stopSuper() {
	p := supervisorPid()
	if p != 0 {
		kill(p, syscall.SIGTERM)
		for i := 0; i < 120 && supervisorPid() == p; i++ {
			time.Sleep(50 * time.Millisecond)
		}
		if supervisorPid() != p {
			return
		}
		kill(p, syscall.SIGKILL)
	}
	// убитый супервизор: ядро гаснет само (Pdeathsig), остальное снимаем за него
	if _, err := os.Stat("/sys/class/net/" + tunIf); err == nil || rulesCount("-4") > 0 {
		rulesRemove()
		tunDelete()
	}
	os.Remove(pathPid())
	writeFile(pathState(), []byte(`{"state":"off"}`))
}

func cmdUp(id string) int {
	err := withStore(func(s *Store) error {
		if id != "" {
			if s.find(id) == nil {
				return fmt.Errorf("такого сервера нет")
			}
			s.Selected = id
		}
		if len(s.Servers) == 0 {
			return fmt.Errorf("нет серверов: добавьте ссылку или подписку")
		}
		return nil
	})
	if err != nil {
		return fail(err)
	}
	if p := supervisorPid(); p != 0 {
		markConnecting()
		kill(p, syscall.SIGHUP)
	} else if err := spawn(); err != nil {
		return fail(err)
	}
	return out(obj{"ok": true})
}

func cmdList() int {
	s, err := loadStore()
	if err != nil {
		return fail(err)
	}
	list := []obj{}
	for _, x := range s.Servers {
		list = append(list, obj{"id": x.ID, "sub": x.Sub, "name": x.Name, "label": label(x), "host": hostOf(x), "err": x.Err, "ping": x.Ping, "link": x.Link != "", "insecure": x.Insecure})
	}
	subs := []obj{}
	for _, x := range s.Subs {
		h := ""
		if u, err := url.Parse(x.URL); err == nil {
			h = u.Hostname()
		}
		subs = append(subs, obj{"id": x.ID, "name": x.Name, "host": h, "updated": x.Updated, "err": x.Err, "used": x.Used, "total": x.Total, "expire": x.Expire})
	}
	return out(obj{"ok": true, "selected": s.Selected, "subs": subs, "servers": list})
}

func cmdShare(id string) int {
	s, err := loadStore()
	if err != nil {
		return fail(err)
	}
	if x := s.sub(id); x != nil {
		return out(obj{"ok": true, "name": x.Name, "link": x.URL})
	}
	x := s.find(id)
	if x == nil {
		return fail(fmt.Errorf("не найдено"))
	}
	outs := outbounds(*x, x.Name, "", "0")
	b, _ := json.MarshalIndent(obj{"outbounds": outs}, "", "  ")
	return out(obj{"ok": true, "name": x.Name, "link": x.Link, "json": string(b)})
}

func cmdAdd(t string) int {
	p := parseText(t)
	if len(p.Servers)+len(p.Subs) == 0 {
		m := "не нашёл здесь ни ссылок серверов, ни подписки"
		if len(p.Bad) > 0 {
			m += " (" + strings.Join(p.Bad[:min(3, len(p.Bad))], "; ") + ")"
		}
		return fail(fmt.Errorf("%s", m))
	}
	if err := validate(p.Servers); err != nil {
		return fail(err)
	}
	added, dup := 0, 0
	first := ""
	err := withStore(func(s *Store) error {
		for _, x := range p.Servers {
			if s.addServer(x) {
				added++
				if first == "" {
					first = x.ID
				}
			} else {
				dup++
			}
		}
		return nil
	})
	if err != nil {
		return fail(err)
	}
	var errs []string
	subs := 0
	for _, r := range p.Subs {
		n, err := addSub(r)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		subs++
		added += n
	}
	if len(errs) > 0 && added+dup+subs == 0 {
		return fail(fmt.Errorf("%s", strings.Join(errs, "; ")))
	}
	return out(obj{"ok": true, "added": added, "dup": dup, "subs": subs, "bad": len(p.Bad), "err": strings.Join(errs, "; "), "first": first})
}

func addSub(r SubRef) (int, error) {
	list, meta, err := fetchSub(r.URL)
	if err != nil {
		return 0, err
	}
	id := subID(r.URL)
	return len(list), withStore(func(s *Store) error {
		x := s.sub(id)
		if x == nil {
			s.Subs = append(s.Subs, Sub{ID: id, URL: r.URL, Name: r.Name, Renamed: r.Name != ""})
			x = &s.Subs[len(s.Subs)-1]
		}
		meta.apply(x)
		s.setSub(id, list)
		return nil
	})
}

type subMeta struct {
	name                string
	used, total, expire int64
}

func (m subMeta) apply(x *Sub) {
	if !x.Renamed && m.name != "" {
		x.Name = m.name
	}
	if x.Name == "" {
		if u, err := url.Parse(x.URL); err == nil {
			x.Name = u.Hostname()
		}
	}
	x.Used, x.Total, x.Expire, x.Err = m.used, m.total, m.expire, ""
	x.Updated, x.Tried = now(), now()
}

func fetchSub(u string) ([]Server, subMeta, error) {
	var m subMeta
	c := loadConf()
	dns := append(strings.Fields(c["DNS_BOOTSTRAP"]), sysDNS()...)
	try := 0
	d := &net.Dialer{Timeout: 8 * time.Second, Resolver: &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		s := dns[try%len(dns)]
		try++
		if !strings.Contains(s, ":") {
			s += ":53"
		}
		return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "udp", s)
	}}}
	hc := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{Proxy: nil, DialContext: d.DialContext, TLSClientConfig: &tls.Config{RootCAs: roots()}, ForceAttemptHTTP2: true}}
	// Часть панелей отвечает только программам из своего списка, остальным — страницей входа. Поэтому вторая попытка — с именем ядра;
	// первой её не делаем: от имени зависит формат ответа, у работающих подписок он меняться не должен
	var p Parsed
	var x *http.Response
	for _, ua := range []string{"VPN-Tether/" + version, "VPN-Tether/" + version + " sing-box/1.14.13"} {
		r, err := http.NewRequest("GET", u, nil)
		if err != nil {
			return nil, m, fmt.Errorf("неверный адрес подписки")
		}
		r.Header.Set("User-Agent", ua)
		y, err := hc.Do(r)
		if err != nil {
			if e, ok := err.(*url.Error); ok {
				err = e.Err // без адреса подписки: он — ключ
			}
			return nil, m, fmt.Errorf("подписка не скачалась: %s", netErr(err))
		}
		b, err := io.ReadAll(io.LimitReader(y.Body, 8<<20))
		y.Body.Close()
		if err != nil {
			return nil, m, fmt.Errorf("подписка не скачалась: %s", netErr(err))
		}
		x, p = y, Parsed{}
		if y.StatusCode != 200 {
			continue
		}
		if isHTML(y.Header.Get("Content-Type"), b) {
			p.Bad = []string{"HTML"}
			continue
		}
		if p = parseText(string(b)); len(p.Servers) > 0 {
			break
		}
	}
	if x.StatusCode != 200 {
		return nil, m, fmt.Errorf("подписка: сервер ответил HTTP %d", x.StatusCode)
	}
	if len(p.Servers) == 0 {
		switch {
		case len(p.Bad) > 0 && p.Bad[0] == "HTML":
			return nil, m, fmt.Errorf("по этой ссылке открывается веб-страница, а не подписка — проверьте ссылку")
		case len(p.Bad) > 0 && p.Bad[0] == "Clash YAML":
			return nil, m, fmt.Errorf("подписка в формате Clash YAML не поддерживается — возьмите ссылку для v2rayNG или sing-box")
		}
		return nil, m, fmt.Errorf("в подписке нет серверов")
	}
	if t := x.Header.Get("profile-title"); t != "" {
		if e, ok := strings.CutPrefix(t, "base64:"); ok {
			if d, ok := b64(e); ok {
				t = d
			}
		} else if d, err := url.PathUnescape(t); err == nil {
			t = d
		}
		m.name = cut(strings.TrimSpace(t), 60)
	}
	for _, kv := range strings.Split(x.Header.Get("subscription-userinfo"), ";") {
		k, v, _ := strings.Cut(strings.TrimSpace(kv), "=")
		n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		switch k {
		case "upload", "download":
			m.used += n
		case "total":
			m.total = n
		case "expire":
			m.expire = n
		}
	}
	id := subID(u)
	for i := range p.Servers {
		p.Servers[i].Sub = id
		p.Servers[i].ID = serverID(p.Servers[i])
	}
	if err := validate(p.Servers); err != nil {
		return nil, m, err
	}
	return p.Servers, m, nil
}

func isHTML(ct string, b []byte) bool {
	t := strings.ToLower(strings.TrimSpace(string(b[:min(len(b), 256)])))
	return strings.HasPrefix(ct, "text/html") && !strings.Contains(t, "://") || strings.HasPrefix(t, "<!doctype") || strings.HasPrefix(t, "<html")
}

func updateSub(id string) error {
	s, err := loadStore()
	if err != nil {
		return err
	}
	x := s.sub(id)
	if x == nil {
		return fmt.Errorf("такой подписки нет")
	}
	list, meta, ferr := fetchSub(x.URL)
	err = withStore(func(s *Store) error {
		x := s.sub(id)
		if x == nil {
			return nil
		}
		x.Tried = now()
		if ferr != nil {
			x.Err = ferr.Error() // прежние серверы остаются
			return nil
		}
		meta.apply(x)
		s.setSub(id, list)
		return nil
	})
	if ferr != nil {
		return ferr
	}
	return err
}

func cmdSubUpdate(id string) int {
	before, err := loadStore()
	if err != nil {
		return fail(err)
	}
	var errs []string
	n := 0
	for _, x := range before.Subs {
		if id != "" && id != "all" && id != x.ID {
			continue
		}
		n++
		if err := updateSub(x.ID); err != nil {
			errs = append(errs, x.Name+": "+err.Error())
		}
	}
	afterEdit(before)
	if n > 0 && len(errs) == n {
		return fail(fmt.Errorf("%s", strings.Join(errs, "; ")))
	}
	return out(obj{"ok": true, "updated": n - len(errs), "err": strings.Join(errs, "; ")})
}

// autoUpdate — подписки по расписанию (MYVPN_SUB_HOURS); не вышло — следующая попытка через час
func autoUpdate() {
	h, _ := strconv.Atoi(loadConf()["MYVPN_SUB_HOURS"])
	s, err := loadStore()
	if h <= 0 || err != nil || wan() == "" {
		return
	}
	for _, x := range s.Subs {
		if now()-x.Updated < int64(h)*3600 || now()-x.Tried < 3600 {
			continue
		}
		if err := updateSub(x.ID); err != nil {
			logf("WARNING", "подписка «%s» не обновилась: %v", x.Name, err)
		}
	}
	afterEdit(s)
}

func cmdPing(what string) int {
	s, err := loadStore()
	if err != nil {
		return fail(err)
	}
	var list []Server
	sub, bySub := strings.CutPrefix(what, "sub:")
	for _, x := range s.Servers {
		if what == "" || what == "all" || x.ID == what || (bySub && x.Sub == sub) {
			list = append(list, x)
		}
	}
	res, perr := pingAll(list, 5*time.Second)
	if len(res) > 0 {
		withStore(func(s *Store) error {
			for id, ms := range res {
				if x := s.find(id); x != nil {
					x.Ping = ms
				}
			}
			return nil
		})
	}
	if perr != nil {
		return fail(perr)
	}
	return out(obj{"ok": true, "ping": res})
}

// netErr — сетевая ошибка Go словами
func netErr(err error) string {
	l := strings.ToLower(err.Error())
	for _, x := range [][2]string{
		{"no such host", "не найден адрес сайта"},
		{"timeout", "сайт не отвечает"},
		{"deadline", "сайт не отвечает"},
		{"refused", "сайт отклоняет соединение"},
		{"unreachable", "нет интернета"},
		{"certificate", "сертификат сайта не прошёл проверку"},
		{"x509", "сертификат сайта не прошёл проверку"},
		{"eof", "сайт оборвал соединение"},
		{"reset", "сайт оборвал соединение"},
	} {
		if strings.Contains(l, x[0]) {
			return x[1]
		}
	}
	return err.Error()
}
