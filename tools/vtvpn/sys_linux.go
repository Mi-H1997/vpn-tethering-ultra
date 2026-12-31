//go:build linux

package main

// Ядро Linux и Android: устройство tun, адреса, маршруты, ip rule, iptables, сокеты с меткой.

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func lockFile(p string) (func(), error) {
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

func sh(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	p := "/system/bin/" + name
	if _, err := os.Stat(p); err != nil {
		p = name
	}
	b, err := exec.CommandContext(ctx, p, args...).CombinedOutput()
	return string(b), err
}

func ipcmd(args string) error {
	out, err := sh("ip", strings.Fields(args)...)
	if err != nil {
		return fmt.Errorf("ip %s: %s", args, strings.TrimSpace(out))
	}
	return nil
}

const (
	tunSetIff     = 0x400454ca
	tunSetPersist = 0x400454cb
	sioBindDev    = 25 // SO_BINDTODEVICE
	soMark        = 36
)

// tunCreate — постоянное устройство: есть и без ядра (сервер молчит, ядро упало), и трафик в паузе не уходит мимо
func tunCreate() error {
	path := "/dev/tun"
	if _, err := os.Stat(path); err != nil {
		path = "/dev/net/tun"
	} else if _, err := os.Stat("/dev/net/tun"); err != nil {
		os.MkdirAll("/dev/net", 0o755) // ядро открывает /dev/net/tun
		os.Symlink("/dev/tun", "/dev/net/tun")
	}
	if _, err := os.Stat("/sys/class/net/" + tunIf); err != nil {
		fd, err := syscall.Open(path, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
		if err != nil {
			return fmt.Errorf("нет доступа к %s: %w", path, err)
		}
		defer syscall.Close(fd)
		var ifr [40]byte
		copy(ifr[:15], tunIf)
		*(*uint16)(unsafe.Pointer(&ifr[16])) = 0x0001 | 0x1000 // IFF_TUN | IFF_NO_PI
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), tunSetIff, uintptr(unsafe.Pointer(&ifr[0]))); e != 0 {
			return fmt.Errorf("не создаётся %s: %w", tunIf, e)
		}
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), tunSetPersist, 1); e != 0 {
			return fmt.Errorf("не закрепляется %s: %w", tunIf, e)
		}
	}
	// обратный путь: ответы приходят на адрес Wi-Fi, с которого ушёл перемаркированный DNS
	os.WriteFile("/proc/sys/net/ipv4/conf/"+tunIf+"/rp_filter", []byte("0"), 0o644)
	if hasV6() {
		os.WriteFile("/proc/sys/net/ipv6/conf/"+tunIf+"/disable_ipv6", []byte("0"), 0o644)
		ipcmd("-6 addr add " + tunAddr6 + " dev " + tunIf + " nodad")
	}
	if !strings.Contains(ipOut("-4 addr show dev "+tunIf), "inet ") {
		if err := ipcmd("addr add " + tunAddr4 + " dev " + tunIf); err != nil {
			return err
		}
	}
	return ipcmd("link set dev " + tunIf + " mtu " + strconv.Itoa(tunMTU) + " up")
}

func ipOut(args string) string { o, _ := sh("ip", strings.Fields(args)...); return o }

func tunDelete() { ipcmd("link del dev " + tunIf) }

func hasV6() bool { _, err := os.Stat("/proc/net/if_inet6"); return err == nil }

// ---- ip rule. Приоритеты 2800–2899: раньше WARP (2969–2981), Firefox VPN (2990), раздачи (3000) и всех правил netd (от 10000)

const prefLo, prefEnd = 2800, 2899

var lan4 = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "169.254.0.0/16", "224.0.0.0/4", "255.255.255.255/32"}
var lan6 = []string{"fc00::/7", "fe80::/10", "ff00::/8"}

func ruleSet(c Conf, v6 bool) []string {
	var r []string
	add := func(p int, s string) { r = append(r, fmt.Sprintf("%s pref %d", s, prefLo+p)) }
	pass := "goto " + strconv.Itoa(prefEnd)
	tbl := "lookup " + strconv.Itoa(tunTable)
	add(0, fmt.Sprintf("fwmark 0x%x/0x%x %s", coreMark, coreMark, pass))
	add(1, "oif "+tunIf+" "+tbl)
	if !v6 {
		add(2, "to 172.31.77.0/30 "+tbl)
	}
	if c.on("MYVPN_PHONE") {
		add(3, fmt.Sprintf("fwmark 0x%x/0x%x %s", dnsMark, dnsMark, tbl))
		lan := lan4
		if v6 {
			lan = lan6
		}
		// DNS over TLS резолвера Android (uid 1051): в туннель и к серверу в локальной сети не пускаем мимо
		add(4, "iif lo uidrange 1051-1051 "+tbl)
		for _, n := range lan {
			add(5, "to "+n+" "+pass)
		}
		// protectedFromVpn: сокеты, которым система или VPN-приложение разрешили идти мимо VPN (проверка сети, свой туннель другого клиента)
		add(6, "fwmark 0x20000/0x20000 "+pass)
		uids := appUIDs(c["MYVPN_APPS"])
		if c["MYVPN_APPS_MODE"] == "only" {
			for _, u := range uids {
				add(8, fmt.Sprintf("iif lo uidrange %d-%d %s", u, u, tbl))
			}
		} else {
			for _, u := range uids {
				add(7, fmt.Sprintf("iif lo uidrange %d-%d %s", u, u, pass))
			}
			add(8, "iif lo "+tbl)
		}
	}
	r = append(r, "pref "+strconv.Itoa(prefEnd)+" nop")
	return r
}

func appUIDs(pkgs string) []int {
	var out []int
	for _, p := range strings.Fields(pkgs) {
		path := "/data/data/" + p
		if n, u, ok := strings.Cut(p, "@"); ok {
			path = "/data/user/" + u + "/" + n
		}
		var st syscall.Stat_t
		if syscall.Stat(path, &st) == nil && st.Uid >= 10000 {
			out = append(out, int(st.Uid))
		}
	}
	return out
}

var prefRe = regexp.MustCompile(`(?m)^(28[0-9][0-9]):`)

var coreRe = regexp.MustCompile(`(?m)^(27[0-9][0-9]):.* oif ` + tunIf + ` `)

// coreRule6Clear — ядро само ставит правило для ответов по IPv6 (oif tun77, приоритет на 1 меньше наименьшего) и, убитое, за собой не снимает
func coreRule6Clear() {
	for _, m := range coreRe.FindAllStringSubmatch(ipOut("-6 rule show"), -1) {
		ipcmd("-6 rule del pref " + m[1] + " oif " + tunIf)
	}
}

func rulesCount(fam string) int { return len(prefRe.FindAllString(ipOut(fam+" rule show"), -1)) }

func rulesClear(fam string) {
	for i := 0; i < 5; i++ {
		m := prefRe.FindAllStringSubmatch(ipOut(fam+" rule show"), -1)
		if len(m) == 0 {
			return
		}
		// с конца: сначала правило «в туннель», «мимо» — после него
		for j := len(m) - 1; j >= 0; j-- {
			ipcmd(fam + " rule del pref " + m[j][1])
		}
	}
}

func families() []string {
	if hasV6() {
		return []string{"-4", "-6"}
	}
	return []string{"-4"}
}

// routesSet — маршрут в туннель. hold — пока устройство пересоздаётся: отказ, а не выход мимо. Держать «unreachable» и при живом
// туннеле нельзя: он отбил бы и сокеты, привязанные к wlan0 или rmnet (проверки модуля, DHCP), — им нужна следующая таблица
func routesSet(hold bool) {
	for _, f := range families() {
		t := " table " + strconv.Itoa(tunTable)
		if hold {
			ipcmd(f + " route replace unreachable default metric 9999" + t)
			continue
		}
		ipcmd(f + " route replace default dev " + tunIf + " metric 1" + t)
		if strings.Contains(ipOut(f+" route show"+t), "unreachable") {
			ipcmd(f + " route del unreachable default metric 9999" + t)
		}
	}
}

func rulesInstall(c Conf) (want map[string]int, warn []string) {
	want = map[string]int{}
	routesSet(false)
	for _, f := range families() {
		rulesClear(f)
		n := 0
		for _, r := range ruleSet(c, f == "-6") {
			if err := ipcmd(f + " rule add " + r); err != nil {
				warn = append(warn, err.Error())
			} else {
				n++
			}
		}
		want[f] = n
	}
	fwInstall(c.on("MYVPN_PHONE"))
	return
}

func rulesRemove() {
	for _, f := range families() {
		rulesClear(f)
		ipcmd(f + " route flush table " + strconv.Itoa(tunTable))
	}
	if hasV6() {
		coreRule6Clear()
	}
	fwRemove()
	fwAPIRemove()
}

// ---- iptables: метка на DNS телефона (netd ставит своим запросам метку сети, и без неё они шли бы мимо туннеля) и пропуск ядра мимо AdGuard

const chainDNS = "VPN_MY_DNS"

func ipt(t string, args string) error {
	_, err := sh(t, append([]string{"-w", "2"}, strings.Fields(args)...)...)
	return err
}

func tables() []string {
	if hasV6() {
		return []string{"iptables", "ip6tables"}
	}
	return []string{"iptables"}
}

func fwInstall(phone bool) {
	fwRemove()
	own := fmt.Sprintf("OUTPUT -m owner --gid-owner %d -j RETURN", coreGID)
	for _, t := range tables() {
		ipt(t, "-t nat -I "+strings.Replace(own, "OUTPUT", "OUTPUT 1", 1))
		if !phone {
			continue
		}
		ipt(t, "-t mangle -N "+chainDNS)
		ipt(t, "-t mangle -F "+chainDNS)
		ipt(t, fmt.Sprintf("-t mangle -A %s -m mark --mark 0x%x/0x%x -j RETURN", chainDNS, coreMark, coreMark))
		ipt(t, "-t mangle -A "+chainDNS+" -o lo -j RETURN")
		for _, p := range []string{"udp", "tcp"} {
			ipt(t, fmt.Sprintf("-t mangle -A %s -p %s --dport 53 -j MARK --set-xmark 0x%x/0x%x", chainDNS, p, dnsMark, dnsMark))
		}
		ipt(t, "-t mangle -I OUTPUT 1 -j "+chainDNS)
	}
}

const chainAPI = "VPN_MY_API"

// fwAPI — порт счётчиков ядра открыт только root
func fwAPI(port int) {
	fwAPIRemove()
	ipt("iptables", "-N "+chainAPI)
	ipt("iptables", "-F "+chainAPI)
	ipt("iptables", fmt.Sprintf("-A %s -o lo -p tcp --dport %d -m owner ! --uid-owner 0 -j REJECT --reject-with tcp-reset", chainAPI, port))
	ipt("iptables", "-I OUTPUT 1 -j "+chainAPI)
}

func fwAPIRemove() {
	for i := 0; i < 8 && ipt("iptables", "-D OUTPUT -j "+chainAPI) == nil; i++ {
	}
	ipt("iptables", "-F "+chainAPI)
	ipt("iptables", "-X "+chainAPI)
}

func fwRemove() {
	own := fmt.Sprintf("-t nat -D OUTPUT -m owner --gid-owner %d -j RETURN", coreGID)
	for _, t := range tables() {
		for i := 0; i < 8 && ipt(t, own) == nil; i++ {
		}
		for i := 0; i < 8 && ipt(t, "-t mangle -D OUTPUT -j "+chainDNS) == nil; i++ {
		}
		ipt(t, "-t mangle -F "+chainDNS)
		ipt(t, "-t mangle -X "+chainDNS)
	}
}

func fwOK(phone bool) bool {
	return !phone || ipt("iptables", "-t mangle -C OUTPUT -j "+chainDNS) == nil
}

// ---- сеть телефона

// wan — сеть Android по умолчанию: «имя адрес»; пусто — сети нет
func wan() string {
	for _, l := range strings.Split(ipOut("-4 rule show"), "\n") {
		if strings.Contains(l, "fwmark 0x0/0xffff iif lo lookup") && !strings.Contains(l, "uidrange") {
			f := strings.Fields(l)
			i := strings.TrimSuffix(f[len(f)-1], "_local")
			a := ""
			for _, l := range strings.Split(ipOut("-4 -o addr show dev "+i), "\n") {
				if g := strings.Fields(l); len(g) > 3 {
					a = g[3]
				}
			}
			if a == "" { // только IPv6 (464XLAT): адрес у v4-…
				a = "-"
			}
			return i + " " + a
		}
	}
	return ""
}

func dialer(mark int, dev string) *net.Dialer {
	return &net.Dialer{Timeout: 6 * time.Second, KeepAlive: -1, Control: func(_, _ string, c syscall.RawConn) error {
		var e error
		c.Control(func(fd uintptr) {
			if mark != 0 {
				e = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, soMark, mark)
			}
			if dev != "" {
				e = syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, sioBindDev, dev)
			}
		})
		return e
	}}
}

func coreAttr() *syscall.SysProcAttr {
	// умер супервизор — ядро гасим: иначе осталось бы без присмотра, а новый супервизор не занял бы tun
	return &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 0, Gid: coreGID, Groups: []uint32{3003}}, Pdeathsig: syscall.SIGKILL, Setsid: true}
}

func daemonAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

// из группы процессов приложения: иначе «остановить» приложение убило бы и VPN (su в KernelSU остаётся в cgroup приложения)
func detachSelf() {
	pid := []byte(strconv.Itoa(os.Getpid()))
	for _, p := range []string{"/acct", "/dev/cg2_bpf", "/sys/fs/cgroup"} {
		os.WriteFile(filepath.Join(p, "cgroup.procs"), pid, 0)
	}
	os.WriteFile("/proc/self/oom_score_adj", []byte("-900"), 0)
}

func findProc(match func(args []string) bool) []int {
	var r []int
	d, _ := os.ReadDir("/proc")
	for _, e := range d {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == os.Getpid() {
			continue
		}
		b, _ := os.ReadFile("/proc/" + e.Name() + "/cmdline")
		if len(b) > 0 && match(strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")) {
			r = append(r, pid)
		}
	}
	return r
}

func kill(pid int, s syscall.Signal) { syscall.Kill(pid, s) }
