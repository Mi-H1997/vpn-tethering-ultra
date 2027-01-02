//go:build linux

package main

// Соединения ядра VPN через sock_diag (тем же способом их видит ss, а закрывает netd).

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const (
	nlSockDiag   = 4
	diagByFamily = 20
	diagDestroy  = 21
	diagInfo     = 2  // INET_DIAG_INFO
	diagMark     = 15 // INET_DIAG_MARK: виден только root
	tcpEstab     = 1
)

func bootTime() time.Duration {
	var ts syscall.Timespec
	syscall.Syscall(syscall.SYS_CLOCK_GETTIME, 7, uintptr(unsafe.Pointer(&ts)), 0) // CLOCK_BOOTTIME
	return time.Duration(ts.Nano())
}

// diagReq — inet_diag_req_v2 с заголовком netlink
func diagReq(typ, flags uint16, fam byte, states uint32, id []byte) []byte {
	b := make([]byte, 16+56)
	binary.NativeEndian.PutUint32(b, uint32(len(b)))
	binary.NativeEndian.PutUint16(b[4:], typ)
	binary.NativeEndian.PutUint16(b[6:], flags)
	b[16], b[17], b[18] = fam, syscall.IPPROTO_TCP, 1<<(diagInfo-1)
	binary.NativeEndian.PutUint32(b[20:], states)
	copy(b[24:], id)
	return b
}

func diagCall(req []byte, each func(m syscall.NetlinkMessage)) error {
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, nlSockDiag)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	tv := syscall.NsecToTimeval(int64(2 * time.Second))
	syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv)
	if err := syscall.Sendto(fd, req, 0, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		return err
	}
	buf := make([]byte, 64<<10)
	for {
		n, _, err := syscall.Recvfrom(fd, buf, 0)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		ms, err := syscall.ParseNetlinkMessage(buf[:n])
		if err != nil {
			return err
		}
		for _, m := range ms {
			switch m.Header.Type {
			case syscall.NLMSG_DONE:
				return nil
			case syscall.NLMSG_ERROR:
				if len(m.Data) >= 4 {
					if e := int32(binary.NativeEndian.Uint32(m.Data)); e != 0 {
						return syscall.Errno(-e)
					}
				}
				return nil
			default:
				if each != nil {
					each(m)
				}
			}
		}
	}
}

// coreSocks — открытые TCP-соединения с меткой ядра VPN
func coreSocks() ([]tcpSock, error) {
	var out []tcpSock
	for _, fam := range []byte{syscall.AF_INET, syscall.AF_INET6} {
		err := diagCall(diagReq(diagByFamily, syscall.NLM_F_REQUEST|syscall.NLM_F_DUMP, fam, 1<<tcpEstab, nil), func(m syscall.NetlinkMessage) {
			if s, ok := parseDiag(m.Data); ok {
				out = append(out, s)
			}
		})
		if err != nil && !(fam == syscall.AF_INET6 && len(out) > 0) {
			return nil, fmt.Errorf("sock_diag: %w", err)
		}
	}
	return out, nil
}

// parseDiag — inet_diag_msg (72 байта) и атрибуты: метка и tcp_info
func parseDiag(b []byte) (s tcpSock, ok bool) {
	if len(b) < 72 {
		return s, false
	}
	s.fam = b[0]
	copy(s.id[:], b[4:52])
	s.inode = binary.NativeEndian.Uint32(b[68:])
	port := binary.BigEndian.Uint16(b[6:8])
	if s.fam == syscall.AF_INET6 {
		s.dst = netip.AddrPortFrom(netip.AddrFrom16([16]byte(b[24:40])).Unmap(), port)
	} else {
		s.dst = netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[24:28])), port)
	}
	mark, info := uint32(0), false
	for a := b[72:]; len(a) >= 4; {
		n, t := int(binary.NativeEndian.Uint16(a)), binary.NativeEndian.Uint16(a[2:])
		if n < 4 || n > len(a) {
			break
		}
		v := a[4:n]
		switch {
		case t == diagMark && len(v) >= 4:
			mark = binary.NativeEndian.Uint32(v)
		case t == diagInfo && len(v) >= 60:
			info = true
			s.retr, s.probes = int(v[2]), int(v[3])
			s.unacked = int(binary.NativeEndian.Uint32(v[24:]))
			s.ack = time.Duration(binary.NativeEndian.Uint32(v[56:])) * time.Millisecond
		}
		a = a[min(len(a), (n+3)&^3):]
	}
	return s, info && mark&coreMark != 0
}

func destroySock(s tcpSock) error {
	return diagCall(diagReq(diagDestroy, syscall.NLM_F_REQUEST|syscall.NLM_F_ACK, s.fam, 1<<tcpEstab, s.id[:]), nil)
}

// tuneSocks — сменить частоту проверки у открытых соединений ядра: берём копию его сокета (pidfd_getfd, Linux 5.6+)
func tuneSocks(pid int, todo map[uint32]keep) error {
	if pid <= 0 {
		return nil
	}
	dir := fmt.Sprintf("/proc/%d/fd/", pid)
	fds, err := os.ReadDir(dir)
	if err != nil {
		return nil // ядро как раз перезапускается
	}
	p, _, e := syscall.Syscall(434, uintptr(pid), 0, 0) // pidfd_open
	if e != 0 {
		return e
	}
	defer syscall.Close(int(p))
	var first error
	for _, f := range fds {
		l, _ := os.Readlink(dir + f.Name())
		var ino uint32
		if _, err := fmt.Sscanf(l, "socket:[%d]", &ino); err != nil {
			continue
		}
		k, ok := todo[ino]
		if !ok {
			continue
		}
		var n int
		fmt.Sscan(f.Name(), &n)
		fd, _, e := syscall.Syscall(438, p, uintptr(n), 0) // pidfd_getfd
		if e != 0 {
			if e != syscall.EBADF && first == nil { // EBADF — соединение уже закрылось
				first = e
			}
			continue
		}
		syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, syscall.TCP_KEEPCNT, k.count)
		syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, syscall.TCP_KEEPINTVL, k.every)
		// молчит дольше нового срока — Linux проверит соединение сейчас же
		syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, syscall.TCP_KEEPIDLE, k.idle)
		syscall.Close(int(fd))
	}
	return first
}

// watchScreen — включён ли экран: Android сам пишет это в журнал событий, опрашивать и будить телефон не нужно
func watchScreen(ch chan<- bool) {
	runtime.LockOSThread() // Pdeathsig привязан к потоку, который запустил logcat
	for {
		// перенос логов и сервисов после загрузки: журнал может оборваться — открываем снова
		cmd := exec.Command("/system/bin/logcat", "-b", "events", "-v", "brief", "-T", "1", "-s", "screen_toggled", "power_screen_state")
		cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
		if out, err := cmd.StdoutPipe(); err == nil && cmd.Start() == nil {
			sc := bufio.NewScanner(out)
			for sc.Scan() {
				if on, ok := parseScreen(sc.Text()); ok {
					ch <- on
				}
			}
			cmd.Wait()
		}
		time.Sleep(30 * time.Second)
	}
}

// watchNet — сигнал, как только сменились адреса или правила сети (MYVPN_NETFAST)
func watchNet(ch chan<- struct{}) {
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, syscall.NETLINK_ROUTE)
	if err != nil {
		return
	}
	defer syscall.Close(fd)
	// группы: адреса IPv4 и IPv6, правила IPv4 (по ним Android выбирает сеть по умолчанию)
	if syscall.Bind(fd, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK, Groups: 0x10 | 0x100 | 0x80}) != nil {
		return
	}
	buf := make([]byte, 32<<10)
	for {
		if _, _, err := syscall.Recvfrom(fd, buf, 0); err != nil && err != syscall.EINTR && err != syscall.ENOBUFS {
			return
		}
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
