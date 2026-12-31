# shellcheck shell=sh
# lib/pathtest.sh — проверка пути раздачи для «Отправить логи» (webctl logs-send), отдельный запуск: sh pathtest.sh <модуль>
# Демон его не подключает. Печатает в stdout, за собой убирает.
#
# Одни и те же сайты одновременно: (1) с самого телефона и (2) от «тестового ПК» — отдельное сетевое пространство на veth,
# его пакеты идут тем же путём, что у раздачи: raw (очередь TTL) -> ip rule -> FORWARD -> туннель или мобильная сеть -> NAT.
# В это время bin/vttgws cap слушает раздачу, тестовый ПК, туннель и мобильную сеть. Как читать:
#  - не открывается и с телефона — раздача ни при чём: VPN-сервер или сеть;
#  - с телефона да, тестовый ПК нет — виноваты правила раздачи, захват показывает, на каком переходе;
#  - оба да, а настоящий ПК нет — USB / сам ПК (его соединения в захвате — на rndis0).
M="$1"
T=vethvt0              # veth* модуль за раздачу не считает (is_excluded_iface)
NET=192.168.213
CLP=/data/local/tmp/vt_pathtest.pid
IPT="iptables -w 2"
SITES="https://ya.ru/ https://2ip.ru/ https://github.com/ https://www.google.com/ https://speed.cloudflare.com/__down?bytes=300000 https://speed.cloudflare.com/__up"
FMT='код=%{http_code} байт=%{size_download} адрес=%{remote_ip} tcp=%{time_connect} tls=%{time_appconnect} ответ=%{time_starttransfer} всего=%{time_total}'

C=$(command -v curl 2>/dev/null)
{ [ -n "$C" ] && "$C" -V >/dev/null 2>&1; } || C="$M/bin/curl"
CAP=""; for c in "$M/bin/vttgws-arm64" "$M/bin/vttgws-arm"; do [ -x "$c" ] && "$c" cap -sec 0 >/dev/null 2>&1 && { CAP="$c"; break; }; done

RULES=$(ip rule show 2>/dev/null)
# раздача и её таблица: наше правило (pref 3000, VPN) раньше правила netd
TIF=$(printf '%s\n' "$RULES" | awk '!/fwmark|uidrange|oif / { for (i = 1; i < NF; i++) if ($i == "iif" && $(i+1) !~ /^(lo|tun|wg|awg|vpn|ppp|dummy|veth)/) { print $(i+1); exit } }')
TBL=$(printf '%s\n' "$RULES" | awk -v t="$TIF" 't != "" && $0 ~ ("iif " t " ") { print $NF; exit }')
WAN=$(printf '%s\n' "$RULES" | awk '/fwmark 0x0\/0xffff iif lo lookup/ && !/uidrange/ { print $NF; exit }'); WAN=${WAN%_local}
OUT=$([ -n "$TBL" ] && ip route show table "$TBL" 2>/dev/null | awk '/^default/ { for (i = 1; i < NF; i++) if ($i == "dev") { print $(i+1); exit } }')
PHONE=$(ip route get 1.1.1.1 2>/dev/null | awk '{ for (i = 1; i < NF; i++) if ($i == "dev") { print $(i+1); exit } }')
echo "раздача: ${TIF:-выключена}; таблица раздачи: ${TBL:-—}, выход: ${OUT:-—}; телефон (root) ходит через: ${PHONE:-—}; мобильная сеть/Wi-Fi: ${WAN:-—}"

HOOK=0
down() {
    [ "$HOOK" = 1 ] && $IPT -t raw -D PREROUTING -i $T -j VPN_TETHER_TTLFIX 2>/dev/null
    $IPT -D tetherctrl_FORWARD -i $T -j ACCEPT 2>/dev/null
    $IPT -D tetherctrl_FORWARD -o $T -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT 2>/dev/null
    while ip rule del iif $T pref 3000 2>/dev/null; do :; done
    while ip rule del to $NET.0/24 lookup main pref 3000 2>/dev/null; do :; done
    [ -s "$CLP" ] && kill "$(cat "$CLP")" 2>/dev/null
    ip link del $T 2>/dev/null
    rm -f "$CLP" /data/local/tmp/vt_pt.*
}
trap 'down; exit 1' INT TERM HUP
down    # от прерванного запуска

client_up() {
    [ -n "$TBL" ] && [ -n "$OUT" ] || { echo "тестовый ПК: раздача выключена — только телефон"; return 1; }
    unshare -n sh -c 'echo $$ > "$1"; exec sleep 90' sh "$CLP" </dev/null >/dev/null 2>&1 &
    local n=0 p
    while [ $n -lt 10 ] && [ ! -s "$CLP" ]; do sleep 0.2; n=$((n + 1)); done
    p=$(cat "$CLP" 2>/dev/null)
    [ -n "$p" ] || { echo "тестовый ПК: ядро или прошивка не даёт отдельное сетевое пространство (unshare)"; return 1; }
    ip link add $T type veth peer name vtpc 2>&1 && ip link set vtpc netns "$p" 2>&1 || { echo "тестовый ПК: в ядре нет veth"; return 1; }
    ip addr add $NET.1/24 dev $T; ip link set $T up
    nsenter -t "$p" -n -- sh -c "ip link set lo up; ip addr add $NET.2/24 dev vtpc; ip link set vtpc up; ip route add default via $NET.1" 2>&1 || return 1
    ip rule add iif $T lookup "$TBL" pref 3000 2>&1 || return 1
    ip rule add to $NET.0/24 lookup main pref 3000 2>&1 || return 1
    # Android пересылает только свои пары интерфейсов; у раздачи такие правила ставит netd
    $IPT -I tetherctrl_FORWARD 1 -i $T -j ACCEPT 2>/dev/null
    $IPT -I tetherctrl_FORWARD 1 -o $T -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT 2>/dev/null
    # правка TTL — как у раздачи
    if $IPT -t raw -S PREROUTING 2>/dev/null | grep -q -- "-j VPN_TETHER_TTLFIX"; then
        $IPT -t raw -A PREROUTING -i $T -j VPN_TETHER_TTLFIX 2>/dev/null && HOOK=1
    fi
    # очереди TTL нет — после пересылки ушло бы 63, и оператор увидел бы раздачу: ставим 65 самому клиенту
    [ $HOOK = 1 ] || nsenter -t "$p" -n -- sh -c "echo 65 > /proc/sys/net/ipv4/ip_default_ttl" 2>/dev/null
    echo "тестовый ПК: $NET.2 за $T -> таблица $TBL ($OUT), очередь TTL: $([ $HOOK = 1 ] && echo да || echo нет)"
}
# «отправка» — 20 КБ от клиента: большие пакеты в сторону сервера, как приветствие TLS браузера (~1800 байт); у curl оно ~500
head -c 20000 /dev/zero > /data/local/tmp/vt_pt.up 2>/dev/null
one() {    # <кто> <сайт> [обёртка…]
    local who="$1" u="$2" r d=""; shift 2
    case "$u" in */__up) d="--data-binary @/data/local/tmp/vt_pt.up"; who="$who (отправка 20 КБ)" ;; esac
    # shellcheck disable=SC2086
    r=$("$@" "$C" -4 -sS -o /dev/null -m 12 $d -w "$FMT" "$u" 2>&1 | tr '\n' ' ')
    echo "$who $u $r"
}

UP=0; client_up && UP=1
if [ -n "$CAP" ]; then
    DEVS=$(echo "$TIF $T $OUT $PHONE $WAN" | tr ' ' '\n' | grep . | awk '!s[$0]++' | tr '\n' ',')
    "$CAP" cap -dev "$DEVS" -clients "$TIF,$T" -sec 18 > /data/local/tmp/vt_pt.cap 2>&1 &
    CP=$!
    sleep 1
fi
W=""; n=0
for u in $SITES; do
    n=$((n + 1))
    one "телефон    " "$u" env > /data/local/tmp/vt_pt.a$n & W="$W $!"
    [ $UP = 1 ] && { one "тестовый ПК" "$u" nsenter -t "$(cat "$CLP")" -n -- > /data/local/tmp/vt_pt.b$n & W="$W $!"; }
done
# shellcheck disable=SC2086
wait $W
echo; cat /data/local/tmp/vt_pt.a[0-9] 2>/dev/null; echo; cat /data/local/tmp/vt_pt.b[0-9] 2>/dev/null
echo; echo "--- захват пакетов (устройства — от клиента к серверу)"
if [ -n "$CAP" ]; then wait $CP; cat /data/local/tmp/vt_pt.cap; else echo "нет bin/vttgws"; fi
trap - INT TERM HUP
down
