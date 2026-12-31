#!/bin/sh
# Проверка на ПК. Файл настроек и все временные файлы лежат в тестовом каталоге.
set -eu
cd "$(dirname "$0")/.." || exit 1
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
export VPN_TETHER_CONF="$dir/vpn.conf"
ctl() { sh module/webctl.sh "$@"; }

printf '%s\n' '# MYVPN_ENABLE=1' 'MYVPN_ENABLE=0' > "$VPN_TETHER_CONF"
ctl set MYVPN_ENABLE 1 > "$dir/first" &
first=$!
ctl set MYVPN_FALLBACK 0 > "$dir/second" &
second=$!
wait "$first"
wait "$second"
grep -qx OK "$dir/first"
grep -qx OK "$dir/second"
grep -qx MYVPN_ENABLE=1 "$VPN_TETHER_CONF"
grep -qx MYVPN_FALLBACK=0 "$VPN_TETHER_CONF"
[ "$(grep -c '^MYVPN_ENABLE=' "$VPN_TETHER_CONF")" = 1 ]
ctl unset MYVPN_FALLBACK | grep -qx OK
if grep -q '^MYVPN_FALLBACK=' "$VPN_TETHER_CONF"; then exit 1; fi

# Отказ на последнем шаге. Старый конфиг должен сохраниться целиком.
cp "$VPN_TETHER_CONF" "$dir/orig"
printf '%s\n' '#!/bin/sh' 'exit 1' > "$dir/mv"
chmod +x "$dir/mv"
export PATH="$dir:$PATH"
for op in set unset; do
    if ctl "$op" MYVPN_ENABLE 0 > "$dir/out"; then exit 1; fi
    grep -q '^ERR ' "$dir/out"
    cmp "$VPN_TETHER_CONF" "$dir/orig"
done
set -- "$dir"/vpn.conf.tmp.*
[ ! -e "$1" ]
echo OK
