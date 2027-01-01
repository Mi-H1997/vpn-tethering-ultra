# Native VPN — приложение модуля

Управляет модулем Native VPN через root на KernelSU, Magisk и APatch, Android 8.0+. Нужен модуль
не старее 1.0.0. Со старым модулем VPN Tethering Ultra приложение не работает.

| Страница | Что на ней |
|---|---|
| VPN | Кнопка, время, скорость и объём, задержка; текущий сервер и раздача |
| Серверы | Свои серверы и подписки: задержка, «Поделиться» (QR, ссылка, JSON), имя, удаление — сдвигом строки или в меню ⋮. Добавить — вставкой, камерой, картинкой, файлом или ссылкой из другого приложения |
| Раздача | Через VPN или напрямую, устройства и их блокировка, защита от утечек, скрытие раздачи |
| Обход | Включение, подбор стратегии для сети, свои сайты, проверка сайта, YouTube, Instagram, QUIC |
| Ещё | Настройки VPN, DNS, Telegram, WARP и Firefox VPN, сервис и журналы, оформление; «Все настройки модуля» — его WebUI |

В шторку можно добавить плитку «Native VPN»: включает и выключает VPN.

Все действия — команды `webctl.sh` модуля, настройки — в его `vpn_tether.conf`. Своих серверов, рекламы и сбора данных нет. В журнал
приложение пишет только предупреждения и ошибки («Ещё → Сервис и журналы → Посмотреть → Приложение»).

## Установка

1. Поставить модуль и перезагрузить телефон.
2. Поставить APK из релиза (или артефакт `vpn-tether` из Actions → **build-app**). Приложение 1.x с другим ключом подписи сначала удалить.
3. Дать root: **KernelSU / APatch** — менеджер → «Суперпользователь» → «Native VPN»; **Magisk** — «Разрешить» в окне запроса.

## Разрешения

- Камера — только для QR-кода, спрашивается при открытии сканера.
- Интернет — только для окна входа Mozilla. Ссылки и подписки скачивает модуль.
- Список приложений — чтобы выбирать их в настройках.

## Устройство

`Mod.kt` — связь с модулем (два root-шелла: быстрые команды и долгие), `HomePage`, `ServersPage`, `ModulePages` (раздача и обход), `MorePage`,
`Widgets` (строки настроек), `Qr.kt` (CameraX и ZXing), `VpnTile`. Старое окно WebUI — `WebUiActivity` с мостом `KsuBridge`: страницу
`webroot/index.html` оно берёт у установленного модуля.

## Что умеет мост `ksu`

Совместим с менеджером KernelSU (страница не отличает):

| вызов | что делает |
|---|---|
| `ksu.exec(cmd, options, callback)` | `cmd` в root-шелле, ответ `window[callback](errno, stdout, stderr)`; команды по одной, как в KernelSU, но страница не замирает |
| `ksu.exec(cmd)` | то же синхронно, возвращает stdout |
| `ksu.listPackages('user'|'system'|'all')` | JSON-массив пакетов |
| `ksu.getPackagesInfo(json)` | `packageName, versionName, versionCode, appLabel, isSystem, uid` |
| `ksu.toast`, `ksu.fullScreen`, `ksu.moduleInfo` | как в KernelSU |
| `<img src="ksu://icon/ПАКЕТ">` | значок приложения |
| `ksu.fxLogin()`, `ksu.fxLoginTake()` | своё, в KernelSU нет: окно входа Mozilla для Firefox VPN и сессия из него (один раз) |
| `<input type=file>` | системный выбор файлов (импорт настроек и конфигов WARP) |

Свёрнутое приложение ставит таймеры страницы на паузу — опрос статуса в фоне не идёт.

## Вход Mozilla

«Выходы» → Firefox VPN → «Войти» открывает accounts.firefox.com в отдельном окне без root-моста. Пароль видит только
Mozilla; приложение берёт идентификатор и ключ сессии и отдаёт их модулю. Копия на странице стирается при закрытии окна.
Вход через Google и Apple во встроенном окне не работает — только почта и пароль. Разрешение на интернет нужно
лишь этому окну.

## Сборка

Нужны JDK 17+ и Android SDK (platform 37).

```
cd app
gradle assembleRelease      # Gradle 9.9.1
```

На Windows путь к проекту должен быть без кириллицы: сборщик Android иначе откажется, скопируйте `app/` в другую папку. В `app/local.properties` —
`sdk.dir=C:/Users/<имя>/AppData/Local/Android/Sdk`.

Подпись release: `app/keystore.properties` (`storeFile`, `storePassword`, `keyAlias`,
`keyPassword`) или переменные `VT_KEYSTORE`, `VT_KEYSTORE_PASS`, `VT_KEY_ALIAS`
(в Actions — секреты `VT_KEYSTORE_B64`, `VT_KEYSTORE_PASS`, `VT_KEY_ALIAS`; если у ключа
свой пароль — ещё `VT_KEY_PASS`).
Без ключа APK подписывается отладочным: ставится, но обновление поверх APK с другим
ключом не встанет — удалить и поставить заново.

## Лицензия

GPL-3.0, как модуль. Compose, CameraX и ZXing — Apache-2.0. Идеи моста — из менеджера KernelSU и
[KsuWebUIStandalone](https://github.com/5ec1cff/KsuWebUIStandalone) (оба GPL-3.0);
значок — тот же, что в шапке WebUI.
