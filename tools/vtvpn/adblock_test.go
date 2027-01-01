package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdblockConfig(t *testing.T) {
	mod := t.TempDir()
	t.Setenv("VTVPN_MOD", mod)
	s := Server{Out: obj{"type": "direct"}}
	text := func(c Conf) string { b, _ := json.Marshal(mainConfig(s, c, "77.88.8.8:53", false)); return string(b) }
	on := Conf{"MYVPN_ADBLOCK": "1", "MYVPN_FAKEIP": "1", "MYVPN_PHONE": "1"}
	if strings.Contains(text(on), "ads") {
		t.Fatal("списка нет — ядро с ним не запустилось бы")
	}
	os.MkdirAll(filepath.Join(mod, "dns"), 0755)
	os.WriteFile(filepath.Join(mod, "dns", "ads.srs"), []byte("x"), 0644)
	if got := text(on); !strings.Contains(got, `"NXDOMAIN"`) || !strings.Contains(got, `"reject"`) || !strings.Contains(got, `"sniff"`) {
		t.Fatal(got)
	}
	if got := text(Conf{"MYVPN_ADBLOCK": "0", "MYVPN_FAKEIP": "1"}); strings.Contains(got, "ads") || strings.Contains(got, "sniff") {
		t.Fatal(got)
	}
	// вместе с «Российские сайты напрямую»: реклама раньше .ru, имя достаём один раз
	got := text(Conf{"MYVPN_ADBLOCK": "1", "MYVPN_RU": "1"})
	if strings.Count(got, `"sniff"`) != 1 || strings.Index(got, `"NXDOMAIN"`) > strings.Index(got, `".ru"`) {
		t.Fatal(got)
	}
}
