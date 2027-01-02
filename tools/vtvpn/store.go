package main

// Хранилище серверов и подписок: /data/adb/vpn_tether_vpn/store.json (0600, переживает обновления модуля).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Sub struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Renamed bool   `json:"renamed,omitempty"` // имя дал пользователь — обновление его не трогает
	Updated int64  `json:"updated,omitempty"`
	Tried   int64  `json:"tried,omitempty"`
	Err     string `json:"err,omitempty"`
	Used    int64  `json:"used,omitempty"`
	Total   int64  `json:"total,omitempty"`
	Expire  int64  `json:"expire,omitempty"`
}

type Store struct {
	Subs     []Sub    `json:"subs"`
	Servers  []Server `json:"servers"`
	Selected string   `json:"selected"`
}

var dataDir = envOr("VTVPN_DIR", "/data/adb/vpn_tether_vpn")

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func loadStore() (*Store, error) {
	s := &Store{}
	b, err := os.ReadFile(filepath.Join(dataDir, "store.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, errors.New("файл серверов повреждён: " + err.Error())
	}
	// Старые цепочки получали ID без Extra. Переносим вместе с выбором,
	// на диск изменения попадут при следующей записи под блокировкой.
	for i := range s.Servers {
		x := &s.Servers[i]
		if len(x.Extra) == 0 {
			continue
		}
		old := x.ID
		x.ID = serverID(*x)
		if s.Selected == old {
			s.Selected = x.ID
		}
	}
	return s, nil
}

// withStore — чтение, правка и запись под блокировкой: приложение и супервизор меняют файл одновременно
func withStore(f func(*Store) error) error {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	unlock, err := lockFile(filepath.Join(dataDir, "lock"))
	if err != nil {
		return err
	}
	defer unlock()
	s, err := loadStore()
	if err != nil {
		return err
	}
	if err := f(s); err != nil {
		return err
	}
	if s.find(s.Selected) == nil {
		s.Selected = ""
		for _, x := range s.Servers {
			if x.Err == "" {
				s.Selected = x.ID
				break
			}
		}
	}
	return writeJSON(filepath.Join(dataDir, "store.json"), s)
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeFile(path, b)
}

func writeFile(path string, b []byte) error {
	t := path + ".tmp"
	if err := os.WriteFile(t, b, 0o600); err != nil {
		return err
	}
	return os.Rename(t, path)
}

func (s *Store) find(id string) *Server {
	for i := range s.Servers {
		if s.Servers[i].ID == id {
			return &s.Servers[i]
		}
	}
	return nil
}

func (s *Store) sub(id string) *Sub {
	for i := range s.Subs {
		if s.Subs[i].ID == id {
			return &s.Subs[i]
		}
	}
	return nil
}

func subID(url string) string {
	h := sha256.Sum256([]byte(url))
	return "s" + hex.EncodeToString(h[:4])
}

func (s *Store) addServer(x Server) bool {
	if s.find(x.ID) != nil {
		return false
	}
	s.Servers = append(s.Servers, x)
	return true
}

// setSub — серверы подписки заменяются целиком; у оставшихся прежний замер, выбранный находится по ID, потом по имени
func (s *Store) setSub(id string, list []Server) {
	old := map[string]Server{}
	selName := ""
	keep := s.Servers[:0:0]
	at := -1
	for _, x := range s.Servers {
		if x.Sub == id {
			if at < 0 {
				at = len(keep)
			}
			old[x.ID] = x
			if x.ID == s.Selected {
				selName = x.Name
			}
			continue
		}
		keep = append(keep, x)
	}
	if at < 0 {
		at = len(keep)
	}
	var fresh []Server
	seen := map[string]bool{}
	for _, x := range list {
		x.Sub = id
		x.ID = serverID(x)
		if seen[x.ID] {
			continue
		}
		seen[x.ID] = true
		x.Ping = old[x.ID].Ping
		fresh = append(fresh, x)
	}
	s.Servers = append(append(append([]Server{}, keep[:at]...), fresh...), keep[at:]...)
	if selName != "" && !seen[s.Selected] {
		for _, x := range fresh {
			if x.Name == selName {
				s.Selected = x.ID
				break
			}
		}
	}
}

func (s *Store) removeServers(match func(Server) bool) int {
	n := 0
	keep := s.Servers[:0:0]
	for _, x := range s.Servers {
		if match(x) {
			n++
			continue
		}
		keep = append(keep, x)
	}
	s.Servers = keep
	return n
}

// ---- настройки модуля: vpn_tether.conf. Умолчания — те же, что в service.sh (USER CONFIG)

type Conf map[string]string

func loadConf() Conf {
	c := Conf{"MYVPN_ENABLE": "0", "MYVPN_PHONE": "1", "MYVPN_APPS_MODE": "excl", "MYVPN_APPS": "", "MYVPN_RU": "0", "MYVPN_FAKEIP": "1", "MYVPN_ADBLOCK": "1",
		"MYVPN_KEEP": "1", "MYVPN_WAKE": "1", "MYVPN_NETFAST": "1", "MYVPN_TG": "0", "MYVPN_DNS": "https://1.1.1.1/dns-query",
		"MYVPN_FRAGMENT": "0", "MYVPN_FALLBACK": "1", "MYVPN_SUB_HOURS": "12", "LOG_VERBOSE": "0", "DNS_BOOTSTRAP": "77.88.8.8:53 1.1.1.1:53 8.8.8.8:53"}
	b, err := os.ReadFile(envOr("VPN_TETHER_CONF", "/data/adb/vpn_tether.conf"))
	if err != nil {
		return c
	}
	for _, l := range strings.Split(string(b), "\n") {
		l, _, _ = strings.Cut(l, "#")
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		if _, known := c[k]; known {
			c[k] = v
		}
	}
	return c
}

func (c Conf) on(k string) bool { return c[k] == "1" }

func now() int64 { return time.Now().Unix() }
