#!/bin/sh
# Сборка module/bin/vtvpn-arm64 и vtvpn-arm. Нужен Go 1.26+; на Windows — из Git Bash.
cd "$(dirname "$0")" || exit 1
V=$(sed -n 's/^version=v//p' ../../module/module.prop | tr -d '\r')
for a in arm64 arm; do
    CGO_ENABLED=0 GOOS=linux GOARCH=$a GOARM=7 ${GO:-go} build -trimpath -buildvcs=false -ldflags "-s -w -buildid= -X main.version=$V" \
        -o "../../module/bin/vtvpn-$a" . || exit 1
done
sha256sum ../../module/bin/vtvpn-arm64 ../../module/bin/vtvpn-arm
