# Проверка с клиента раздачи: DNS к адресу точки и к 8.8.8.8, затем HTTPS по полученному адресу
nsenter -t $(cat /data/local/tmp/client.pid) -n -- sh -c '
BB=/data/adb/magisk/busybox; CURL=/data/adb/modules/vpn-to-hotspot-usb/bin/curl
q() { timeout 6 $BB nslookup "$1" "$2" 2>/dev/null | awk "/^Name:/{n=1} n && /^Address [0-9]+: [0-9.]+(\$| )/{print \$3; exit}"; }
for srv in 192.168.43.1 8.8.8.8; do
  t0=$(cut -d" " -f1 /proc/uptime); a=$(q www.google.com $srv); t1=$(cut -d" " -f1 /proc/uptime)
  echo "client DNS via $srv: ${a:-FAIL} ($(echo "$t0 $t1" | awk "{printf \"%.1fs\", \$2-\$1}"))"
done
a=$(q www.google.com 8.8.8.8)
[ -n "$a" ] && echo "client HTTPS: $($CURL -4 -sS -m8 -o /dev/null -w %{http_code} --resolve www.google.com:443:$a https://www.google.com/generate_204 2>&1 | tail -1)"
'
