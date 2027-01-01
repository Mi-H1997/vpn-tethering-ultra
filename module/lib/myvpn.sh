# shellcheck shell=sh
# lib/myvpn.sh — свой VPN модуля: ядро sing-box (bin/sing-box) под присмотром bin/vtvpn на своём tun от root, без VPN-службы
# Android. Туннель, маршруты телефона, запасной сервер — дело vtvpn; здесь — чтобы демон считал этот tun своим VPN
# (TUN_NAME, таблица, DNS) и поднимал vtvpn после загрузки телефона и после падения.
# Часть демона service.sh: подключается из него через ".", сам не запускается.
# Настройки (USER CONFIG) и общие переменные — в service.sh.

MYVPN_TUN=tun77            # имя, таблица, DNS, группа и метка — те же, что в tools/vtvpn/config.go
MYVPN_TABLE=1977
MYVPN_DNS4=172.31.77.2
MYVPN_GID=3988
MYVPN_MARK=0x400000
MYVPN_PID=/data/local/tmp/vpn_tether_vpn.pid
MYVPN_STORE=/data/adb/vpn_tether_vpn/store.json

myvpn_alive() {
    local p=""
    [ -f "$MYVPN_PID" ] && read -r p < "$MYVPN_PID" 2>/dev/null
    case "$p" in ''|*[!0-9]*) return 1 ;; esac
    case "$(tr '\0' ' ' < "/proc/$p/cmdline" 2>/dev/null)" in *vtvpn*" run "*) return 0 ;; esac
    return 1
}

# Свой VPN включён: устройство стоит, а в доли секунды, когда vtvpn пересоздаёт его под новое ядро, — жив сам vtvpn.
# Сервер молчит — тоже «включён»: раздача ждёт, а не уходит мимо
myvpn_on() { [ -d "/sys/class/net/$MYVPN_TUN" ] || myvpn_alive; }
myvpn_is_tun() { [ "$TUN_NAME" = "$MYVPN_TUN" ]; }

# Из файла, а не из переменной: кнопка в приложении (webctl vpn up) пишет настройку без перечитывания демоном
myvpn_want() { grep -qE "^[[:space:]]*MYVPN_ENABLE[[:space:]]*=[[:space:]]*[\"']?1" "$USER_CONF" 2>/dev/null; }

myvpn_sync() { [ -n "$MYVPN_BIN" ] && { "$MYVPN_BIN" sync </dev/null >/dev/null 2>&1 & }; }

# Старт демона: после загрузки телефона — поднять. Ждём tun до 3 с: первая же сборка раздачи должна пойти в него
myvpn_start() {
    local n=0
    [ -n "$MYVPN_BIN" ] || return 0
    myvpn_want || { myvpn_alive && myvpn_sync; return 0; }
    myvpn_sync
    while [ $n -lt 15 ] && [ ! -d "/sys/class/net/$MYVPN_TUN" ]; do sleep 0.2; n=$((n + 1)); done
    [ -d "/sys/class/net/$MYVPN_TUN" ] || [ ! -s "$MYVPN_STORE" ] || log "WARNING: свой VPN включён, но туннель не появился за 3 с — подробности в журнале VPN"
}

# Имя -> IPv4. Свой VPN отвечает условными адресами 198.18.0.0/15, они годны только внутри туннеля: для правил и чужих
# ядер (WARP, свой сервер) — настоящий, через DoH
host_ip4() {
    local a ca=/apex/com.android.conscrypt/cacerts
    a=$(ping -c 1 -W 2 "$1" 2>/dev/null | sed -n '1s/^PING [^(]*(\([0-9.]*\)).*/\1/p')
    case "$a" in 198.18.*|198.19.*)
        [ -d "$ca" ] || ca=/system/etc/security/cacerts
        a=$("$CURL_BIN" -s -m 5 --capath "$ca" -H 'accept: application/dns-json' "https://1.1.1.1/dns-query?name=$1&type=A" 2>/dev/null | \
            grep -oE '"data":"[0-9.]+"' | head -1 | grep -oE '[0-9.]+') ;;
    esac
    echo "$a"
}

# Раз в ~30 с: убит вместе с ядром (нехватка памяти, kill) — поднять; раз в ~15 мин — обновление подписок
myvpn_watch() {
    [ -n "$MYVPN_BIN" ] && [ -s "$MYVPN_STORE" ] || return 0
    MYVPN_TICK=$((${MYVPN_TICK:-0} + 1))
    if myvpn_want && ! myvpn_alive; then
        log "WARNING: свой VPN не работает, хотя включён — запускаю заново"
        myvpn_sync
    elif [ $((MYVPN_TICK % 30)) -eq 1 ]; then
        myvpn_sync
    fi
}
