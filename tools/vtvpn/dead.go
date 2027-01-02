package main

// Соединения с сервером после простоя. Приложение соединено не с сайтом, а с ядром VPN на самом телефоне; если оператор
// за время простоя забыл соединение ядра с сервером, приложение этого не видит: пишет в «живое» соединение и ждёт
// (Telegram — «Connecting…»). Linux сам сдался бы минут через 15.
//
//   - Сторож (всегда): мёртвые находим по счётчикам TCP, проверяем, что до того же сервера новое соединение открывается, и
//     закрываем только мёртвые — приложение переподключается сразу. Сеть пропала целиком — новое не откроется, не трогаем.
//   - MYVPN_KEEP: пока включён экран, молчащие соединения проверяются каждые 25 с — оператор не успевает их забыть.
//   - MYVPN_WAKE: экран включили — все молчавшие проверяются сразу, не дожидаясь, пока приложение наткнётся.

import (
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	deadTick  = 2 * time.Second
	deadIdle  = time.Minute      // столько молчало до этого — хватит двух повторов без ответа
	deadStall = 20 * time.Second // соединение работало и встало — ждём дольше: мог пропасть сигнал
	wakeFor   = 8 * time.Second  // столько после включения экрана проверяем часто
)

// keep — через сколько секунд молчания проверять соединение, как часто повторять и после скольких повторов Linux закроет его сам
type keep struct{ idle, every, count int }

var (
	keepRest = keep{120, 20, 9} // как в настройках ядра (config.go: keepAlive)
	keepLive = keep{25, 5, 12}
	keepWake = keep{1, 1, 30} // сигнал мог ещё не появиться — сам Linux пусть не закрывает
)

// tcpSock — соединение ядра с сервером, как его видит Linux
type tcpSock struct {
	id      [48]byte // inet_diag_sockid, по нему же и закрываем
	fam     byte
	inode   uint32
	dst     netip.AddrPort
	retr    int           // повторов подряд без ответа
	probes  int           // проверок живости без ответа
	unacked int           // отправлено и не подтверждено
	ack     time.Duration // с последнего подтверждения; время сна телефона Linux сюда не считает
}

// deadWatch помнит, когда каждое соединение последний раз отвечало, по часам, которые идут и во сне, и какая у него проверка
type deadWatch struct {
	ackAt map[[48]byte]time.Duration
	keeps map[[48]byte]keep
}

// suspects — соединения, которые похожи на мёртвые; now — время с загрузки, включая сон, awake — сколько телефон не спал с прошлого раза
func (w *deadWatch) suspects(list []tcpSock, now, awake time.Duration) []tcpSock {
	at := make(map[[48]byte]time.Duration, len(list))
	var out []tcpSock
	for _, s := range list {
		t, seen := w.ackAt[s.id]
		if !seen || s.ack < awake {
			t = now - s.ack // новый ответ; иначе верим прежней записи: во сне счётчик Linux стоял
		}
		at[s.id] = t
		quiet := now - t
		switch {
		case quiet >= deadIdle && (s.unacked > 0 && s.retr >= 2 || s.probes >= 2):
			out = append(out, s)
		case quiet >= deadStall && (s.unacked > 0 && s.retr >= 4 || s.probes >= 4):
			out = append(out, s)
		}
	}
	w.ackAt = at
	return out
}

// retune — у каких соединений пора сменить частоту проверки
func (w *deadWatch) retune(list []tcpSock, want keep) map[uint32]keep {
	ks := make(map[[48]byte]keep, len(list))
	todo := map[uint32]keep{}
	for _, s := range list {
		have, ok := w.keeps[s.id]
		if !ok {
			have = keepRest
		}
		if have != want {
			todo[s.inode] = want
		}
		ks[s.id] = want
	}
	w.keeps = ks
	return todo
}

// recheck — кому послать проверку прямо сейчас; где отправленное и так ждёт подтверждения, Linux повторяет сам
func (w *deadWatch) recheck(sus []tcpSock) map[uint32]keep {
	todo := map[uint32]keep{}
	for _, s := range sus {
		if s.unacked == 0 {
			todo[s.inode] = keepWake
			w.keeps[s.id] = keepWake // обычную частоту вернёт retune
		}
	}
	return todo
}

// wantKeep — частота проверки сейчас
func wantKeep(c Conf, screen, waking bool) keep {
	switch {
	case waking && c.on("MYVPN_WAKE"):
		return keepWake
	case screen && c.on("MYVPN_KEEP"):
		return keepLive
	}
	return keepRest
}

var corePid atomic.Int64 // текущее ядро: его сокеты и настраиваем

// liveConf — настройки, которые действуют без перезапуска ядра; файл перечитывается, только когда изменился
type liveConf struct {
	c    Conf
	at   time.Time
	size int64
}

func (l *liveConf) get() Conf {
	st, err := os.Stat(envOr("VPN_TETHER_CONF", "/data/adb/vpn_tether.conf"))
	if l.c == nil || err == nil && (st.ModTime() != l.at || st.Size() != l.size) {
		l.c = loadConf()
		if err == nil {
			l.at, l.size = st.ModTime(), st.Size()
		}
	}
	return l.c
}

// watchDead — пока работает супервизор
func watchDead() {
	w := &deadWatch{}
	var lc liveConf
	screenCh := make(chan bool, 4)
	screen, started := true, false // пока не знаем — считаем, что включён
	var wakeTill time.Time
	warned, tuneWarned := false, false
	last := time.Now() // эти часы во сне стоят, как и счётчики Linux
	look := func() (list, sus []tcpSock, err error) {
		if list, err = coreSocks(); err != nil {
			return nil, nil, err
		}
		t := time.Now()
		sus = w.suspects(list, bootTime(), t.Sub(last)+100*time.Millisecond)
		last = t
		return list, sus, nil
	}
	for {
		tick := deadTick
		if time.Now().Before(wakeTill) {
			tick = time.Second
		}
		t := time.NewTimer(tick)
		select {
		case on := <-screenCh:
			if on && !screen {
				wakeTill = time.Now().Add(wakeFor)
			}
			screen = on
		case <-t.C:
		}
		t.Stop()
		c := lc.get()
		if !started && (c.on("MYVPN_KEEP") || c.on("MYVPN_WAKE")) {
			started = true
			go watchScreen(screenCh)
		}
		list, sus, err := look()
		if err != nil {
			if !warned {
				logf("WARNING", "не вижу соединений ядра, мёртвые после простоя не закрываются: %v", err)
				warned = true
			}
			continue
		}
		if todo := w.retune(list, wantKeep(c, screen, time.Now().Before(wakeTill))); len(todo) > 0 {
			if err := tuneSocks(int(corePid.Load()), todo); err != nil && !tuneWarned {
				notef("частую проверку соединений это устройство не даёт настроить (%v) — остаётся раз в 2 минуты", err)
				tuneWarned = true
			}
		}
		if len(sus) == 0 {
			continue
		}
		ok := reachable(sus)
		if len(ok) == 0 {
			continue
		}
		// связь могла только что вернуться: живые просто ещё не успели ответить. Молчащим шлём новую проверку и ждём ответа
		asked := w.recheck(sus)
		tuned := len(asked) == 0 || tuneSocks(int(corePid.Load()), asked) == nil
		time.Sleep(1500 * time.Millisecond)
		if _, sus, err = look(); err != nil {
			continue
		}
		if !tuned { // новую проверку послать нельзя — такие Linux закроет сам, когда выйдут повторы
			sus = slices.DeleteFunc(sus, func(s tcpSock) bool { return s.unacked == 0 })
		}
		n, longest := 0, time.Duration(0)
		for _, s := range sus {
			if !ok[s.dst] {
				continue
			}
			if err := destroySock(s); err != nil {
				if !warned {
					logf("WARNING", "мёртвое соединение не закрывается: %v", err)
					warned = true
				}
				continue
			}
			n++
			longest = max(longest, bootTime()-w.ackAt[s.id])
		}
		if n > 0 {
			why := ""
			if time.Now().Before(wakeTill) {
				why = " после включения экрана"
			}
			notef("закрыто мёртвых соединений%s: %d (сервер доступен, а они молчали до %d с) — приложения переподключатся", why, n, int(longest.Seconds()))
		}
	}
}

// parseScreen — строка журнала событий: screen_toggled 1|0 (2 — заблокирован, экран не меняется) или power_screen_state [1|0,…]
func parseScreen(l string) (on, ok bool) {
	_, v, found := strings.Cut(l, "): ")
	if !found || !strings.Contains(l, "screen_toggled") && !strings.Contains(l, "power_screen_state") {
		return false, false
	}
	v, _, _ = strings.Cut(strings.Trim(strings.TrimSpace(v), "[]"), ",")
	return v == "1", v == "1" || v == "0"
}

// reachable — до каких серверов открывается новое соединение
func reachable(list []tcpSock) map[netip.AddrPort]bool {
	var mu sync.Mutex
	var wg sync.WaitGroup
	ok, asked := map[netip.AddrPort]bool{}, map[netip.AddrPort]bool{}
	for _, s := range list {
		if asked[s.dst] || len(asked) >= 8 {
			continue
		}
		asked[s.dst] = true
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := dialer(coreMark, "")
			d.Timeout = 3 * time.Second
			if c, err := d.Dial("tcp", s.dst.String()); err == nil {
				c.Close()
				mu.Lock()
				ok[s.dst] = true
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return ok
}
