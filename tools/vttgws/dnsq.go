package main

// dnsq — один запрос A к DNS-серверу по UDP, адреса ответа — по строке. Модулю (lib/dns.sh, dns_vpn_guard):
// DNS VPN в режиме fake-IP может раздавать адреса класса E (240.0.0.0/4) — Windows их не принимает вовсе
// (ERR_ADDRESS_UNREACHABLE), хотя DNS «отвечает». 31.12 Incy: 198.18.0.2 отдавал ноутбуку 253.x и 244.x.

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

func dnsQuery(server, name string, timeout time.Duration) ([]net.IP, error) {
	if !strings.Contains(server, ":") {
		server += ":53"
	}
	var id [2]byte
	_, _ = rand.Read(id[:])
	q := []byte{id[0], id[1], 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, l := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		if l == "" || len(l) > 63 {
			return nil, errors.New("плохое имя")
		}
		q = append(q, byte(len(l)))
		q = append(q, l...)
	}
	q = append(q, 0, 0, 1, 0, 1) // A, IN
	c, err := net.DialTimeout("udp", server, timeout)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(timeout))
	if _, err = c.Write(q); err != nil {
		return nil, err
	}
	b := make([]byte, 1500)
	for {
		n, err := c.Read(b)
		if err != nil {
			return nil, err
		}
		if n >= 12 && b[0] == id[0] && b[1] == id[1] {
			return dnsAnswers(b[:n])
		}
	}
}

// dnsSkip — длина имени в сообщении (метки или ссылка-сжатие)
func dnsSkip(b []byte, o int) (int, error) {
	for o < len(b) {
		l := int(b[o])
		switch {
		case l == 0:
			return o + 1, nil
		case l&0xc0 == 0xc0:
			return o + 2, nil
		default:
			o += 1 + l
		}
	}
	return 0, errors.New("обрезанный ответ")
}

func dnsAnswers(b []byte) ([]net.IP, error) {
	if rc := b[3] & 0x0f; rc != 0 {
		return nil, fmt.Errorf("rcode %d", rc)
	}
	qd, an := int(binary.BigEndian.Uint16(b[4:])), int(binary.BigEndian.Uint16(b[6:]))
	o, err := 12, error(nil)
	for i := 0; i < qd; i++ {
		if o, err = dnsSkip(b, o); err != nil {
			return nil, err
		}
		o += 4
	}
	var ips []net.IP
	for i := 0; i < an; i++ {
		if o, err = dnsSkip(b, o); err != nil {
			return nil, err
		}
		if o+10 > len(b) {
			return nil, errors.New("обрезанный ответ")
		}
		t, l := binary.BigEndian.Uint16(b[o:]), int(binary.BigEndian.Uint16(b[o+8:]))
		o += 10
		if o+l > len(b) {
			return nil, errors.New("обрезанный ответ")
		}
		if t == 1 && l == 4 {
			ips = append(ips, net.IP(append([]byte(nil), b[o:o+4]...)))
		}
		o += l
	}
	if len(ips) == 0 {
		return nil, errors.New("нет адресов A")
	}
	return ips, nil
}
