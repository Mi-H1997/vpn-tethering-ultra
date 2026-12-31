package main

// Проверки для tools/vtvpn. Запуск из каталога пакета:
// go test -run '^TestReview' -v
// Устройство, сеть и sing-box не требуются.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// При ошибке запуска процесс уже завершён. Ожидание перед
// следующей попыткой должно прерываться сигналом, а не тем же завершением.
func TestReviewFailedStartBackoff(t *testing.T) {
	done := make(chan struct{})
	close(done)
	s := &super{c: &core{done: done}}
	const delay = 100 * time.Millisecond
	start := time.Now()
	if s.wait(delay) {
		t.Fatal("неожиданный сигнал")
	}
	if elapsed := time.Since(start); elapsed < delay/2 {
		t.Fatalf("повтор через %v при заданной паузе %v", elapsed, delay)
	}
}

// Два профиля с одним начальным outbound могут использовать разные
// промежуточные узлы. Оба должны остаться в подписке после обновления.
func TestReviewDistinctDetours(t *testing.T) {
	chain := func(host string) Server {
		return one(t, fmt.Sprintf(`{"outbounds":[
            {"type":"shadowsocks","tag":"SS","method":"none","password":"x","detour":"tls"},
            {"type":"shadowtls","tag":"tls","server":"%s","server_port":443,"version":3,
             "password":"example","tls":{"enabled":true,"server_name":"example.org"}}
        ]}`, host))
	}
	a, b := chain("one.example.org"), chain("two.example.org")
	if len(a.Extra) != 1 || len(b.Extra) != 1 || hostOf(a) == hostOf(b) {
		t.Fatal("ожидались разные промежуточные узлы")
	}
	var store Store
	store.setSub("demo", []Server{a, b})
	if len(store.Servers) != 2 {
		t.Fatalf("сохранено %d из двух разных цепочек, ID до импорта %s и %s", len(store.Servers), a.ID, b.ID)
	}
}

func useTestStore(t *testing.T) {
	t.Helper()
	old := dataDir
	dataDir = filepath.Join(t.TempDir(), "vpn")
	t.Cleanup(func() { dataDir = old })
	t.Setenv("VPN_TETHER_CONF", filepath.Join(t.TempDir(), "test.conf"))
}

func TestReviewLegacySelection(t *testing.T) {
	useTestStore(t)
	old := Server{Out: obj{"type": "shadowsocks", "detour": "hop1"}, Sub: "demo"}
	old.ID = serverID(old)
	old.Extra = []obj{{"tag": "hop1", "type": "shadowtls", "server": "one.example.org"}}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(dataDir, "store.json"), Store{Servers: []Server{old}, Selected: old.ID}); err != nil {
		t.Fatal(err)
	}
	store, err := loadStore()
	if err != nil {
		t.Fatal(err)
	}
	if store.Selected == old.ID || store.find(store.Selected) == nil || store.Selected != serverID(old) {
		t.Fatalf("выбор потерян: %+v", store)
	}
}

func TestReviewFirstImport(t *testing.T) {
	useTestStore(t)
	// Ядра рядом с тестовым процессом нет. Это ошибка проверки, а не успех.
	if err := validate([]Server{one(t, "socks://user:pw@example.org:1080")}); err == nil {
		t.Fatal("нет ошибки запуска ядра")
	}
	if fi, err := os.Stat(dataDir); err != nil || !fi.IsDir() {
		t.Fatal("каталог не создан")
	}
	if files, _ := filepath.Glob(filepath.Join(dataDir, "check-*.json")); len(files) != 0 {
		t.Fatal("остался временный файл")
	}
}

func TestReviewLiveFallback(t *testing.T) {
	useTestStore(t)
	s := super{conf: loadConf(), sig: make(chan os.Signal, 1)}
	for _, v := range []string{"0", "1"} {
		if err := os.WriteFile(os.Getenv("VPN_TETHER_CONF"), []byte("MYVPN_FALLBACK="+v+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if s.fallbackEnabled() != (v == "1") {
			t.Fatal("устаревшее значение", v)
		}
	}
	s.sig <- syscall.SIGTERM
	if s.fallbackEnabled() {
		t.Fatal("переход после команды остановки")
	}
	if !s.wait(time.Minute) || !s.stopped {
		t.Fatal("остановка во время паузы")
	}
}

func TestReviewRuleContents(t *testing.T) {
	want := []string{"fwmark 0x400000/0x400000 goto 2899 pref 2800", "to 255.255.255.255/32 goto 2899 pref 2805", "iif lo uidrange 10501-10501 lookup 1977 pref 2808", "pref 2899 nop"}
	dump := "0: from all lookup local\n2800:\tfrom all fwmark 0x400000/0x400000 goto 2899\n2805: from all to 255.255.255.255 goto 2899\n2808: from all iif lo uidrange 10501-10501 lookup 1977\n2899: from all nop\n"
	if !matchesRules(dump, want, false) {
		t.Fatal("корректный набор не распознан")
	}
	for _, bad := range []string{strings.ReplaceAll(dump, "10501", "10502"), strings.ReplaceAll(dump, "1977", "1978"), dump + "2808: from all iif lo lookup 1977\n"} {
		if matchesRules(bad, want, false) {
			t.Error("принят другой набор", bad)
		}
	}
	if g := guards(want); len(g) != 1 || g[0] != "iif lo uidrange 10501-10501 prohibit pref 2888" {
		t.Fatal(g)
	}
}

func TestReviewHoldRoute(t *testing.T) {
	for _, fam := range []string{"-4", "-6"} {
		held := "unreachable default metric 9999"
		route := held
		failed := true
		removed := false
		run := func(cmd string) error {
			if strings.Contains(cmd, "route del") {
				removed = true
			}
			if failed {
				return errors.New("replace failed")
			}
			return nil
		}
		show := func(string) string { return route }
		if setRoute(fam, false, run, show) == nil || removed {
			t.Fatal("запрет снят при ошибке replace")
		}
		failed = false
		if setRoute(fam, false, run, show) == nil || removed {
			t.Fatal("запрет снят без подтверждения")
		}
		route += "\ndefault dev tun77 metric 1"
		if err := setRoute(fam, false, run, show); err != nil || !removed {
			t.Fatal("запрет не снят после восстановления", err)
		}
	}
}

func TestReviewInstallFailure(t *testing.T) {
	for _, fam := range []string{"-4", "-6"} {
		want := ruleSet(Conf{"MYVPN_PHONE": "1"}, fam == "-6")
		guard, failed := false, true
		var entries []string
		ops := routeOps{
			clear: func(_ string, keep bool) {
				if !keep || !guard {
					t.Fatal("сняты правила без защиты")
				}
				entries = nil
			},
			run: func(cmd string) error {
				if strings.Contains(cmd, "rule del pref 2888") {
					guard = false
					return nil
				}
				r, ok := strings.CutPrefix(cmd, fam+" rule add ")
				if !ok {
					return nil
				}
				if strings.Contains(r, "prohibit") {
					guard = true
					return nil
				}
				if failed && strings.HasSuffix(r, "pref 2808") {
					return errors.New("ip rule failed")
				}
				if strings.HasPrefix(r, "pref 2899") {
					entries = append(entries, "2899: from all nop")
					return nil
				}
				m, pref, _ := strings.Cut(r, " pref ")
				entries = append(entries, pref+": from all "+m)
				return nil
			},
			show: func(cmd string) string {
				if strings.Contains(cmd, "route show") {
					return "default dev tun77 metric 1"
				}
				out := strings.Join(entries, "\n")
				if guard {
					out += "\n2888: from all iif lo prohibit"
				}
				return out
			},
		}
		if ops.installFamily(fam, want) == nil || !guard {
			t.Fatal("частичный набор принят или снят запрет")
		}
		failed = false
		if err := ops.installFamily(fam, want); err != nil || guard {
			t.Fatal("повторная установка", err)
		}
	}
}

func TestSharedUIDOnce(t *testing.T) {
	got := uniqInts([]int{10095, 10105, 10095, 10095, 10105})
	if len(got) != 2 || got[0] != 10095 || got[1] != 10105 {
		t.Fatalf("повтор uid дал бы одинаковые правила: %v", got)
	}
}
