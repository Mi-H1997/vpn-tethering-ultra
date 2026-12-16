# Перезапуск демона модуля на стенде
M=/data/adb/modules/vpn-to-hotspot-usb
for p in $(pgrep -f "service.sh"); do kill $p; done
for i in 1 2 3 4 5 6 7 8 9 10; do pgrep -f "service.sh" >/dev/null || break; sleep 1; done
pkill -9 -f "service.sh"; pkill -f nfqws2; pkill -f dnsproxy
rm -f /data/local/tmp/vpn_tether.log* /data/local/tmp/vpn_tether.lock* 2>/dev/null
cd / && nohup sh $M/service.sh >/data/local/tmp/svc.out 2>&1 &
