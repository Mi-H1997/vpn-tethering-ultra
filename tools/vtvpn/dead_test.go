package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDeadSuspects(t *testing.T) {
	s := func(n byte, retr, unacked, probes int, ack time.Duration) tcpSock {
		x := tcpSock{retr: retr, unacked: unacked, probes: probes, ack: ack}
		x.id[0] = n
		return x
	}
	const sec = time.Second
	w := &deadWatch{}
	now := 1000 * sec
	run := func(after, awake time.Duration, list ...tcpSock) int {
		now += after
		return len(w.suspects(list, now, awake))
	}
	if n := run(0, 2*sec, s(1, 0, 0, 0, 300*sec)); n != 0 {
		t.Fatal("просто молчит — не мёртвое")
	}
	if n := run(2*sec, 2*sec, s(1, 2, 1, 0, 302*sec)); n != 1 {
		t.Fatal("после простоя два повтора без ответа — мёртвое")
	}
	if n := run(2*sec, 2*sec, s(1, 0, 0, 0, 100*time.Millisecond)); n != 0 {
		t.Fatal("ответило — живое")
	}
	if n := run(2*sec, 2*sec, s(1, 3, 1, 0, 3*sec)); n != 0 {
		t.Fatal("работало и пропал сигнал на 3 с — не трогать")
	}
	if n := run(18*sec, 18*sec, s(1, 5, 1, 0, 21*sec)); n != 1 {
		t.Fatal("работало и стоит 21 с")
	}
	// телефон спал 10 минут: счётчик Linux за это время не вырос
	w = &deadWatch{}
	run(0, 2*sec, s(2, 0, 0, 0, sec))
	if n := run(600*sec, 2*sec, s(2, 2, 1, 0, 3*sec)); n != 1 {
		t.Fatal("сон не посчитан как простой")
	}
	if n := run(2*sec, 2*sec, s(2, 0, 0, 2, 200*sec)); n != 1 {
		t.Fatal("две проверки живости без ответа")
	}
}

func TestKeepAlive(t *testing.T) {
	o := outbounds(Server{Out: obj{"type": "vless"}}, "proxy", "p-", "")[0]
	if o["tcp_keep_alive"] != "2m" {
		t.Fatal(o)
	}
	o = outbounds(Server{Out: obj{"type": "hysteria2"}}, "proxy", "p-", "")[0]
	if _, ok := o["tcp_keep_alive"]; ok {
		t.Fatal(o)
	}
}

func TestKeepChoice(t *testing.T) {
	all := Conf{"MYVPN_KEEP": "1", "MYVPN_WAKE": "1"}
	for _, x := range []struct {
		c            Conf
		screen, wake bool
		want         keep
	}{
		{all, true, true, keepWake}, {all, true, false, keepLive}, {all, false, false, keepRest},
		{Conf{"MYVPN_KEEP": "1"}, true, true, keepLive}, {Conf{"MYVPN_WAKE": "1"}, true, false, keepRest}, {Conf{}, true, true, keepRest},
	} {
		if got := wantKeep(x.c, x.screen, x.wake); got != x.want {
			t.Fatal(x, got)
		}
	}
	w := &deadWatch{}
	a := tcpSock{inode: 7}
	if len(w.retune([]tcpSock{a}, keepRest)) != 0 || w.retune([]tcpSock{a}, keepLive)[7] != keepLive || len(w.retune([]tcpSock{a}, keepLive)) != 0 || w.retune([]tcpSock{a}, keepRest)[7] != keepRest {
		t.Fatal("частота меняется один раз на соединение")
	}
}

func TestParseScreen(t *testing.T) {
	for l, want := range map[string][2]bool{
		"I/screen_toggled(  738): 1":                  {true, true},
		"I/screen_toggled(  738): 0":                  {false, true},
		"I/screen_toggled(  738): 2":                  {false, false},
		"I/power_screen_state(  738): [1,0,0,0,2201]": {true, true},
		"I/power_screen_state(  738): [0,2,0,0,5821]": {false, true},
		"--------- beginning of events":               {false, false},
		"I/power_screen_broadcast_send(  738): 1":     {false, false},
	} {
		if on, ok := parseScreen(l); on != want[0] || ok != want[1] {
			t.Fatal(l, on, ok)
		}
	}
}

func TestTelegramRoutes(t *testing.T) {
	t.Setenv("VTVPN_MOD", "../../module")
	has := func(c Conf) bool {
		return strings.Contains(strings.Join(ruleSet(c, false), "\n"), "to 149.154.160.0/20 lookup")
	}
	if has(Conf{"MYVPN_TG": "0", "MYVPN_PHONE": "0"}) || !has(Conf{"MYVPN_TG": "1", "MYVPN_PHONE": "0"}) || !has(Conf{"MYVPN_TG": "1", "MYVPN_PHONE": "1", "MYVPN_APPS_MODE": "only"}) {
		t.Fatal("правило Telegram")
	}
	b, _ := json.Marshal(mainConfig(Server{Out: obj{"type": "vless"}}, Conf{"MYVPN_TG": "1", "MYVPN_RU": "1"}, "1.1.1.1", true))
	s := string(b)
	if i, j := strings.Index(s, "149.154.160.0/20"), strings.Index(s, `".su"`); i < 0 || strings.Index(s[i:], `"proxy"`) < 0 || j < 0 {
		t.Fatal("нет правила Telegram в ядре")
	}
}
