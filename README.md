<div align="center">

# Native VPN

**Свой VPN на телефоне с root и раздача интернета через него или напрямую: с блокировкой рекламы, обходом блокировок и шифрованным DNS.**

[![Версия](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fraw.githubusercontent.com%2FMi-H1997%2Fvpn-tethering-ultra%2Fmain%2Fupdate.json&query=%24.version&label=%D0%B2%D0%B5%D1%80%D1%81%D0%B8%D1%8F&color=2563eb)](https://github.com/Mi-H1997/vpn-tethering-ultra/releases/latest)
[![Лицензия: GPL-3.0](https://img.shields.io/badge/%D0%BB%D0%B8%D1%86%D0%B5%D0%BD%D0%B7%D0%B8%D1%8F-GPL--3.0-blue)](LICENSE)
[![KernelSU](https://img.shields.io/badge/KernelSU-%D0%BF%D0%BE%D0%B4%D0%B4%D0%B5%D1%80%D0%B6%D0%B8%D0%B2%D0%B0%D0%B5%D1%82%D1%81%D1%8F-green)](https://kernelsu.org/)
[![Magisk](https://img.shields.io/badge/Magisk-%D0%BF%D0%BE%D0%B4%D0%B4%D0%B5%D1%80%D0%B6%D0%B8%D0%B2%D0%B0%D0%B5%D1%82%D1%81%D1%8F-green)](https://github.com/topjohnwu/Magisk)
[![APatch](https://img.shields.io/badge/APatch-%D0%BF%D0%BE%D0%B4%D0%B4%D0%B5%D1%80%D0%B6%D0%B8%D0%B2%D0%B0%D0%B5%D1%82%D1%81%D1%8F-green)](https://github.com/bmax121/APatch)
[![Android](https://img.shields.io/badge/Android-arm64%20%7C%20armv7-3ddc84?logo=android&logoColor=white)](#что-нужно)

[Скачать](https://github.com/Mi-H1997/vpn-tethering-ultra/releases/latest) ·
[Вопросы и ответы](docs/faq.md) ·
[Все настройки](docs/settings.md) ·
[История изменений](CHANGELOG.md) ·
[English](#english)

</div>

Android пускает устройства точки доступа мимо VPN: на телефоне сайт открывается, а на ноутбуке через этот телефон нет.
Модуль это исправляет. На ноутбук и телевизор ничего ставить не нужно.

## Скриншоты

<p align="center">
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/home-dark.png"><img src="docs/screenshots/home-light.png" width="19%" alt="Главная: путь трафика, режим раздачи и основные выключатели"></picture>
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/bypass-dark.png"><img src="docs/screenshots/bypass-light.png" width="19%" alt="Обход: стратегия для каждой сети и подсказка про подбор"></picture>
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/warp-dark.png"><img src="docs/screenshots/warp-light.png" width="19%" alt="Выходы: WARP и запасной, для кого и что через них идёт"></picture>
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/net-dark.png"><img src="docs/screenshots/net-light.png" width="19%" alt="DNS: сервер DoH, открывает ли он ИИ-сервисы, DNS для телефона и раздачи"></picture>
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/tools-dark.png"><img src="docs/screenshots/tools-light.png" width="19%" alt="Сервис: переподключение сети, проверка оператора и сайтов"></picture>
</p>
<p align="center"><sub>Главная · Обход · Выходы · DNS · Сервис</sub></p>

## Что умеет

- **Раздача через VPN** по Wi-Fi и USB. Если VPN сбоит, устройства не выходят в сеть мимо него.
- **Свой VPN без отдельного приложения:** ссылки vless, vmess, trojan, ss, hysteria2, socks, http, подписки, в том числе с профилями Xray, и JSON sing-box.
- **Блокировка рекламы** в своём VPN: рекламные и следящие узлы закрыты на телефоне и в раздаче. Часть рекламы в YouTube остаётся.
- **Раздача напрямую** с обходом блокировок. Для каждой сети своя стратегия.
- **Шифрованный DNS** для телефона и раздачи.
- **WARP и Firefox VPN** для сайтов, закрытых по адресу. По умолчанию выключены.
- **Скрытие раздачи:** весь трафик уходит с TTL 64, как у самого телефона.

Обход работает не у каждого оператора, и стратегию иногда приходится подбирать заново. Анонимности модуль не даёт.
[Подробно о возможностях](docs/features.md)

## Что нужно

Android 8.0 или новее, arm64 или armv7, root через KernelSU, Magisk или APatch.
[Требования к ядру и совместимость](docs/features.md#совместимость)

## Установка

1. Скачайте zip и APK из [последнего релиза](https://github.com/Mi-H1997/vpn-tethering-ultra/releases/latest).
2. Установите zip в менеджере root и перезагрузите телефон.
3. Установите приложение **Native VPN** и дайте ему root.
4. Нужен свой VPN — добавьте ссылку или подписку и нажмите кнопку на главной.
5. Включите раздачу Wi-Fi или USB как обычно.

Обновления приходят через менеджер модулей, настройки сохраняются.

**Стоял VPN Tethering Ultra?** Установите Native VPN рядом: старый модуль уйдёт при перезагрузке, серверы и настройки останутся.
Старое приложение VPN Tether удалите вручную.

## Если не работает

Посмотрите [вопросы и ответы](docs/faq.md). Не помогло — при включённой раздаче нажмите «Ещё» → «Отправить логи».
В файле видны сайты, открытые во время сбора, поэтому не выкладывайте его в открытый доступ.

## Автор и основа

Native VPN делает fennec ([Mi-H1997](https://github.com/Mi-H1997)). О неполадках пишите в
[Issues](https://github.com/Mi-H1997/vpn-tethering-ultra/issues).

Модуль основан на [VPN Tethering Ultra](https://github.com/JagKubarev/vpn-tethering-ultra), автор Kubarev: раздача, DNS,
обход блокировок, WARP и страница настроек сделаны там. В Native VPN добавлены свой VPN, приложение, блокировка рекламы и
исправления раздачи. Все изменения — в [истории](CHANGELOG.md). Автор исходного проекта к этой сборке отношения не имеет.

## Для разработчиков

Модуль собирается из папки [`module/`](module/):

```sh
cd module && zip -r ../native-vpn.zip .
```

[Приложение](app/README.md) · [Программы внутри модуля](docs/binaries.md) ·
[Компоненты и структура репозитория](docs/components.md) · [Версии](docs/versions.md)

## Лицензия

**GPL-3.0**, текст в [`LICENSE`](LICENSE). © Kubarev — исходный модуль, © 2026–2027 fennec — изменения и Native VPN. Изменённые версии можно распространять только под той же лицензией,
с исходниками и с сохранением авторства. Сторонние программы идут [под своими лицензиями](docs/components.md).

## English

A KernelSU / Magisk / APatch module for rooted Android 8.0+ (arm64, armv7). It shares the phone's connection over Wi-Fi or USB
**through a VPN** or **directly**, with DPI circumvention and encrypted DNS. A built-in VPN client accepts vless, vmess, trojan,
ss, hysteria2, socks and http links, subscriptions and sing-box JSON, and can block ad and tracker hosts. If the VPN fails, tethered devices do not bypass it.

Install the zip from [Releases](https://github.com/Mi-H1997/vpn-tethering-ultra/releases/latest) in your root manager, reboot, then
install the APK and grant it root. The interface and [documentation](docs/settings.md) are in Russian.
Native VPN by fennec is based on [VPN Tethering Ultra](https://github.com/JagKubarev/vpn-tethering-ultra) by Kubarev, licensed under GPL-3.0;
[third-party components](docs/components.md) keep their own licences.
