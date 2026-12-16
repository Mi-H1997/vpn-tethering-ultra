# Сценарий: шаги через пробел (vpn_on vpn_off t_on t_off wN test)
export MSYS_NO_PATHCONV=1
A="/f/android-sdk/platform-tools/adb.exe -s emulator-5556"; D=$(dirname "$0")
for s in "$@"; do
  case $s in
    vpn_on) echo "### VPN ON"; sh $D/vpn.sh on >/dev/null ;;
    vpn_off) echo "### VPN OFF"; sh $D/vpn.sh off >/dev/null ;;
    t_on) echo "### TETHER ON"; $A shell sh /data/local/tmp/tether_on.sh ;;
    t_off) echo "### TETHER OFF"; $A shell sh /data/local/tmp/tether_down.sh ;;
    w*) sleep ${s#w} ;;
    test) $A shell 'echo "--- $(date +%T) tun0=$(ip -4 -o addr show tun0 2>/dev/null | awk "{print \$4}") wlan1=$(ip -o link show wlan1 2>/dev/null | wc -l)"; sh /data/local/tmp/ptest.sh; ip link show wlan1 >/dev/null 2>&1 && sh /data/local/tmp/ctest.sh' ;;
    log) $A shell "grep -vE 'Detecting|candidates|content|Raw DNS|block found|TCP|RPS|MTU|MSS|profile' /data/local/tmp/vpn_tether.log | tail -n ${LOGN:-20} | cut -c1-200" ;;
  esac
done
