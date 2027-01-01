package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFakeIPConfig(t *testing.T) {
	useTestStore(t)
	s := Server{Out: obj{"type": "socks", "server": "192.0.2.1", "server_port": 1080}}
	on := func(kv ...string) bool {
		c := loadConf()
		for i := 0; i < len(kv); i += 2 {
			c[kv[i]] = kv[i+1]
		}
		mc := mainConfig(s, c, "77.88.8.8:53", false)
		apiAdd(mc) // как при запуске: таблица адресов не должна пропасть из настроек
		b, _ := json.Marshal(mc)
		cfg := strings.Contains(string(b), `"type":"fakeip"`) && strings.Contains(string(b), "store_fakeip")
		if cfg != strings.Contains(strings.Join(ruleSet(c, false), "\n"), "to "+fakeNet+" ") && c.on("MYVPN_PHONE") {
			t.Fatalf("%v: правило маршрута и конфиг ядра расходятся", kv)
		}
		return cfg
	}
	if !on() || !on("MYVPN_PHONE", "0", "MYVPN_APPS_MODE", "only") {
		t.Fatal("fake-IP должен быть включён")
	}
	for _, kv := range [][]string{{"MYVPN_FAKEIP", "0"}, {"MYVPN_RU", "1"}, {"MYVPN_DNS", "https://dns.adguard-dns.com/dns-query"}, {"MYVPN_APPS_MODE", "only"}} {
		if on(kv...) {
			t.Fatalf("%v: fake-IP должен быть выключен", kv)
		}
	}
}
