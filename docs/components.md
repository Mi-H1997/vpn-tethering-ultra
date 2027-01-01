# Сторонние компоненты и благодарности

Модуль опирается на работу других открытых проектов. В `module/bin/` лежат их готовые
бинарники, лицензии и источники — рядом (`*.LICENSE`, `*.SOURCE`, с контрольными суммами).

| Компонент | Версия | Проект | Лицензия |
|---|---|---|---|
| `nfqws2` | zapret2 v1.0.9, своя сборка с одной правкой ([`tools/nfqws2-build`](../tools/nfqws2-build)) | [bol-van/zapret2](https://github.com/bol-van/zapret2) | MIT ([`zapret2/LICENSE`](../module/zapret2/LICENSE), источники — [`zapret2/SOURCE.txt`](../module/zapret2/SOURCE.txt)) |
| Lua, подделки, стратегии nfqws2 | из nfqws2-android v3.0.0 и v3.1.1 | [Dea1hwa1cher/nfqws2-android](https://github.com/Dea1hwa1cher/nfqws2-android), [kinlay0/zapret2-discord-youtube-strats](https://github.com/kinlay0/zapret2-discord-youtube-strats); авторы стратегий — [`meta.tsv`](../module/zapret2/strategies/meta.tsv) | MIT |
| `sing-box` (свой VPN) | 1.14.13, своя сборка без правок ([`tools/sing-box`](../tools/sing-box)) | [SagerNet/sing-box](https://github.com/SagerNet/sing-box) | GPL-3.0 ([`sing-box.LICENSE`](../module/bin/sing-box.LICENSE), [`sing-box.SOURCE`](../module/bin/sing-box.SOURCE)) |
| `vtfox` (клиент Firefox VPN) | свой | [`tools/vtfox`](../tools/vtfox), порядок обмена — из fxpool-proxy, QUIC — [quic-go](https://github.com/quic-go/quic-go) 0.60.0 | GPL-3.0; fxpool-proxy и quic-go — MIT ([`vtfox.LICENSE`](../module/bin/vtfox.LICENSE)) |
| `hev-socks5-tproxy` | 2.15.0 | [heiher/hev-socks5-tproxy](https://github.com/heiher/hev-socks5-tproxy) | MIT ([`hev-socks5-tproxy.LICENSE`](../module/bin/hev-socks5-tproxy.LICENSE)) |
| `curl` (запасной, если в прошивке нет своего) | 8.23.0 с OpenSSL 3.6.5, ngtcp2 1.26.0, nghttp3 1.19.0 | [curl](https://github.com/curl/curl), [OpenSSL](https://github.com/openssl/openssl) | curl ([`curl.LICENSE`](../module/bin/curl.LICENSE)), Apache-2.0 ([`openssl.LICENSE`](../module/bin/openssl.LICENSE)), MIT ([`ngtcp2.LICENSE`](../module/bin/ngtcp2.LICENSE), [`nghttp3.LICENSE`](../module/bin/nghttp3.LICENSE)) |
| `dnsproxy` | v0.87.1 | [AdguardTeam/dnsproxy](https://github.com/AdguardTeam/dnsproxy) | Apache-2.0 ([`dnsproxy.LICENSE`](../module/bin/dnsproxy.LICENSE)) |
| `conntrack` | v1.4.8 (статическая сборка) | conntrack-tools, [netfilter.org](https://www.netfilter.org/projects/conntrack-tools/) | GPL-2.0 ([`conntrack.LICENSE`](../module/bin/conntrack.LICENSE); рецепт сборки — [`conntrack.SOURCE`](../module/bin/conntrack.SOURCE), исходники — [`third_party/conntrack/`](../third_party/conntrack/)) |
| `amneziawg-go` | v3.1.20260828 | [amnezia-vpn/amneziawg-go](https://github.com/amnezia-vpn/amneziawg-go) | MIT ([`amneziawg-go.LICENSE`](../module/bin/amneziawg-go.LICENSE); Go — [`golang.LICENSE`](../module/bin/golang.LICENSE)) |
| `awg` | из amneziawg-tools v3.1.20260812 | [amnezia-vpn/amneziawg-tools](https://github.com/amnezia-vpn/amneziawg-tools) | GPL-2.0 ([`awg.LICENSE`](../module/bin/awg.LICENSE); сборка — [`amneziawg.SOURCE`](../module/bin/amneziawg.SOURCE), исходники — [`third_party/amneziawg/`](../third_party/amneziawg/)) |
| `usque` | v4.2.1 (armv7 — своя сборка, [`tools/usque`](../tools/usque)) | [Diniboy1123/usque](https://github.com/Diniboy1123/usque) | MIT ([`usque.LICENSE`](../module/bin/usque.LICENSE), [`usque.SOURCE`](../module/bin/usque.SOURCE)) |

Свои небольшие программы (GPL-3.0): [`vtvpn`](../tools/vtvpn/) — серверы, подписки и сторож своего VPN, [`vtqrace`](../tools/vtqrace/) и [`vtrace`](../tools/vtrace/) — гонки соединений к видеосерверам YouTube, [`vtpoke`](../tools/vtpoke/) — пустой ACK
в притихшие соединения, [`vtswap`](../tools/vtswap/) — подмена портов в сбои Instagram и WhatsApp, [`vtgid`](../tools/vtgid/) — запуск команд с нужной группой.

**Что делает каждый файл, когда запускается, куда ходит и как сверить его сумму — в [docs/binaries.md](binaries.md).**

Спасибо авторам zapret и zapret2 (bol-van), nfqws2-android (Dea1hwa1cher), kinlay0 и авторам стратегий из `meta.tsv`, dnsproxy (AdGuard), AmneziaWG (Amnezia), usque (Diniboy1123), hev-socks5-tproxy (heiher), curl и netfilter. Некоторые идеи подбора
стратегий взяты из ZDT-D, byedpi (`--auto`) и zapret2 (circular), как указано в журнале
изменений. Спасибо участникам темы на 4PDA за тесты на своих устройствах и сетях.

## Структура репозитория

| Путь | Что там |
|---|---|
| [`module/`](../module/) | Сам модуль — из этой папки собирается zip |
| [`module/dns/ads.srs`](../module/dns/ads.SOURCE) | Список рекламных узлов: SagerNet/sing-geosite (GPL-3.0), исходные данные v2fly/domain-list-community (MIT) |
| [`app/`](../app/) | Приложение «Native VPN»: свой VPN, раздача и все страницы модуля (Android 8+) |
| [`docs/settings.md`](settings.md) | Справочник: все настройки, устройство обхода DPI и DNS, файлы и логи |
| [`docs/binaries.md`](binaries.md) | Программы внутри модуля: зачем каждая, откуда, лицензии и контрольные суммы |
| [`docs/doh-servers.md`](doh-servers.md) | Каталог DoH-серверов |
| [`docs/screenshots/`](screenshots/), [`docs/webui/`](webui/) | Скриншоты WebUI |
| [`third_party/conntrack/`](../third_party/conntrack/), [`third_party/amneziawg/`](../third_party/amneziawg/) | Исходники `conntrack` и AmneziaWG (GPL), в модуль не входят |
| [`measurements/`](../measurements/) | Замеры на живых сетях, по которым принимались решения |
| [`tools/`](../tools/) | Исходники своих программ, стенды и скрипты замеров для разработки, в модуль не входят |
| [`CHANGELOG.md`](../CHANGELOG.md) | Полная история изменений |
| [`update.json`](../update.json), [`update-changelog.md`](../update-changelog.md) | Обновление через менеджер модулей |
