# Ставит модуль на эмулятор x86_64 (Google APIs, adb root) — запускать на ПК из Git Bash:
#   sh tools/emu-bench/install.sh <папка с x86_64-бинарниками>
# В папке: dnsproxy (AdguardTeam/dnsproxy linux-amd64, та же версия), nfqws2 (zapret2 binaries/android-x86_64),
# vtgid (gcc -static -D_GNU_SOURCE tools/vtgid/vtgid.c), conntrack (build_conntrack_x86.sh), busybox
# (lib/x86_64/libbusybox.so из APK Magisk). Статические ARM-бинарники модуля под трансляцией NDK падают
# (Go — SIGSEGV, nfqws2 — seccomp), динамические (curl, nfqws) работают — их не подменяем.
set -e
export MSYS_NO_PATHCONV=1
X=${1:?папка с x86_64-бинарниками}; X=$(cygpath -m "$X" 2>/dev/null || echo "$X")
A="${ADB:-/f/android-sdk/platform-tools/adb.exe} -s ${SERIAL:-emulator-5556}"
D=$(cd "$(dirname "$0")" && pwd -W 2>/dev/null || pwd)
M=/data/adb/modules/vpn-to-hotspot-usb
T=$(cygpath -m "$(mktemp -d)" 2>/dev/null || mktemp -d)
(cd "$D/../../module" && tar --force-local -cf "$T/mod.tar" .)
$A root >/dev/null; sleep 2
$A push "$T/mod.tar" /data/local/tmp/mod.tar >/dev/null
$A shell "rm -rf $M; mkdir -p $M /data/adb/magisk; cd $M; tar -xf /data/local/tmp/mod.tar; mv bin/curl-arm64 bin/curl; rm -f bin/*-arm bin/curl-arm; chmod 755 bin/* *.sh; chmod 644 lib/*.sh"
$A push "$X/busybox" /data/adb/magisk/busybox >/dev/null
$A push "$X/dnsproxy" $M/bin/dnsproxy-arm64 >/dev/null
$A push "$X/nfqws2" $M/bin/nfqws2-arm64 >/dev/null
$A push "$X/vtgid" $M/bin/vtgid-arm64 >/dev/null
$A push "$X/conntrack" $M/bin/conntrack-arm64 >/dev/null
# vttgws: CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o <папка>/vttgws ./tools/vttgws
[ -f "$X/vttgws" ] && $A push "$X/vttgws" $M/bin/vttgws-arm64 >/dev/null
# свой VPN: sing-box — tools/sing-box/build.sh с GOARCH=amd64, vtvpn — CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o <папка>/vtvpn .
for f in sing-box vtvpn; do [ -f "$X/$f" ] && $A push "$X/$f" $M/bin/$f-arm64 >/dev/null; done
# x86_64 демон ищет vtgid-arm (uname -m не aarch64)
$A shell "chmod 755 /data/adb/magisk/busybox $M/bin/*-arm64; cp $M/bin/vtgid-arm64 $M/bin/vtgid-arm; cp $M/bin/curl /data/local/tmp/curl; chmod 755 /data/local/tmp/curl"
for f in tether_up.sh tether_on.sh tether_down.sh cl.sh ctest.sh ptest.sh mon.sh restart.sh; do
    $A push "$D/$f" /data/local/tmp/ >/dev/null
done
rm -rf "$T"
echo "готово: дальше sh /data/local/tmp/tether_up.sh (клиент раздачи), VPN — singbox-vpn.json в sing-box, затем restart.sh"
