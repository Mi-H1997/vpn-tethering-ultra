#!/bin/sh
# Сборка module/bin/sing-box-arm64 и sing-box-arm из исходников SagerNet/sing-box, код без правок. Нужен Go 1.26+ и git;
# на Windows — из Git Bash.
#   sh tools/sing-box/build.sh [каталог с готовым клоном]
# Набор возможностей меньше, чем в официальной сборке: только то, что умеет разбирать vtvpn (VLESS, VMess, Trojan, Shadowsocks,
# Hysteria2, TUIC, AnyTLS, SOCKS, HTTP; QUIC, uTLS, REALITY). Без Tailscale, WireGuard, NaiveProxy (cronet) и ACME — 42 МБ вместо 74.
V=1.14.13
D=$(cd "$(dirname "$0")/../.." && pwd) || exit 1
S=$1
if [ -z "$S" ]; then
    S=$(mktemp -d)/sing-box
    git clone -q --depth 1 -b "v$V" https://github.com/SagerNet/sing-box "$S" || exit 1
fi
cd "$S" || exit 1
for a in arm64 arm; do
    CGO_ENABLED=0 GOOS=linux GOARCH=$a GOARM=7 ${GO:-go} build -trimpath -buildvcs=false \
        -tags "with_gvisor,with_quic,with_utls,with_clash_api,badlinkname,tfogo_checklinkname0" \
        -ldflags "-s -w -buildid= -checklinkname=0 -X github.com/sagernet/sing-box/constant.Version=$V" \
        -o "$D/module/bin/sing-box-$a" ./cmd/sing-box || exit 1
done
sha256sum "$D/module/bin/sing-box-arm64" "$D/module/bin/sing-box-arm"
