package main

// Супервизор: держит tun, правила и ядро, следит, что туннель возит трафик. Молчит — перезапуск ядра, потом запасной сервер.

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var tmpDir = envOr("VTVPN_TMP", "/data/local/tmp")

func pathState() string { return filepath.Join(tmpDir, "vpn_tether_vpn.state") }
func pathPid() string   { return filepath.Join(tmpDir, "vpn_tether_vpn.pid") }
func pathLog() string   { return filepath.Join(tmpDir, "vpn_tether_vpn.log") }

type State struct {
	State    string `json:"state"` // off, connecting, up, noreply (сервер молчит), nonet (нет интернета), error
	Server   string `json:"server,omitempty"`
	Name     string `json:"name,omitempty"`
	Main     string `json:"main,omitempty"`     // выбранный сервер, когда работаем через запасной
	Fallback bool   `json:"fallback,omitempty"` // сейчас запасной
	Since    int64  `json:"since,omitempty"`
	Latency  int    `json:"latency,omitempty"`
	Err      string `json:"err,omitempty"`
	Pid      int    `json:"pid,omitempty"`
	API      string `json:"api,omitempty"` // «порт пароль» счётчиков ядра; наружу не отдаётся
}

var verbose bool

// logf — в журнал VPN; предупреждения и ошибки — и в журнал модуля. INFO только при LOG_VERBOSE=1
func logf(level, format string, a ...any) {
	if level == "INFO" && !verbose {
		return
	}
	msg := fmt.Sprintf(format, a...)
	ts := time.Now().Format("15:04:05")
	if st, err := os.Stat(pathLog()); err == nil && st.Size() > 512<<10 {
		os.Rename(pathLog(), pathLog()+".old")
	}
	appendLine(pathLog(), fmt.Sprintf("[%s %s] %s: %s", time.Now().Format("02.01"), ts, level, msg))
	if level != "INFO" {
		appendLine(filepath.Join(tmpDir, "vpn_tether.log"), fmt.Sprintf("[%s] %s: VPN: %s", ts, level, msg))
	}
}

// notef — важное, но не сбой: всегда в журнал VPN. NOTE латиницей: webctl.sh ищет такие строки, а toybox grep кириллицу не находит
func notef(format string, a ...any) {
	appendLine(pathLog(), fmt.Sprintf("[%s] NOTE: ", time.Now().Format("02.01 15:04:05"))+fmt.Sprintf(format, a...))
}

func appendLine(p, l string) {
	if f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		f.WriteString(l + "\n")
		f.Close()
	}
}

func supervisorPid() int {
	b, _ := os.ReadFile(pathPid())
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	if pid <= 1 {
		return 0
	}
	c, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	f := strings.Split(string(c), "\x00")
	if len(f) > 1 && strings.Contains(filepath.Base(f[0]), "vtvpn") && f[1] == "run" {
		return pid
	}
	return 0
}

func readState() State {
	var s State
	b, _ := os.ReadFile(pathState())
	json.Unmarshal(b, &s)
	pid := supervisorPid()
	if pid == 0 {
		return State{State: "off"}
	}
	if s.State == "" || s.State == "off" || (s.Pid != 0 && s.Pid != pid) {
		s = State{State: "connecting"}
	}
	s.Pid = pid
	return s
}

type core struct {
	cmd  *exec.Cmd
	stop context.CancelFunc
	done chan struct{}
	mu   sync.Mutex
	tail []string // только ошибки: по ним объясняем, что не так с сервером
	errs int      // ошибок с последнего takeErrs
}

func (c *core) takeErrs() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := c.errs
	c.errs = 0
	return n
}

func (c *core) alive() bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

func (c *core) last() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.tail) == 0 {
		return ""
	}
	return c.tail[len(c.tail)-1]
}

func (c *core) kill() {
	if c == nil {
		return
	}
	if c.alive() {
		c.cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-c.done:
		case <-time.After(3 * time.Second):
		}
	}
	c.stop()
	<-c.done
}

type super struct {
	conf       Conf
	st         State
	srv        Server
	c          *core
	phoneRules bool                // правила DNS телефона установлены
	want       map[string][]string // ожидаемые правила отдельно для IPv4 и IPv6
	wan        string
	sig        chan os.Signal
	net        chan struct{} // сеть могла смениться — проверить сейчас, а не через 5 с
	stopped    bool
}

func (s *super) set(state, err string) {
	if state == "up" && s.st.State != "up" && s.st.Since == 0 {
		s.st.Since = now()
	}
	s.st.State, s.st.Err = state, err
	s.st.Server, s.st.Name, s.st.Pid = s.srv.ID, s.srv.Name, os.Getpid()
	b, _ := json.Marshal(s.st)
	writeFile(pathState(), b)
}

func (s *super) startCore() error {
	s.set("connecting", "")
	if s.c != nil {
		// Не трогаем работающий tun, пока не установлен защитный маршрут.
		if err := holdRoutes(); err != nil {
			return err
		}
		s.c.kill()
		s.c = nil
		tunDelete()
		coreRule6Clear()
	}
	// Повтор после ошибки создания устройства тоже должен пройти этот путь.
	if err := tunCreate(); err != nil {
		return err
	}
	if err := s.applyRules(); err != nil {
		return err
	}
	boot := pickBoot(s.conf, []string{hostOf(s.srv)})
	cfg := mainConfig(s.srv, s.conf, boot, hasV6())
	s.st.API = apiAdd(cfg)
	f := filepath.Join(dataDir, "config.json")
	if err := writeJSON(f, cfg); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := coreCmd(ctx, "run", "-c", f)
	r, w, err := os.Pipe()
	if err != nil {
		cancel()
		return err
	}
	cmd.Stdout, cmd.Stderr = w, w
	c := &core{cmd: cmd, stop: cancel, done: make(chan struct{})}
	if err := cmd.Start(); err != nil {
		cancel()
		r.Close()
		w.Close()
		return fmt.Errorf("ядро не запускается: %w", err)
	}
	w.Close()
	verb := s.conf.on("LOG_VERBOSE")
	go func() {
		sc := bufio.NewScanner(r)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			l := ansi.ReplaceAllString(sc.Text(), "")
			if !strings.HasPrefix(l, "INFO") && !strings.HasPrefix(l, "DEBUG") && !strings.HasPrefix(l, "TRACE") {
				c.mu.Lock()
				if c.tail = append(c.tail, l); len(c.tail) > 30 {
					c.tail = c.tail[1:]
				}
				if strings.HasPrefix(l, "ERROR") {
					c.errs++
				}
				c.mu.Unlock()
			}
			if verb {
				logf("INFO", "ядро: %s", cut(l, 300))
			}
		}
		io.Copy(io.Discard, r)
		r.Close()
	}()
	go func() { cmd.Wait(); close(c.done) }()
	s.c = c
	corePid.Store(int64(cmd.Process.Pid))
	// готово, когда ядро открыло tun: у постоянного устройства появляется несущая
	for i := 0; i < 200; i++ {
		if !c.alive() {
			time.Sleep(50 * time.Millisecond)
			return fmt.Errorf("ядро не запустилось: %s", cut(strings.TrimPrefix(c.last(), "FATAL"), 220))
		}
		if b, _ := os.ReadFile("/sys/class/net/" + tunIf + "/carrier"); strings.TrimSpace(string(b)) == "1" {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("ядро не открыло туннель за 10 с")
}

func (c *core) killIf() {
	if c != nil {
		c.kill()
	}
}

// probe — ходит ли трафик через туннель; возвращает задержку одного запроса
func probe(timeout time.Duration) (int, error) {
	d := dialer(0, tunIf)
	res := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return d.DialContext(ctx, "udp4", tunDNS4+":53")
	}}
	dd := *d
	dd.Resolver = res
	tr := &http.Transport{Proxy: nil, DialContext: func(ctx context.Context, _, a string) (net.Conn, error) { return dd.DialContext(ctx, "tcp4", a) }}
	defer tr.CloseIdleConnections()
	hc := &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(u string) (int, error) {
		r, err := hc.Get(u)
		if err != nil {
			return 0, err
		}
		io.Copy(io.Discard, r.Body)
		r.Body.Close()
		if r.StatusCode != 204 {
			return 0, fmt.Errorf("HTTP %d вместо 204", r.StatusCode)
		}
		// второй запрос по тому же соединению — чистая задержка, без рукопожатия
		t := time.Now()
		if r, e := hc.Get(u); e == nil {
			io.Copy(io.Discard, r.Body)
			r.Body.Close()
		}
		return max(1, int(time.Since(t).Milliseconds())), nil
	}
	// два адреса сразу: один закрыт на сервере или лежит — хватит другого
	type answer struct {
		ms  int
		err error
	}
	urls := []string{testURL, "http://cp.cloudflare.com/generate_204"}
	ch := make(chan answer, len(urls))
	for _, u := range urls {
		go func() { ms, err := get(u); ch <- answer{ms, err} }()
	}
	var err error
	for range urls {
		r := <-ch
		if r.err == nil {
			return r.ms, nil
		}
		err = r.err
	}
	return 0, err
}

// directOK — есть ли интернет мимо туннеля: без него искать запасной сервер бессмысленно
func directOK() bool {
	ch := make(chan bool, 3)
	for _, a := range []string{"77.88.8.8:53", "1.1.1.1:443", "8.8.8.8:443"} {
		go func() {
			c, err := dialer(coreMark, "").Dial("tcp4", a)
			if err == nil {
				c.Close()
			}
			ch <- err == nil
		}()
	}
	for i := 0; i < 3; i++ {
		if <-ch {
			return true
		}
	}
	return false
}

func why(c *core, err error) string {
	l := ""
	if c != nil {
		l = strings.ToLower(c.last())
	}
	switch {
	case strings.Contains(l, "reality verification failed"):
		return "Сервер не узнал ключ REALITY — ссылка устарела или подменяется соединение"
	case strings.Contains(l, "authentication") || strings.Contains(l, "unauthorized") || strings.Contains(l, "bad user") || strings.Contains(l, "invalid user"):
		return "Сервер не принял пароль или ключ"
	case strings.Contains(l, "connection refused"):
		return "Сервер отклоняет соединение: он выключен или порт закрыт"
	case strings.Contains(l, "certificate"):
		return "Сертификат сервера не прошёл проверку"
	case strings.Contains(l, "no such host") || strings.Contains(l, "nxdomain") || strings.Contains(l, "empty result"):
		return "Не найден адрес сервера"
	case strings.Contains(l, "handshake") || strings.Contains(l, "reset by peer"):
		return "Соединение с сервером обрывается — похоже на фильтр оператора"
	}
	return "Сервер не отвечает"
}

func (s *super) applyRules() error {
	initial := s.want == nil
	s.want = map[string][]string{}
	var first error
	ops := routeOps{ipcmd, ipOut, rulesClear}
	for _, f := range families() {
		want := ruleSet(s.conf, f == "-6")
		s.want[f] = want
		if err := ops.installFamily(f, want); err != nil && first == nil {
			first = err
		}
	}
	phone := s.conf.on("MYVPN_PHONE")
	if initial || s.phoneRules != phone || !fwOK(phone) {
		fwInstall(phone)
		s.phoneRules = phone
	}
	if first != nil {
		return first
	}
	if !s.rulesOK() {
		return fmt.Errorf("не удалось подтвердить правила VPN")
	}
	return nil
}

func (s *super) rulesOK() bool {
	for _, f := range families() {
		if len(s.want[f]) == 0 || !matchesRules(ipOut(f+" rule show"), s.want[f], false) || !routesOK(f, ipOut) {
			return false
		}
	}
	return fwOK(s.conf.on("MYVPN_PHONE"))
}

// load — выбранный сервер и настройки с диска
func (s *super) load() error {
	s.conf = loadConf()
	verbose = s.conf.on("LOG_VERBOSE")
	st, err := loadStore()
	if err != nil {
		return err
	}
	x := st.find(st.Selected)
	if x == nil {
		return fmt.Errorf("нет серверов: добавьте ссылку или подписку")
	}
	if x.Err != "" {
		return fmt.Errorf("%s", x.Err)
	}
	s.srv = *x
	return nil
}

// netEvents — события сети; Android меняет адрес и правила несколькими шагами, поэтому ждём, пока стихнут
func (s *super) netEvents() {
	raw := make(chan struct{}, 1)
	go watchNet(raw)
	for range raw {
		for quiet := false; !quiet; {
			select {
			case <-raw:
			case <-time.After(300 * time.Millisecond):
				quiet = true
			}
		}
		select {
		case s.net <- struct{}{}:
		default:
		}
	}
}

// pause — обычная пауза между проверками, 5 с; смена сети её прерывает
func (s *super) pause() bool {
	if !loadConf().on("MYVPN_NETFAST") {
		return s.wait(5 * time.Second)
	}
	return s.waitFor(5*time.Second, s.net)
}

func (s *super) wait(d time.Duration) bool { return s.waitFor(d, nil) }

// waitFor — пауза, которую прерывает сигнал; true — пора всё пересмотреть
func (s *super) waitFor(d time.Duration, kick <-chan struct{}) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	var dead <-chan struct{}
	// Уже завершившееся ядро не должно отменять паузу после ошибки запуска.
	if s.c.aliveNow() {
		dead = s.c.done
	}
	select {
	case g := <-s.sig:
		if g != syscall.SIGHUP {
			s.stopped = true
		}
		return true
	case <-dead:
		return false
	case <-kick:
		return false
	case <-t.C:
		return false
	}
}

func counters() (rx, tx int64) {
	rd := func(n string) int64 {
		b, _ := os.ReadFile("/sys/class/net/" + tunIf + "/statistics/" + n)
		v, _ := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		return v
	}
	return rd("rx_bytes"), rd("tx_bytes")
}

func cmdRun() int {
	if p := supervisorPid(); p != 0 {
		return 0
	}
	runtime.LockOSThread() // Pdeathsig ядра привязан к потоку, который его запустил
	detachSelf()
	os.MkdirAll(dataDir, 0o700)
	writeFile(pathPid(), []byte(strconv.Itoa(os.Getpid())))
	for _, p := range findProc(func(a []string) bool { return len(a) > 3 && a[0] == coreBin() && a[1] == "run" }) {
		kill(p, syscall.SIGKILL)
	}
	s := &super{sig: make(chan os.Signal, 4), net: make(chan struct{}, 1)}
	signal.Notify(s.sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	signal.Ignore(syscall.SIGPIPE)
	if err := s.load(); err != nil {
		s.fail(err)
		return 1
	}
	go watchDead()
	go s.netEvents()
	for !s.stopped {
		s.session()
	}
	s.c.killIf()
	rulesRemove()
	tunDelete()
	writeFile(pathState(), []byte(`{"state":"off"}`))
	os.Remove(pathPid())
	return 0
}

func (s *super) fail(err error) {
	logf("ERROR", "%v", err)
	s.set("error", err.Error())
	rulesRemove()
	tunDelete()
	time.Sleep(1200 * time.Millisecond) // «up» успеет прочитать причину
	os.Remove(pathPid())
}

// session — работа с выбранным сервером до сигнала
func (s *super) session() {
	if err := s.load(); err != nil {
		logf("ERROR", "%v", err)
		s.set("error", err.Error())
		s.wait(time.Minute)
		return
	}
	main := s.srv
	s.st = State{}
	s.set("connecting", "")
	var backoff time.Duration = time.Second
	fails, restarts := 0, 0
	mainAt := time.Now()
	oks := 0
	fresh := true // ядро нужно (пере)запустить
	var rx, tx int64
	stuck, errs := 0, 0
	lastProbe := time.Now()
	for {
		if fresh || !s.c.aliveNow() {
			if !fresh {
				logf("WARNING", "ядро остановилось: %s", cut(s.c.last(), 200))
			}
			fresh = false
			if err := s.startCore(); err != nil {
				logf("ERROR", "%s: %v", s.srv.Name, err)
				s.set("error", err.Error())
				if s.wait(backoff) {
					return
				}
				backoff = min(backoff*2, 30*time.Second)
				fresh = true
				continue
			}
			s.set(s.st.State, s.st.Err) // новый порт счётчиков
			s.wan = wan()
			fails, stuck, errs = 0, 0, 0
			rx, tx = counters()
			if s.check(3 - restarts) {
				backoff, restarts = time.Second, 0
				lastProbe = time.Now()
			} else {
				fails = 1
			}
		}
		if fails > 0 {
			if s.pending() {
				return
			}
			if !directOK() {
				s.set("nonet", "Нет интернета")
				if s.pause() {
					return
				}
				if s.check(1) {
					fails = 0
				} else if w := wan(); w != s.wan {
					fresh = true
				}
				continue
			}
			reason := why(s.c, nil)
			if fails == 1 && restarts == 0 {
				logf("WARNING", "«%s»: %s", s.srv.Name, reason)
			}
			s.set("noreply", reason)
			if restarts == 0 {
				restarts++
				fresh = true
				continue
			}
			// Переключатель меняется без перезапуска туннеля.
			if s.fallbackEnabled() && s.spare(main) {
				restarts, fresh = 0, true
				mainAt = time.Now()
				oks = 0
				continue
			}
			if s.wait(backoff) {
				return
			}
			backoff = min(backoff*2, 30*time.Second)
			fails++
			if s.check(2) {
				fails, restarts, backoff = 0, 0, time.Second
				lastProbe = time.Now()
			} else if fails%4 == 0 {
				fresh = true
			}
			continue
		}
		if s.pause() {
			return
		}
		if !s.c.aliveNow() {
			continue
		}
		if !s.rulesOK() {
			logf("WARNING", "правила маршрутов сняты снаружи — ставлю заново")
			s.set("connecting", "")
			if err := s.applyRules(); err != nil {
				s.set("error", err.Error())
				if s.wait(backoff) {
					return
				}
				backoff = min(backoff*2, 30*time.Second)
				fresh = true
				continue
			}
			if !s.check(1) {
				fails = 1
				continue
			}
		}
		if w := wan(); w != "" && w != s.wan {
			// другая сеть: старые соединения ядра мертвы — новое ядро, туннель на месте
			logf("INFO", "сеть сменилась: %s -> %s", s.wan, w)
			fresh = true
			continue
		}
		r, t := counters()
		if t > tx+200 && r == rx {
			stuck++
		} else {
			stuck = 0
		}
		rx, tx = r, t
		// отправляем, а в ответ тишина 10 с, или ядро пишет ошибки соединений — проверяем; без повода — раз в 3 мин, чтобы не будить модем
		if e := s.c.takeErrs(); e > 0 {
			errs += e
		} else {
			errs = 0
		}
		if stuck >= 2 || errs >= 3 && time.Since(lastProbe) > 9*time.Second || time.Since(lastProbe) > 3*time.Minute {
			stuck, errs = 0, 0
			lastProbe = time.Now()
			if !s.check(2) {
				fails, restarts = 1, 0
				continue
			}
		}
		// на запасном: раз в 3 мин смотрим, ожил ли свой
		if s.st.Fallback && time.Since(mainAt) > 3*time.Minute {
			mainAt = time.Now()
			own := main
			own.Spare = nil // ожили ли именно основные
			if m, err := pingAll([]Server{own}, 6*time.Second); err == nil && m[main.ID] > 0 {
				oks++
			} else {
				oks = 0
			}
			if oks >= 2 {
				logf("WARNING", "«%s» снова отвечает — возвращаюсь на него", main.Name)
				s.srv = main
				s.st.Fallback, s.st.Main = false, ""
				fresh, oks = true, 0
			}
		}
	}
}

func (c *core) aliveNow() bool { return c != nil && c.alive() }

// pending — пришёл ли сигнал, пока мы были заняты
func (s *super) pending() bool {
	select {
	case g := <-s.sig:
		if g != syscall.SIGHUP {
			s.stopped = true
		}
		return true
	default:
		return false
	}
}

func (s *super) check(n int) bool {
	for i := 0; i < n; i++ {
		if ms, err := probe(time.Duration(4+i*2) * time.Second); err == nil {
			if !s.rulesOK() {
				if err := s.applyRules(); err != nil {
					s.set("error", err.Error())
					return false
				}
			}
			s.st.Latency = ms
			s.set("up", "")
			return true
		} else if verbose {
			logf("INFO", "проверка туннеля: %v", err)
		}
		if !s.c.aliveNow() || len(s.sig) > 0 {
			break
		}
	}
	s.st.Latency = 0
	return false
}

func (s *super) fallbackEnabled() bool {
	return len(s.sig) == 0 && loadConf().on("MYVPN_FALLBACK")
}

// spare — запасной сервер: самый быстрый из отвечающих, сначала из той же подписки
func (s *super) spare(main Server) bool {
	if x, ok := spareOf(main); ok && !s.st.Fallback {
		// у профиля есть свои запасные — сначала они
		if m, err := pingAll([]Server{x}, 5*time.Second); err == nil && m[x.ID] > 0 && s.fallbackEnabled() {
			x.Name += " (запасные)"
			s.srv, s.st.Fallback, s.st.Main = x, true, main.Name
			logf("WARNING", "«%s»: основные серверы не отвечают — беру запасные этого профиля", main.Name)
			s.set("connecting", "")
			return true
		}
	}
	st, err := loadStore()
	if err != nil {
		return false
	}
	var same, other []Server
	for _, x := range st.Servers {
		if x.ID == s.srv.ID || x.Err != "" {
			continue
		}
		if x.Sub == main.Sub {
			same = append(same, x)
		} else {
			other = append(other, x)
		}
	}
	for _, list := range [][]Server{same, other} {
		if len(list) > 40 {
			list = list[:40]
		}
		if len(list) == 0 || len(s.sig) > 0 {
			continue
		}
		res, err := pingAll(list, 5*time.Second)
		if err != nil {
			logf("WARNING", "замер запасных: %v", err)
			continue
		}
		best := -1
		for i, x := range list {
			if ms := res[x.ID]; ms > 0 && (best < 0 || ms < res[list[best].ID]) {
				best = i
			}
		}
		if best >= 0 {
			// Замер может занять десятки секунд. За это время настройку могли выключить.
			if !s.fallbackEnabled() {
				return false
			}
			s.srv = list[best]
			s.st.Fallback = s.srv.ID != main.ID
			s.st.Main = ""
			if s.st.Fallback {
				s.st.Main = main.Name
			}
			logf("WARNING", "«%s» не отвечает — беру запасной «%s»", main.Name, s.srv.Name)
			s.set("connecting", "")
			return true
		}
	}
	return false
}
