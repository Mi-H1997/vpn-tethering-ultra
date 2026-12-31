// su для эмулятора: штатный su образа пускает только adb, а приложению модуля нужен root.
// «su daemon» запускается от root и ждёт на абстрактном сокете; «su» (что бы ни шло дальше,
// кроме -c КОМАНДА) отдаёт ему свои stdin/stdout/stderr — как у Magisk, без setuid.
// Только для стенда: root получает любое приложение.
package main

import (
	"io"
	"net"
	"os"
	"os/exec"
	"syscall"
)

const addr = "@vt_bench_su"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "daemon" {
		l, err := net.Listen("unix", addr)
		if err != nil {
			panic(err)
		}
		for {
			c, err := l.Accept()
			if err == nil {
				go serve(c.(*net.UnixConn))
			}
		}
	}
	c, err := net.Dial("unix", addr)
	if err != nil {
		os.Stderr.WriteString("su: нет демона стенда\n")
		os.Exit(1)
	}
	cmd := " "
	for i, a := range os.Args {
		if a == "-c" && i+1 < len(os.Args) {
			cmd = os.Args[i+1]
		}
	}
	rights := syscall.UnixRights(0, 1, 2)
	c.(*net.UnixConn).WriteMsgUnix([]byte(cmd), rights, nil)
	b, _ := io.ReadAll(c)
	if len(b) == 1 {
		os.Exit(int(b[0]))
	}
	os.Exit(1)
}

func serve(c *net.UnixConn) {
	defer c.Close()
	b, oob := make([]byte, 1<<20), make([]byte, 256)
	n, on, _, _, err := c.ReadMsgUnix(b, oob)
	if err != nil {
		return
	}
	m, err := syscall.ParseSocketControlMessage(oob[:on])
	if err != nil || len(m) == 0 {
		return
	}
	fds, _ := syscall.ParseUnixRights(&m[0])
	if len(fds) != 3 {
		return
	}
	var f [3]*os.File
	for i, d := range fds {
		syscall.CloseOnExec(d)
		f[i] = os.NewFile(uintptr(d), "fd")
	}
	p := exec.Command("/system/bin/sh")
	if s := string(b[:n]); s != " " {
		p.Args = append(p.Args, "-c", s)
	}
	p.Env = append(os.Environ(), "PATH=/product/bin:/apex/com.android.runtime/bin:/system/bin:/system/xbin:/vendor/bin")
	p.Stdin, p.Stdout, p.Stderr = f[0], f[1], f[2]
	if p.Start() != nil {
		return
	}
	for _, x := range f {
		x.Close()
	}
	// клиента не стало (приложение закрыто) — и оболочке незачем жить
	go func() { io.Copy(io.Discard, c); p.Process.Kill() }()
	p.Wait()
	c.Write([]byte{byte(p.ProcessState.ExitCode())})
}
