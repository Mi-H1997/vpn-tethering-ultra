# shellcheck shell=sh
# lib/tgws.sh — Telegram (приложения телефона и раздачи) напрямую через веб-фронтенд 149.154.167.220 (TG_WS).
# Часть демона service.sh: подключается из него через ".", сам не запускается.
#
# Адреса ДЦ Telegram ТСПУ закрывает, а фронтенд веб-версии (149.154.167.220, имена kwsN.web.telegram.org) в части
# сетей открыт — чаще на домашнем Wi-Fi, чем на мобильном. Веб-клиент ходит к ДЦ через WebSocket на нём; так же
# tg-ws-proxy (Flowseal), но тот — прокси, который надо прописать в Telegram. Здесь прозрачно: TCP к сетям ДЦ —
# REDIRECT на bin/vttgws, он снимает обфускацию приложения (obfuscated2 без секрета) и несёт поток в WebSocket.
#  - На каждой сети сначала проверка (vttgws probe: req_pq_multi к каждому ДЦ через фронтенд, ответ resPQ). В
#    REDIRECT — сети только тех ДЦ, что ответили; остальное Telegram идёт как раньше (WARP, Firefox VPN, напрямую).
#  - Только без VPN (VPN поднят — правила снимаются, процесс остаётся), только IPv4 и TCP: звонков (UDP) нет.
#  - vttgws — root с группой TGWS_GID: мимо своего же REDIRECT; WARP root не трогает (uid 0-9999 — мимо).
#  - Ошибки фронтенда в журнале vttgws (фронтенд закрыли посреди сеанса) — сразу новая проверка; не прошла —
#    правила снимаются, Telegram возвращается на прежний путь.
#  - Судим и по настоящим сеансам приложения (vttgws пишет итог каждого: SESS OK/BAD): проба мала и проходит там,
#    где ТСПУ режет соединение позже (~16 КБ). Заморозки подряд — на этой сети выключаем на 30 мин.
TGWS_PORT=18090
TGWS_LOG="/data/local/tmp/vpn_tether_tgws.log"
TGWS_PROBE_OUT="/data/local/tmp/vpn_tether_tgws.probe"
CHAIN_TGWS_OUT="VPN_TGWS_OUT"   # nat OUTPUT: приложения телефона
CHAIN_TGWS_PRE="VPN_TGWS_PRE"   # nat PREROUTING: раздача
CHAIN_TGWS_IN="VPN_TGWS_IN"     # filter INPUT: порт vttgws — только lo и раздача
TGWS_STATE="off"        # off | probing | on | fail
TGWS_DCS=""             # ДЦ, ответившие через фронтенд
TGWS_RULES_SIG=""       # что стоит: ДЦ|раздача; "" — правил нет
TGWS_NET=""             # сеть последней проверки
TGWS_PROBE_TS=0
TGWS_PROBE_PID=""
TGWS_SU_G=""
TGWS_LOG_SEEN=0
TGWS_BAD_N=0            # замерзших сеансов подряд (SESS BAD), хороший сеанс обнуляет
TGWS_HOLD_UNTIL=0       # после заморозок настоящих сеансов — не пробовать до этого времени (та же сеть)
TGWS_FAIL_NET=""        # сеть, где неудача уже в журнале (повторы раз в 10 мин — молча)

# Сети ДЦ (IPv4) — по dc_options клиентов и cidr.txt Telegram. 149.154.167.0/24 — общая у ДЦ 2 и 4 (.91/.92 — ДЦ 4):
# в REDIRECT, если ответил хоть один, ДЦ разберёт vttgws по заголовку приложения или адресу
tgws_nets() {   # ДЦ...
    local d
    for d in "$@"; do
        case "$d" in
            1) echo 149.154.175.0/26 ;;
            2|4) echo 149.154.167.0/24 ;;
            3) echo 149.154.175.64/26 ;;
            5) echo 149.154.171.0/24; echo 91.108.56.0/22 ;;
        esac
        [ "$d" = 4 ] && { echo 149.154.164.0/23; echo 149.154.166.0/24; }
    done | sort -u
}

tgws_pids() {
    local p
    for p in $(pgrep -f "$TGWS_BIN run" 2>/dev/null); do echo "$p"; done
}

tgws_su_init() {
    [ -z "$TGWS_SU_G" ] || return 0
    TGWS_SU_G=0
    [ -n "$SUG_CMD" ] && $SUG_CMD "$TGWS_GID" -c true >/dev/null 2>&1 && TGWS_SU_G=1
    [ "$TGWS_SU_G" = 1 ] || log "WARNING: Telegram через фронтенд: нет ни su -g, ни bin/vtgid — выключено (без своей группы vttgws попал бы в свой же REDIRECT)"
}

tgws_exec() {   # команда — в группе TGWS_GID
    $SUG_CMD "$TGWS_GID" -c "exec $TGWS_BIN $1"
}

tgws_wanted() {
    [ "$TG_WS" = 1 ] && [ "$VT_PAUSE" != 1 ] && [ -n "$TGWS_BIN" ] || return 1
    # VPN поднят — снимаем (Telegram и так в туннеле)
    vpn_up_now && return 1
    [ -n "$LAST_WAN_IFACE" ] && ! wan_gone || return 1
    # белые списки или TCP напрямую мёртв (всё через WARP) — фронтенд тоже не откроется
    [ "$ZAPRET_WL" = 1 ] && return 1
    [ "$WARP_TD" = 1 ] && return 1
    return 0
}

tgws_rules_off() {
    local _n=0 c
    while [ $_n -lt 8 ] && $iptables -t nat -D OUTPUT -j "$CHAIN_TGWS_OUT" 2>/dev/null; do _n=$((_n + 1)); done
    _n=0; while [ $_n -lt 8 ] && $iptables -t nat -D PREROUTING -j "$CHAIN_TGWS_PRE" 2>/dev/null; do _n=$((_n + 1)); done
    _n=0; while [ $_n -lt 8 ] && $iptables -D INPUT -p tcp --dport "$TGWS_PORT" -j "$CHAIN_TGWS_IN" 2>/dev/null; do _n=$((_n + 1)); done
    for c in "$CHAIN_TGWS_OUT" "$CHAIN_TGWS_PRE"; do
        $iptables -t nat -F "$c" 2>/dev/null; $iptables -t nat -X "$c" 2>/dev/null
    done
    $iptables -F "$CHAIN_TGWS_IN" 2>/dev/null; $iptables -X "$CHAIN_TGWS_IN" 2>/dev/null
    [ -n "$TGWS_RULES_SIG" ] && log "Telegram через фронтенд: правила сняты"
    TGWS_RULES_SIG=""
}

tgws_rules_on() {   # интерфейсы раздачи
    local sig="$TGWS_DCS|$*" n i f
    [ "$sig" = "$TGWS_RULES_SIG" ] && $iptables -t nat -C OUTPUT -j "$CHAIN_TGWS_OUT" 2>/dev/null && return 0
    tgws_rules_off
    f="/data/local/tmp/vpn_tether_tgws.rules"
    {
        echo "*nat"
        echo ":$CHAIN_TGWS_OUT - [0:0]"
        echo ":$CHAIN_TGWS_PRE - [0:0]"
        # сам vttgws и всё, что не приложение (root, система), — мимо
        echo "-A $CHAIN_TGWS_OUT -m owner --gid-owner $TGWS_GID -j RETURN"
        echo "-A $CHAIN_TGWS_OUT -m owner --uid-owner 0-9999 -j RETURN"
        # shellcheck disable=SC2086
        for n in $(tgws_nets $TGWS_DCS); do
            echo "-A $CHAIN_TGWS_OUT -p tcp -d $n -j REDIRECT --to-ports $TGWS_PORT"
            for i in "$@"; do echo "-A $CHAIN_TGWS_PRE -i $i -p tcp -d $n -j REDIRECT --to-ports $TGWS_PORT"; done
        done
        echo "COMMIT"
        echo "*filter"
        echo ":$CHAIN_TGWS_IN - [0:0]"
        echo "-A $CHAIN_TGWS_IN -i lo -j RETURN"
        for i in "$@"; do echo "-A $CHAIN_TGWS_IN -i $i -j RETURN"; done
        echo "-A $CHAIN_TGWS_IN -j DROP"
        echo "COMMIT"
    } > "$f"
    if ! ${iptables%% *}-restore -w 2 --noflush < "$f" 2>/dev/null && ! ${iptables%% *}-restore --noflush < "$f" 2>/dev/null; then
        rm -f "$f"
        log "WARNING: Telegram через фронтенд: правила не встали"
        tgws_rules_off
        return 1
    fi
    rm -f "$f"
    $iptables -I INPUT 1 -p tcp --dport "$TGWS_PORT" -j "$CHAIN_TGWS_IN" 2>/dev/null
    $iptables -t nat -A OUTPUT -j "$CHAIN_TGWS_OUT" 2>/dev/null
    $iptables -t nat -A PREROUTING -j "$CHAIN_TGWS_PRE" 2>/dev/null
    TGWS_RULES_SIG="$sig"
    log "Telegram через фронтенд $TG_WS_FRONT: ДЦ $TGWS_DCS, телефон$([ -n "$*" ] && echo " и раздача ($*)")"
    # открытые соединения приложения к этим ДЦ (через WARP или висящие напрямую) — закрыть, переподключится сюда
    [ -n "$CONNTRACK_BIN" ] && for n in $(tgws_nets $TGWS_DCS); do
        "$CONNTRACK_BIN" -D -p tcp --orig-dst "$n" >/dev/null 2>&1
    done
    return 0
}

tgws_down() {   # [quiet]
    tgws_rules_off
    local p
    for p in $(tgws_pids); do kill "$p" 2>/dev/null; done
    [ -n "$TGWS_PROBE_PID" ] && kill "$TGWS_PROBE_PID" 2>/dev/null
    TGWS_PROBE_PID=""
    [ "$TGWS_STATE" != off ] && [ "$1" != quiet ] && log "Telegram через фронтенд: выключен"
    TGWS_STATE="off"; TGWS_DCS=""; TGWS_NET=""
}

tgws_probe_start() {
    TGWS_PROBE_TS=$(date +%s)
    TGWS_NET="$LAST_WAN_IFACE|$NET_KEY"
    rm -f "$TGWS_PROBE_OUT"
    ( tgws_exec "probe -front $TG_WS_FRONT -dc 1,2,3,4,5 -timeout 6s" > "$TGWS_PROBE_OUT.tmp" 2>&1
      mv -f "$TGWS_PROBE_OUT.tmp" "$TGWS_PROBE_OUT" ) </dev/null >/dev/null 2>&1 &
    TGWS_PROBE_PID=$!
    TGWS_STATE="probing"
}

# из цикла: проверка на новой сети, раз в 30 мин (работает) или 10 мин (нет), и после ошибок фронтенда
tgws_reconcile() {
    local now dcs sz ok bad
    if ! tgws_wanted; then
        [ "$TGWS_STATE" = off ] && return 0
        # VPN поднят / сети нет: правила снимаем, проверку заново на следующей сети
        tgws_rules_off
        [ -n "$TGWS_PROBE_PID" ] && kill "$TGWS_PROBE_PID" 2>/dev/null
        TGWS_PROBE_PID=""; TGWS_STATE="off"; TGWS_NET=""
        [ "$TG_WS" = 1 ] && [ "$VT_PAUSE" != 1 ] || tgws_down
        return 0
    fi
    tgws_su_init
    [ "$TGWS_SU_G" = 1 ] || return 0
    now=$(date +%s)
    # vttgws: один на всё время, слушает и при снятых правилах
    if [ -z "$(tgws_pids)" ]; then
        : > "$TGWS_LOG"; TGWS_LOG_SEEN=0
        setsid $SUG_CMD "$TGWS_GID" -c "VT_VERBOSE=$LOG_VERBOSE exec $TGWS_BIN run -listen 0.0.0.0:$TGWS_PORT -front $TG_WS_FRONT" </dev/null >> "$TGWS_LOG" 2>&1 &
        [ "$TGWS_STATE" = on ] && log "WARNING: Telegram через фронтенд: vttgws не работал — запущен снова"
    fi
    case "$TGWS_STATE" in
        probing)
            [ -f "$TGWS_PROBE_OUT" ] || {
                [ $((now - TGWS_PROBE_TS)) -lt 60 ] && return 0
                kill "$TGWS_PROBE_PID" 2>/dev/null; echo "проверка зависла" > "$TGWS_PROBE_OUT"; }
            TGWS_PROBE_PID=""
            dcs=$(awk '$2 == "OK" { sub(/^DC/, "", $1); printf "%s%s", (n++ ? " " : ""), $1 }' "$TGWS_PROBE_OUT")
            if [ -n "$dcs" ]; then
                [ "$dcs" != "$TGWS_DCS" ] || [ -z "$TGWS_RULES_SIG" ] && \
                    log "Telegram через фронтенд $TG_WS_FRONT: отвечают ДЦ $dcs ($(awk '$2 == "OK" {printf "%s%s %s мс", (n++ ? ", " : ""), $1, $3}' "$TGWS_PROBE_OUT"))"
                TGWS_DCS="$dcs"; TGWS_STATE="on"; TGWS_FAIL_NET=""
            else
                [ -n "$TGWS_RULES_SIG" ] || [ "$TGWS_FAIL_NET" != "$TGWS_NET" ] && \
                    log "WARNING: Telegram через фронтенд $TG_WS_FRONT: не отвечает ($(head -n 1 "$TGWS_PROBE_OUT" | cut -c1-120)) — Telegram как раньше, повтор через 10 мин"
                TGWS_DCS=""; TGWS_STATE="fail"; TGWS_FAIL_NET="$TGWS_NET"
                tgws_rules_off
            fi
            TGWS_LOG_SEEN=$(wc -c < "$TGWS_LOG" 2>/dev/null || echo 0) ;;
        off)
            tgws_probe_start
            return 0 ;;
        fail)
            if [ "$LAST_WAN_IFACE|$NET_KEY" != "$TGWS_NET" ] || { [ $((now - TGWS_PROBE_TS)) -ge 600 ] && [ "$now" -ge "$TGWS_HOLD_UNTIL" ]; }; then
                TGWS_HOLD_UNTIL=0; tgws_probe_start
            fi
            return 0 ;;
        on)
            if [ "$LAST_WAN_IFACE|$NET_KEY" != "$TGWS_NET" ] || [ $((now - TGWS_PROBE_TS)) -ge 1800 ]; then
                tgws_probe_start; return 0
            fi
            # Новое в журнале vttgws. Метки латиницей: toybox grep кириллицу в журнале не находит (31.12, стенд)
            sz=$(wc -c < "$TGWS_LOG" 2>/dev/null || echo 0)
            [ "$sz" -lt "$TGWS_LOG_SEEN" ] 2>/dev/null && TGWS_LOG_SEEN=0
            if [ "$sz" -gt "$TGWS_LOG_SEEN" ] 2>/dev/null; then
                tail -c $((sz - TGWS_LOG_SEEN)) "$TGWS_LOG" 2>/dev/null > "$TGWS_LOG.new"
                TGWS_LOG_SEEN=$sz
                # Итоги настоящих сеансов приложения (SESS): проба req_pq — сотни байт, а ТСПУ режет и дальше, на ~16 КБ.
                # Сеанс с ответами от 64 КБ — фронтенд возит (счёт заморозок с нуля); 3 заморозки подряд без
                # единого хорошего — на этой сети снимаем на 30 мин, Telegram как раньше
                ok=$(grep -c "SESS OK" "$TGWS_LOG.new"); bad=$(grep -c "SESS BAD" "$TGWS_LOG.new")
                [ "$ok" -gt 0 ] && TGWS_BAD_N=0
                TGWS_BAD_N=$((TGWS_BAD_N + bad))
                if [ "$ok" = 0 ] && [ "$TGWS_BAD_N" -ge 3 ]; then
                    log "Telegram через фронтенд $TG_WS_FRONT: настоящие сеансы замирают ($TGWS_BAD_N подряд, ответ меньше 24 КБ и встал) — на этой сети выключаю на 30 мин, Telegram как раньше"
                    rm -f "$TGWS_LOG.new"
                    TGWS_BAD_N=0; TGWS_DCS=""; TGWS_STATE="fail"; TGWS_FAIL_NET="$TGWS_NET"
                    TGWS_HOLD_UNTIL=$((now + 1800))
                    tgws_rules_off
                    return 0
                fi
                # ошибки фронтенда — проверить сейчас (не чаще раза в минуту)
                if [ $((now - TGWS_PROBE_TS)) -ge 60 ] && grep -q "FRONTERR" "$TGWS_LOG.new"; then
                    rm -f "$TGWS_LOG.new"
                    tgws_probe_start; return 0
                fi
                rm -f "$TGWS_LOG.new"
            fi
            [ "$sz" -gt 524288 ] 2>/dev/null && { tail -c 65536 "$TGWS_LOG" > "$TGWS_LOG.tmp"; cat "$TGWS_LOG.tmp" > "$TGWS_LOG"; rm -f "$TGWS_LOG.tmp"; TGWS_LOG_SEEN=0; } ;;
    esac
    [ "$TGWS_STATE" = on ] || return 0
    # раздача — только если режим «напрямую» (при VPN сюда не доходим); без раздачи — только телефон
    # shellcheck disable=SC2086
    tgws_rules_on $LAST_TETHER_IFACES
}
