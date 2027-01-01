package main

// Счётчики трафика — у ядра (clash API на 127.0.0.1): стек tun у sing-box проводит каждый TCP-пакет через устройство
// дважды, и счётчики tun77 показывают сумму загрузки и отдачи. Порт случайный, с паролем; остальным приложениям
// телефона он отвечает как закрытый (fwAPI), чтобы по нему не узнавали о VPN.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// apiAdd — включить API в настройках ядра; возвращает «порт пароль»
func apiAdd(cfg obj) string {
	port, secret := freePort(), randHex(16)
	x, _ := cfg["experimental"].(obj) // там же — таблица fake-IP, её не затираем
	if x == nil {
		x = obj{}
		cfg["experimental"] = x
	}
	x["clash_api"] = obj{"external_controller": fmt.Sprintf("127.0.0.1:%d", port), "secret": secret}
	fwAPI(port)
	return fmt.Sprintf("%d %s", port, secret)
}

// totals — байт загружено и отдано с запуска ядра
func totals(api string) (rx, tx int64) {
	port, secret, ok := strings.Cut(api, " ")
	if !ok {
		return 0, 0
	}
	r, _ := http.NewRequest("GET", "http://127.0.0.1:"+port+"/connections", nil)
	r.Header.Set("Authorization", "Bearer "+secret)
	c := http.Client{Timeout: 700 * time.Millisecond, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	a, err := c.Do(r)
	if err != nil {
		return 0, 0
	}
	defer a.Body.Close()
	var t struct {
		Down int64 `json:"downloadTotal"`
		Up   int64 `json:"uploadTotal"`
	}
	json.NewDecoder(a.Body).Decode(&t)
	return t.Down, t.Up
}
