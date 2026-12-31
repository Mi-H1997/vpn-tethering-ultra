package main

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

// tcp4 — пакет IPv4/TCP без контрольных сумм
func tcp4(src, dst [4]byte, sp, dp uint16, flags byte, seq, ack uint32, data string) []byte {
	b := make([]byte, 40+len(data))
	b[0], b[8], b[9] = 0x45, 64, 6
	binary.BigEndian.PutUint16(b[2:], uint16(len(b)))
	copy(b[12:], src[:])
	copy(b[16:], dst[:])
	binary.BigEndian.PutUint16(b[20:], sp)
	binary.BigEndian.PutUint16(b[22:], dp)
	binary.BigEndian.PutUint32(b[24:], seq)
	binary.BigEndian.PutUint32(b[28:], ack)
	b[32], b[33] = 5<<4, flags
	copy(b[40:], data)
	return b
}

func TestJudge(t *testing.T) {
	pc, tun, srv := [4]byte{10, 248, 49, 2}, [4]byte{172, 31, 77, 1}, [4]byte{77, 88, 55, 242}
	run := func(upLost, downLost, answer bool) string {
		c := &capturer{t0: time.Now(), order: map[string]int{"rndis0": 0, "tun77": 1}, groups: map[string]*capGroup{}, total: map[string]int{}, cl: map[string]bool{"rndis0": true}}
		up := func(f byte, seq, ack uint32, d string, lost bool) {
			c.packet("rndis0", tcp4(pc, srv, 40000, 443, f, seq, ack, d))
			if !lost {
				c.packet("tun77", tcp4(tun, srv, 40000, 443, f, seq, ack, d))
			}
		}
		down := func(f byte, seq, ack uint32, d string, lost bool) {
			c.packet("tun77", tcp4(srv, tun, 443, 40000, f, seq, ack, d))
			if !lost {
				c.packet("rndis0", tcp4(srv, pc, 443, 40000, f, seq, ack, d))
			}
		}
		up(2, 100, 0, "", false)
		down(18, 4294967290, 101, "", false) // номер переходит через 0
		up(16, 101, 4294967291, "", false)
		up(24, 101, 4294967291, "запрос", upLost)
		if !upLost {
			down(16, 4294967291, 113, "", false)
		}
		if answer {
			down(24, 4294967291, 113, "ответ длиннее", downLost)
			if !downLost {
				up(16, 113, 20, "", false)
			}
		}
		if len(c.groups) != 1 {
			t.Fatalf("соединений %d, а не 1", len(c.groups))
		}
		for _, g := range c.groups {
			v, _ := c.judge(g, 5*time.Second)
			return v
		}
		return ""
	}
	for _, x := range []struct {
		up, down, answer bool
		want             string
	}{
		{true, false, false, "данные клиента вошли в rndis0, но не вышли в tun77"},
		{false, true, true, "ответ пришёл в tun77, но не вышел в rndis0"},
		{false, false, false, "запрос принят и подтверждён, ответа нет"},
	} {
		if v := run(x.up, x.down, x.answer); !strings.Contains(v, x.want) {
			t.Errorf("%+v: %q", x, v)
		}
	}
	// zapret: поддельный SYN-ACK клиента раньше его SYN — клиент всё равно не сервер
	c := &capturer{t0: time.Now(), order: map[string]int{"wlan0": 0}, groups: map[string]*capGroup{}, total: map[string]int{}, cl: map[string]bool{}}
	c.packet("wlan0", tcp4(pc, srv, 40000, 443, 18, 1, 0, ""))
	c.packet("wlan0", tcp4(srv, pc, 443, 40000, 18, 9, 2, ""))
	for _, g := range c.groups {
		if len(c.groups) != 1 || g.serv.Port() != 443 {
			t.Errorf("стороны перепутаны: %v -> %v", g.client, g.serv)
		}
	}
	if v := run(false, false, true); v != "" {
		t.Errorf("исправное соединение: %q", v)
	}
}
