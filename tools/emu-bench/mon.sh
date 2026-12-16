# Фоновый монитор: каждые 2 с DNS с клиента (если раздача есть) и с телефона (shell uid), сбои — в /data/local/tmp/mon.log
BB=/data/adb/magisk/busybox
: > /data/local/tmp/mon.log
while true; do
  ts=$(date +%T)
  if ip link show wlan1 >/dev/null 2>&1; then
    r=$(nsenter -t $(cat /data/local/tmp/client.pid) -n -- timeout 4 $BB nslookup "m$RANDOM.google.com" 8.8.8.8 2>&1)
    case "$r" in *"Name:"*|*"NXDOMAIN"*|*"can't resolve"*) c=ok ;; *) c=FAIL ;; esac
    r2=$(nsenter -t $(cat /data/local/tmp/client.pid) -n -- timeout 4 $BB nslookup www.google.com 8.8.8.8 2>&1 | grep -c "^Address")
    [ "$r2" -ge 2 ] || c="FAIL"
  else c=-; fi
  p=$(su 2000,2000,3003 sh -c "timeout 4 ping -c1 -W1 www.youtube.com 2>&1 | head -1")
  case "$p" in PING*) pc=ok ;; *) pc="FAIL($p)" ;; esac
  echo "$ts client=$c phone=$pc tun=$(ip link show tun0 >/dev/null 2>&1 && echo up || echo -)" >> /data/local/tmp/mon.log
  sleep 2
done
