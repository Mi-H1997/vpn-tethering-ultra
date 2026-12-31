# shellcheck shell=sh
# lib/relay.sh — раздача через VPN-клиент, который режет «чужие» соединения (TETHER_RELAY).
# Часть демона service.sh: подключается из него через ".", сам не запускается.
#
# Часть клиентов пропускает в туннель только соединения приложений телефона: у пересланных соединений раздачи
# Android не знает владельца. 31.12 Connect (koteika3528) на стенде: «отброшено чужое соединение» — SYN клиента
# раздачи принят стеком VPN-клиента и сразу закрыт, у ноутбука «пустой ответ» и обрыв TLS; DNS при этом жив. Похоже на
# Incy у пользователя (nslookup молчит, curl https — «непредвиденная ошибка при передаче»).
#  - Признак — счётчики в mangle FORWARD: TCP раздачи с данными уходит в туннель, а из туннеля к раздаче данных нет
#    (≥4 пакетов с данными за ≥8 с с последнего ответа). Режим auto включает ретранслятор только тогда.
#  - Ретранслятор — bin/vttgws relay: TCP раздачи — REDIRECT к нему, соединение к тому же адресу открывает root
#    (VPN-клиент его пропускает) с меткой сети VPN (SO_MARK, как у netd): туннеля нет — «нет маршрута», мимо VPN не
#    уйдёт. SO_BINDTODEVICE не годится: такой сокет Connect тоже считает чужим.
#  - QUIC раздачи (UDP 443) — сразу отказ: браузер перейдёт на TCP. Другой UDP (игры, звонки) так не починить.
#  - Держится, пока тот же туннель (имя, адрес, метка); новый VPN — снова счётчики.
RELAY_PORT=18091
RELAY_LOG="/data/local/tmp/vpn_tether_relay.log"
CHAIN_RELAY_NAT="VPN_RELAY_NAT"   # nat PREROUTING: TCP раздачи -> ретранслятор
CHAIN_RELAY_IN="VPN_RELAY_IN"     # filter INPUT: порт ретранслятора — только раздача
CHAIN_RELAY_Q="VPN_RELAY_Q"       # filter FORWARD: QUIC раздачи в туннель — отказ
CHAIN_RELAY_CNT="VPN_RELAY_CNT"   # mangle FORWARD: счётчики TCP с данными
RELAY_ON=""             # подпись туннеля, для которого включён; "" — выключен
RELAY_CNT_SIG=""
RELAY_CNT_REQ=0; RELAY_CNT_REP=0; RELAY_CNT_TS=0
# uid VPN-клиентов, которым ретранслятор понадобился: при следующем их туннеле — сразу, без потерянных запросов
RELAY_UIDS_FILE="/data/adb/vpn_tether_relay_uids"
RELAY_OWNER_SIG=""; RELAY_OWNER=""

relay_owner() {   # uid владельца туннеля (dumpsys — один раз на туннель)
    [ "$1" = "$RELAY_OWNER_SIG" ] && { echo "$RELAY_OWNER"; return; }
    RELAY_OWNER=$($TIMEOUT_CMD sh -c "dumpsys connectivity 2>/dev/null" | grep -A60 "VPN CONNECTED" | grep -B5 -A40 "InterfaceName: $TUN_NAME" | \
        sed -n 's/.*OwnerUid: \([0-9][0-9]*\).*/\1/p' | head -1)
    RELAY_OWNER_SIG="$1"
    echo "$RELAY_OWNER"
}

relay_tun_sig() {   # имя|адрес|метка туннеля
    echo "$TUN_NAME|$($ip -4 -o addr show dev "$TUN_NAME" 2>/dev/null | awk '{print $4; exit}')|$(get_tun_fwmark)"
}

relay_pids() { pgrep -f "$TGWS_BIN relay" 2>/dev/null; }

relay_cnt_off() {
    local _n=0
    while [ $_n -lt 8 ] && $iptables -t mangle -D FORWARD -j "$CHAIN_RELAY_CNT" 2>/dev/null; do _n=$((_n + 1)); done
    $iptables -t mangle -F "$CHAIN_RELAY_CNT" 2>/dev/null; $iptables -t mangle -X "$CHAIN_RELAY_CNT" 2>/dev/null
    RELAY_CNT_SIG=""
}

relay_rules_off() {
    local _n=0
    while [ $_n -lt 8 ] && $iptables -t nat -D PREROUTING -j "$CHAIN_RELAY_NAT" 2>/dev/null; do _n=$((_n + 1)); done
    _n=0; while [ $_n -lt 8 ] && $iptables -D INPUT -p tcp --dport "$RELAY_PORT" -j "$CHAIN_RELAY_IN" 2>/dev/null; do _n=$((_n + 1)); done
    _n=0; while [ $_n -lt 8 ] && $iptables -D FORWARD -j "$CHAIN_RELAY_Q" 2>/dev/null; do _n=$((_n + 1)); done
    $iptables -t nat -F "$CHAIN_RELAY_NAT" 2>/dev/null; $iptables -t nat -X "$CHAIN_RELAY_NAT" 2>/dev/null
    $iptables -F "$CHAIN_RELAY_IN" 2>/dev/null; $iptables -X "$CHAIN_RELAY_IN" 2>/dev/null
    $iptables -F "$CHAIN_RELAY_Q" 2>/dev/null; $iptables -X "$CHAIN_RELAY_Q" 2>/dev/null
}

relay_down() {   # [quiet]
    local p
    relay_rules_off
    relay_cnt_off
    for p in $(relay_pids); do kill "$p" 2>/dev/null; done
    [ -n "$RELAY_ON" ] && [ "$1" != quiet ] && log "Ретранслятор раздачи выключен"
    RELAY_ON=""
}

relay_up() {   # подпись причина
    local sig="$1" mark i f
    mark=$(get_tun_fwmark)
    [ -n "$mark" ] || { log "WARNING: ретранслятор раздачи: нет метки сети VPN в правилах netd — не включаю"; return 1; }
    relay_rules_off
    for i in $(relay_pids); do kill "$i" 2>/dev/null; done
    VT_VERBOSE=$LOG_VERBOSE setsid "$TGWS_BIN" relay -listen 0.0.0.0:"$RELAY_PORT" -dev "$TUN_NAME" -mark "$mark" </dev/null >> "$RELAY_LOG" 2>&1 &
    f="/data/local/tmp/vpn_tether_relay.rules"
    {
        echo "*nat"
        echo ":$CHAIN_RELAY_NAT - [0:0]"
        for i in $DNS_STATE_IFACES; do
            # к самому телефону и локальным сетям — как было; порт 53 — у перехвата DNS (VPN_TETHER_DNS раньше нас)
            echo "-A $CHAIN_RELAY_NAT -i $i -p tcp -d 10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,100.64.0.0/10,127.0.0.0/8 -j RETURN"
            echo "-A $CHAIN_RELAY_NAT -i $i -p tcp -j REDIRECT --to-ports $RELAY_PORT"
        done
        echo "COMMIT"
        echo "*filter"
        echo ":$CHAIN_RELAY_IN - [0:0]"
        echo ":$CHAIN_RELAY_Q - [0:0]"
        echo "-A $CHAIN_RELAY_IN -i lo -j RETURN"
        for i in $DNS_STATE_IFACES; do
            echo "-A $CHAIN_RELAY_IN -i $i -j RETURN"
            echo "-A $CHAIN_RELAY_Q -i $i -p udp --dport 443 -j REJECT --reject-with icmp-port-unreachable"
        done
        echo "-A $CHAIN_RELAY_IN -j DROP"
        echo "COMMIT"
    } > "$f"
    if ! ${iptables%% *}-restore -w 2 --noflush < "$f" 2>/dev/null && ! ${iptables%% *}-restore --noflush < "$f" 2>/dev/null; then
        rm -f "$f"; relay_rules_off
        log "WARNING: ретранслятор раздачи: правила не встали"
        return 1
    fi
    rm -f "$f"
    $iptables -I INPUT 1 -p tcp --dport "$RELAY_PORT" -j "$CHAIN_RELAY_IN" 2>/dev/null
    $iptables -I FORWARD 1 -j "$CHAIN_RELAY_Q" 2>/dev/null
    $iptables -t nat -A PREROUTING -j "$CHAIN_RELAY_NAT" 2>/dev/null
    RELAY_ON="$sig"
    log "Ретранслятор раздачи включён ($2): TCP раздачи открывает телефон, метка сети VPN $mark; QUIC раздачи — отказ"
    # уже открытые соединения раздачи в туннель висят мёртвыми — снять, клиенты откроют заново через ретранслятор
    if [ -n "$CONNTRACK_BIN" ]; then
        for i in $DNS_STATE_IFACES; do
            f=$($ip -4 addr show dev "$i" 2>/dev/null | awk '/inet /{print $2; exit}')
            [ -n "$f" ] && "$CONNTRACK_BIN" -D -p tcp --orig-src "$f" >/dev/null 2>&1
        done
    fi
    return 0
}

# из цикла (после dns_vpn_guard): раздача через VPN — счётчики, при «режет» — ретранслятор
tether_relay_guard() {
    local sig cnt req rep now i
    if [ "$DNS_STATE_MODE" != vpn ] || [ -z "$DNS_STATE_IFACES" ] || [ -z "$TGWS_BIN" ] || [ "$TETHER_RELAY" = 0 ] || myvpn_is_tun || ! vpn_up_now; then
        # своему VPN ретранслятор не нужен: раздачу от приложений телефона он не отличает
        { [ -n "$RELAY_ON" ] || [ -n "$RELAY_CNT_SIG" ]; } && relay_down
        return 0
    fi
    sig="$(relay_tun_sig)|$DNS_STATE_IFACES"
    if [ -n "$RELAY_ON" ]; then
        if [ "$RELAY_ON" != "$sig" ]; then
            log "Ретранслятор раздачи: туннель или раздача сменились — снова проверяю, нужен ли он"
            relay_down quiet
            return 0
        fi
        # процесс умер или правила снесли (netd) — поднять заново
        if [ -z "$(relay_pids)" ] || ! $iptables -t nat -C PREROUTING -j "$CHAIN_RELAY_NAT" 2>/dev/null; then
            relay_up "$sig" "восстановление"
        fi
        return 0
    fi
    if [ "$TETHER_RELAY" = 1 ]; then
        relay_cnt_off
        relay_up "$sig" "TETHER_RELAY=1"
        return 0
    fi
    i=$(relay_owner "$sig")
    if [ -n "$i" ] && grep -qx "$i" "$RELAY_UIDS_FILE" 2>/dev/null; then
        relay_cnt_off
        relay_up "$sig" "этому VPN-клиенту (uid $i) он уже был нужен"
        return 0
    fi
    now=$(date +%s)
    if [ "$sig" != "$RELAY_CNT_SIG" ] || ! $iptables -t mangle -C FORWARD -j "$CHAIN_RELAY_CNT" 2>/dev/null; then
        relay_cnt_off
        $iptables -t mangle -N "$CHAIN_RELAY_CNT" 2>/dev/null
        for i in $DNS_STATE_IFACES; do
            $iptables -t mangle -A "$CHAIN_RELAY_CNT" -i "$i" -o "$TUN_NAME" -p tcp -m length --length 120:65535 -j RETURN 2>/dev/null
            $iptables -t mangle -A "$CHAIN_RELAY_CNT" -i "$TUN_NAME" -o "$i" -p tcp -m length --length 120:65535 -j RETURN 2>/dev/null
        done
        $iptables -t mangle -I FORWARD 1 -j "$CHAIN_RELAY_CNT" 2>/dev/null || return 0
        RELAY_CNT_SIG="$sig"; RELAY_CNT_REQ=0; RELAY_CNT_REP=0; RELAY_CNT_TS=$now
        return 0
    fi
    # нечётные строки — к туннелю, чётные — из него (по паре на интерфейс раздачи)
    cnt=$($iptables -t mangle -L "$CHAIN_RELAY_CNT" -nvx 2>/dev/null | awk '$3 == "RETURN" { if (n++ % 2) r += $1; else q += $1 } END { print q + 0, r + 0 }')
    set -- $cnt
    req=${1:-0}; rep=${2:-0}
    if [ "$rep" != "$RELAY_CNT_REP" ]; then
        RELAY_CNT_REQ=$req; RELAY_CNT_REP=$rep; RELAY_CNT_TS=$now
        return 0
    fi
    [ $((req - RELAY_CNT_REQ)) -ge 4 ] && [ $((now - RELAY_CNT_TS)) -ge 8 ] || return 0
    relay_cnt_off
    relay_up "$sig" "VPN не отвечает на TCP раздачи: $((req - RELAY_CNT_REQ)) пакетов с данными за $((now - RELAY_CNT_TS)) с, ответов нет" || return 0
    i=$(relay_owner "$sig")
    [ -n "$i" ] && { grep -qx "$i" "$RELAY_UIDS_FILE" 2>/dev/null || echo "$i" >> "$RELAY_UIDS_FILE"; }
}
