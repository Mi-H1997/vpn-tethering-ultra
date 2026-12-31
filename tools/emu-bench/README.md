# Стенд на эмуляторе Android (x86_64)

Проверка DNS и правил модуля без телефона: эмулятор Android 16 (`system-images;android-36;google_apis;x86_64`,
в нём есть `adb root`), настоящий VPN Android (sing-box, `tun0` и DNS VPN `172.19.0.2`) и имитация точки доступа:
`wlan1` и клиент `192.168.43.2` в отдельном netns, правило `iif wlan1 lookup eth0`, MASQUERADE и FORWARD как у netd.
Настоящий SoftAP в образе эмулятора не включается (`cmd wifi start-softap` → state 11, disabled).

## Подготовка (один раз)

1. AVD: `avdmanager create avd -n VT_Test_API36 -k "system-images;android-36;google_apis;x86_64" -d pixel_6`,
   запуск `emulator -avd VT_Test_API36 -port 5556 -no-snapshot`, затем `adb -s emulator-5556 root`.
2. x86_64-бинарники в одну папку (статические ARM-бинарники модуля под трансляцией NDK падают):
   `dnsproxy` (AdguardTeam/dnsproxy v0.86.0 linux-amd64), `nfqws2` (bol-van/zapret2 v1.0.8,
   `binaries/android-x86_64`), `vtgid` (`gcc -O2 -D_GNU_SOURCE -static tools/vtgid/vtgid.c` в WSL),
   `conntrack` (`build_conntrack_x86.sh` в WSL по тарболам `third_party/conntrack`, нужны bison и flex),
   `busybox` (`lib/x86_64/libbusybox.so` из APK Magisk).
3. `sh tools/emu-bench/install.sh <папка>` — модуль в `/data/adb/modules/vpn-to-hotspot-usb`, скрипты в `/data/local/tmp`.
4. На эмуляторе: `sh /data/local/tmp/tether_up.sh` (клиент раздачи), sing-box (SFA x86_64) с профилем
   `singbox-vpn.json` (импорт: `sing-box://import-remote-profile?url=…`, конфиг отдать с ПК, эмулятор видит его как 10.0.2.2).
5. Демон: `sh /data/local/tmp/restart.sh` — запускает `service.sh` по полному пути, как менеджер
   (с относительным путём `MODULE_DIR="."`, и модуль принимает сам себя за «чужой модуль TTL»).

## Проверки

- `ptest.sh` — DNS и HTTPS с телефона (uid shell 2000 + inet: у приложений, которые не запущены, сети нет).
- `ctest.sh` — DNS клиента раздачи к адресу точки и к 8.8.8.8, HTTPS по полученному адресу.
- `mon.sh` — каждые 2–3 с DNS клиента и телефона в `/data/local/tmp/mon.log` (держать открытым `adb shell`).
- `scen.sh` (на ПК) — сценарий шагами: `sh scen.sh t_on w25 test vpn_on w20 test log`
  (`vpn_on|vpn_off` — кнопкой sing-box через uiautomator, `t_on|t_off` — раздача, `wN` — пауза, `log` — хвост журнала).

## Результат 16.12.2026 (v3.29.0, Android 16, sing-box 1.14.9)

Все четыре сочетания (VPN да/нет × раздача да/нет) и переходы между ними: DNS и HTTPS у телефона и клиента в порядке.
У клиента DNS пропадает только на пересборку при смене режима (~5–8 с, kill-switch), скачивание 30 МБ за 74 с через
VPN — без обрыва. Жалоба «нет DNS у устройств / с выключенной раздачей падает DNS VPN» на стенде не воспроизвелась —
нужен лог и VPN-клиент того, у кого она есть.

## Результат 31.12.2026 (v3.31.0-dns1, VPN через прокси на ПК)

Аплинк эмулятора теперь `wlan0` (netsim Wi-Fi), скрипты выбирают `eth0`/`wlan0` сами. VPN — sing-box с `socks`
на xray ПК (`10.0.2.2:10808`, «подключения из LAN» в клиенте ПК), DNS VPN `172.19.0.2`, удалённый DNS по TCP
через прокси; второй профиль — FakeIP (`198.18.0.2`), как у Incy. Профиль подменяется прямо в
`/data/data/io.nekohasekai.sfa/files/{configs/1.json,configuration.json}` (root), без импорта.
Имитация «DNS VPN не отвечает раздаче»: `iptables -t mangle -I PREROUTING 1 -i tun0 -p udp --sport 53 -m conntrack
--ctorigsrc 192.168.43.0/24 -j DROP` (DROP в FORWARD не годится — поток не попадает в conntrack).
v3.31.0: клиент без DNS, телефон в порядке. v3.31.0-dns1: через ~12 с раздача на DoH через туннель, DNS 0,1–0,2 с.
Первый запрос busybox `nslookup` к адресу точки долгий (1–3 с) — он ещё спрашивает PTR сервера, это не модуль.

## Приложение и свой VPN на стенде (31.12.2026, v3.31.0-fork4)

- Штатный `su` образа пускает только adb. Для приложения — `su/` (`GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build`): от root
  `su daemon &`, `setenforce 0`, `mount -t tmpfs tmpfs /debug_ramdisk` и положить туда `su`. Не ставьте его вместо `/system/xbin/su`:
  модуль сам зовёт `su -g`. Только для стенда: root получает любое приложение.
- `sing-box` и `vtvpn` под x86_64 — в папку бинарников, `install.sh` кладёт их как `*-arm64`. Для подбора стратегий скопируйте
  `nfqws2-arm64` ещё и в `nfqws2-arm`: `x86_64` подбор считает 32-битным ARM.
- Прокси эмулятора ломает раздробленный ClientHello и HTTP к `10.0.2.2` — тестовый сервер подключайте через `adb reverse` и `127.0.0.1`.
- Проверено: все страницы приложения, QR (показать и прочитать с картинки), подписка с остатком и сроком, плитка, смена режима
  раздачи, блокировка клиента, запасной сервер и возврат. Камера эмулятора кода не показывает: разбор кадра с неё не проверен.
