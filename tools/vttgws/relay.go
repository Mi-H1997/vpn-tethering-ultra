package main

// relay — раздача через VPN-клиент, который режет «чужие» соединения.
//
// Часть VPN-клиентов (31.12: Connect — «отброшено чужое соединение»; по всей видимости и Incy) пропускает в туннель
// только соединения, у которых Android знает приложение-владельца; пересланные соединения раздачи владельца не
// имеют — клиент принимает SYN своим стеком и тут же закрывает. Модуль перенаправляет (REDIRECT) TCP раздачи сюда,
// а соединение к тому же адресу открываем сами, с телефона (root — свой для клиента) и строго через интерфейс
// VPN (SO_BINDTODEVICE): нет туннеля — нет и соединения, мимо VPN оно не уйдёт.

import (
	"io"
	"log"
	"net"
	"sync"
	"time"
)

func relayRun(addr, dev string, mark int) {
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		log.Fatalf("ERROR listen: %v", err)
	}
	log.Printf("START relay %s -> dev %s mark 0x%x", addr, dev, mark)
	for {
		c, err := ln.Accept()
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go relayOne(c.(*net.TCPConn), dev, mark)
	}
}

func relayOne(c *net.TCPConn, dev string, mark int) {
	defer c.Close()
	nConn.Add(1)
	dst, err := origDst(c)
	if err != nil {
		return
	}
	// интерфейса VPN нет — не соединяем (туннель пропал, правила модуль снимет сам)
	if dev != "" {
		if ifc, err := net.InterfaceByName(dev); err != nil || ifc.Flags&net.FlagUp == 0 {
			nFail.Add(1)
			return
		}
	}
	ctl := markSock(mark)
	if mark == 0 {
		ctl = bindDev(dev)
	}
	d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second, Control: ctl}
	r, err := d.Dial("tcp4", dst.String())
	if err != nil {
		nFail.Add(1)
		if verbose {
			log.Printf("RELAYERR %v -> %v: %v", c.RemoteAddr(), dst, err)
		}
		return
	}
	defer r.Close()
	if verbose {
		log.Printf("RELAY %v -> %v", c.RemoteAddr(), dst)
	}
	rc := r.(*net.TCPConn)
	var wg sync.WaitGroup
	wg.Add(2)
	pipe := func(dst, src *net.TCPConn) {
		defer wg.Done()
		_, _ = io.Copy(dst, src) // на Linux — splice, без копирования в память процесса
		_ = dst.CloseWrite()
	}
	go pipe(rc, c)
	go pipe(c, rc)
	wg.Wait()
}
