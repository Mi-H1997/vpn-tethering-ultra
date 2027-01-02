package io.fennec.nativevpn

import android.app.Activity
import android.content.Intent
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.horizontalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.Send
import androidx.compose.material.icons.rounded.Build
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Dns
import androidx.compose.material.icons.rounded.ImportExport
import androidx.compose.material.icons.rounded.Info
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material.icons.rounded.VpnKey
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import org.json.JSONObject

@Composable
fun MorePage(open: (Page) -> Unit) {
    val ctx = LocalContext.current
    val st by Mod.status.collectAsState()
    val conf by Mod.conf.collectAsState()
    Every(5000) { Mod.refreshStatus() }
    PageScaffold("Ещё") {
        Group {
            NavRow("Настройки VPN", "Приложения, российские сайты, автозапуск", Icons.Rounded.VpnKey) { open(Page.VPN) }
            Line()
            NavRow("DNS", "Шифрование и доступ к закрытым сервисам", Icons.Rounded.Dns, if (conf["DNSPROXY_ENABLE"] == "0") "выкл" else null) { open(Page.DNS) }
            Line()
            NavRow("Telegram", "Без VPN, через веб-адреса", Icons.AutoMirrored.Rounded.Send, if (conf["TG_WS"] == "0") "выкл" else null) { open(Page.TELEGRAM) }
            Line()
            NavRow("WARP и Firefox VPN", "Запасные бесплатные выходы", Icons.Rounded.ImportExport, if (st["warp"] == "up" || st["opera"] == "on") "вкл" else null) { open(Page.EXITS) }
        }
        Group {
            NavRow("Сервис и журналы", "Диагностика, перезапуск, отправка логов", Icons.Rounded.Build) { open(Page.SERVICE) }
            Line()
            NavRow("Все настройки модуля", "Полная страница модуля, как в менеджере root", Icons.Rounded.Settings) { ctx.startActivity(Intent(ctx, WebUiActivity::class.java)) }
            Line()
            NavRow("О приложении", null, Icons.Rounded.Info, st["module_version"]) { open(Page.ABOUT) }
        }
        Group("Оформление") {
            Segments(listOf("" to "Системное", "light" to "Светлое", "dark" to "Тёмное"), Look.mode, Modifier.padding(horizontal = 16.dp, vertical = 10.dp)) { Look.set(ctx, it) }
        }
    }
}

// ---- свой VPN

@Composable
fun VpnSettingsPage(back: () -> Unit) {
    val conf by Mod.conf.collectAsState()
    PageScaffold("Настройки VPN", back) {
        Group("Кто идёт через VPN") {
            SwitchRow("MYVPN_PHONE", "Приложения телефона", "Выключено — VPN только для устройств в раздаче.")
            Line()
            SegmentsRow("Приложения", null, listOf("excl" to "Все, кроме", "only" to "Только выбранные"), conf["MYVPN_APPS_MODE"] ?: "excl", conf["MYVPN_PHONE"] == "1") { Mod.set("MYVPN_APPS_MODE" to it) }
            AppsRow("MYVPN_APPS", if (conf["MYVPN_APPS_MODE"] == "only") "Через VPN" else "Мимо VPN", if (conf["MYVPN_APPS_MODE"] == "only") "Остальные приложения — напрямую, с обходом блокировок." else "Например, банки и госуслуги, которые не любят VPN.", conf["MYVPN_PHONE"] == "1")
        }
        Group("Маршруты") {
            SwitchRow("MYVPN_RU", "Российские сайты напрямую", "Адреса .ru, .рф, .su и российские сети идут мимо VPN: быстрее, и сайты не видят зарубежный адрес.")
            Line()
            SwitchRow("MYVPN_TG", "Telegram всегда через VPN", "Даже если он исключён из VPN или VPN включён только для раздачи. В обычном режиме Telegram и так идёт через VPN.")
            Line()
            SwitchRow("MYVPN_FAKEIP", "Быстрое открытие сайтов", "Адрес сайта узнаёт сам сервер, без лишнего запроса через туннель. Не действует вместе с «Российские сайты напрямую», «Только выбранные» и своим DNS.")
            Line()
            SwitchRow("MYVPN_ADBLOCK", "Блокировать рекламу", "Закрывает рекламные и следящие узлы на телефоне и в раздаче. Часть рекламы в YouTube останется. Сайт сломался — выключите.")
            Line()
            EditRow("DNS внутри VPN", "https://…, tls://… или адрес сервера.", conf["MYVPN_DNS"] ?: "", "https://1.1.1.1/dns-query", conf.isNotEmpty()) { Mod.set("MYVPN_DNS" to it.trim()) }
        }
        Group("После простоя", "Оператор забывает соединения, которые долго молчат, и приложения ждут ответа в пустоту. Мёртвые соединения модуль закрывает сам, а это помогает до них не доводить.") {
            SwitchRow("MYVPN_KEEP", "Не давать соединениям уснуть", "Пока включён экран, молчащие соединения проверяются каждые 25 секунд. Немного расходует батарею.")
            Line()
            SwitchRow("MYVPN_WAKE", "Проверять при включении экрана", "Мёртвые соединения закрываются, пока вы открываете приложение.")
            Line()
            SwitchRow("MYVPN_NETFAST", "Сразу замечать смену сети", "При переходе между Wi-Fi и мобильной сетью туннель поднимается заново без паузы. Выключено — до 5 секунд.")
        }
        Group("Надёжность", "Модуль раз в несколько секунд проверяет, ходит ли трафик. Сервер замолчал — ядро перезапускается, не помогло — берётся запасной сервер.") {
            SwitchRow("MYVPN_FALLBACK", "Переходить на запасной сервер", "Берётся самый быстрый из остальных; когда основной оживёт, модуль вернётся на него.")
            Line()
            SwitchRow("MYVPN_FRAGMENT", "Дробить первый пакет", "Если оператор узнаёт и режет подключение к серверу по TLS. Без нужды не включайте.")
        }
        Group("Подписки") {
            PickKey("MYVPN_SUB_HOURS", "Обновлять", listOf("0" to "Только вручную", "6" to "Каждые 6 часов", "12" to "Каждые 12 часов", "24" to "Раз в сутки", "72" to "Раз в трое суток"))
        }
        Group { SwitchRow("MYVPN_ENABLE", "Включать после перезагрузки", "Повторяет кнопку на главной: включённый VPN сам поднимется после перезагрузки телефона.") }
    }
}

// ---- DNS

@Composable
fun DnsPage(back: () -> Unit) {
    val conf by Mod.conf.collectAsState()
    val st by Mod.status.collectAsState()
    val on = conf["DNSPROXY_ENABLE"] == "1"
    val geo = conf["DNS_GEO_MODE"] != "off"
    PageScaffold("DNS", back) {
        Group(note = "Когда включён VPN, имена узнаёт он сам. Здесь — для телефона и раздачи без VPN.") {
            SwitchRow("DNSPROXY_ENABLE", "Зашифрованный DNS", "Оператор не видит и не подменяет адреса сайтов.")
            Line()
            SwitchRow("DNS_PHONE", "И для приложений телефона", "Выключено — только для раздачи.", on)
            if (st["dns_degraded"] == "1") Text("Серверы сейчас не отвечают, временно работает DNS оператора.", Modifier.padding(16.dp), style = ty.bodySmall, color = LocalExtra.current.warn)
        }
        Group("Закрытые для России сервисы", "ChatGPT, Gemini, Claude и другие открываются без VPN: особый DNS отдаёт адреса прокси. Он видит, к каким из этих сервисов вы обращаетесь.") {
            PickKey("DNS_GEO_MODE", "Какой DNS спрашивать", listOf("split" to "Обычный, а для закрытых — особый", "off" to "Только обычный", "all" to "Особый для всего"), enabled = on)
            Line()
            TextRow("DNS_GEO_DOMAINS", "Добавить свои сайты", "Их тоже спрашивать у особого DNS.", "example.com", on && geo, 3)
            Line()
            SwitchRow("DNS_GEO_AUTO", "Обновлять список сайтов", "Раз в сутки, со страницы проекта.", on && geo)
        }
        Group("Российские сайты") { SwitchRow("DNS_RU", "Спрашивать у Яндекса", "Через зарубежный DNS бывало, что не открывалась оплата в банке. Тоже зашифрованно.", on) }
        Group("Серверы") {
            TextRow("DNS_UPSTREAMS", "Основные", "Через пробел, по порядку.", "https://dns.google/dns-query", on, 3)
            Line()
            TextRow("DNS_FALLBACKS", "Запасные", "Берутся, когда основные молчат.", "https://…/dns-query", on, 3)
        }
        Group("Проверка") {
            ActionRow("Отвечает ли DNS", button = "Проверить", enabled = on) {
                val r = Mod.ctl("doh")
                when { r.startsWith("ok ") -> "Отвечает за ${r.drop(3)} мс"; r == "off" -> "Ошибка: зашифрованный DNS сейчас не запущен"; else -> "Ошибка: " + r.removePrefix("fail ").ifEmpty { "нет ответа" } }
            }
            Line()
            ActionRow("Забыть ответы DNS", "Если сайт пишет «недоступно в вашем регионе».", "Сбросить") { Mod.ctl("dnsflush").let { if (it.startsWith("ERR")) "Ошибка: " + it.removePrefix("ERR ") else "Сброшено" } }
        }
    }
}

// ---- Telegram

@Composable
fun TelegramPage(back: () -> Unit) {
    val conf by Mod.conf.collectAsState()
    val ctx = LocalContext.current
    PageScaffold("Telegram", back) {
        Group(note = "Приложения Telegram телефона и раздачи ходят к серверам через адреса веб-версии: без VPN, без прокси и без настройки в самом Telegram. Работает, пока VPN выключен. Звонки идут как обычно.") {
            SwitchRow("TG_WS", "Telegram без VPN")
            Line()
            TextRow("TG_WS_FRONT", "Адрес веб-версии", "Меняйте, только если оператор закрыл этот.", "149.154.167.220", conf["TG_WS"] == "1")
        }
        Group { ActionRow("Проверить Telegram", "Мимо VPN: сначала напрямую, потом с обходом.", "Проверить") { telegramTest() } }
        Group("Если не помогло") {
            SwitchRow("WARP_TELEGRAM", "Telegram через WARP", "Действует, когда включён WARP.", conf["WARP_ENABLE"] == "1")
            Line()
            SwitchRow("OPERA_TELEGRAM", "Telegram через Firefox VPN", "Действует, когда включён Firefox VPN.", conf["OPERA_ENABLE"] == "1")
            Line()
            NavRow("Подробнее в настройках модуля") { ctx.startActivity(Intent(ctx, WebUiActivity::class.java)) }
        }
    }
}

// ---- WARP и Firefox VPN

private val COUNTRIES = ("DE|Германия;US|США;JP|Япония;AU|Австралия;ZA|ЮАР;AR|Аргентина;HK|Гонконг;AT|Австрия;BE|Бельгия;BG|Болгария;BR|Бразилия;GB|Великобритания;GH|Гана;DK|Дания;IE|Ирландия;ES|Испания;IT|Италия;" +
    "CA|Канада;CO|Колумбия;MX|Мексика;NL|Нидерланды;NZ|Новая Зеландия;NO|Норвегия;PE|Перу;PT|Португалия;SG|Сингапур;TH|Таиланд;PH|Филиппины;FI|Финляндия;FR|Франция;CL|Чили;SE|Швеция;KR|Южная Корея")
    .split(';').map { it.substringBefore('|') to it.substringAfter('|') }.sortedBy { it.second }

@Composable
fun ExitsPage(back: () -> Unit) {
    val ctx = LocalContext.current
    val conf by Mod.conf.collectAsState()
    val st by Mod.status.collectAsState()
    val scope = rememberCoroutineScope()
    var fx by remember { mutableStateOf<String?>(null) }
    var configs by remember { mutableStateOf<List<List<String>>>(emptyList()) }
    var del by remember { mutableStateOf<String?>(null) }
    suspend fun load() {
        fx = Mod.ctl("fx-status")
        configs = Mod.ctl("warp-list").lines().map { it.split('|') }.filter { it.size >= 4 }
    }
    LaunchedEffect(Unit) { load() }
    Every(3000) { Mod.refreshStatus() }
    val login = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { r ->
        val s = LoginActivity.take()
        if (r.resultCode == Activity.RESULT_OK && s != null) scope.launch { fxImport(s); load() }
    }
    val x = LocalExtra.current
    val warp = conf["WARP_ENABLE"] == "1"
    val opera = conf["OPERA_ENABLE"] == "1"
    val signed = fx?.startsWith("OK yes") == true
    PageScaffold("WARP и Firefox VPN", back) {
        Text("Для сайтов, которые не открывает обход. Работают, когда VPN выключен; оба бесплатные.", Modifier.padding(horizontal = 6.dp), style = ty.bodyMedium, color = cs.onSurfaceVariant)
        Group("WARP — туннель Cloudflare") {
            SwitchRow("WARP_ENABLE", "WARP")
            if (warp) {
                val note = listOf(st["warp_conf"].orEmpty(), st["warp_colo"].orEmpty()).filter { it.isNotEmpty() }.joinToString(" · ")
                when (st["warp"]) {
                    "up" -> StateLine(x.good, "Работает", note)
                    "starting" -> StateLine(x.warn, "Подключается…")
                    else -> if (st["vpn_up"] == "1") StateLine(cs.outline, "Пауза: включён VPN", "Без VPN включится сам") else StateLine(x.warn, "Не подключён", st["warp_note"].orEmpty().ifEmpty { "Модуль пробует сам" })
                }
            }
            Line()
            SwitchRow("WARP_ALL_PHONE", "Весь трафик телефона", enabled = warp)
            SwitchRow("WARP_ALL_TETHER", "Весь трафик раздачи", enabled = warp)
            Line()
            SwitchRow("WARP_TELEGRAM", "Telegram", enabled = warp)
            SwitchRow("WARP_GOOGLE", "Google и YouTube", enabled = warp)
            TextRow("WARP_DOMAINS", "Отдельные сайты", null, "example.com", warp, 3)
            AppsRow("WARP_APPS", "Приложения целиком", null, warp)
            Line()
            PickRow(
                "Протокол", "Не подключается — попробуйте другой.", if (conf["WARP_ENGINE"] != "masque") "awg" else if (conf["WARP_MASQUE_H2"] == "1") "h2" else "masque",
                listOf("awg" to "AmneziaWG", "masque" to "MASQUE по QUIC", "h2" to "MASQUE по TCP"), warp,
            ) { if (it == "awg") Mod.set("WARP_ENGINE" to "awg") else Mod.set("WARP_ENGINE" to "masque", "WARP_MASQUE_H2" to (if (it == "h2") "1" else "0")) }
            PickKey("WARP_COUNTRY", "Страна", listOf("" to "Любая", "REC" to "Рекомендуемая") + COUNTRIES, "Только с MASQUE по QUIC и входом в Mozilla.", warp, true)
        }
        Group("Конфиги WARP", "Без конфига WARP не подключится: создайте его здесь, регистрация не нужна.") {
            configs.forEach { c ->
                Row(Modifier.fillMaxWidth().padding(start = 16.dp, end = 6.dp, top = 6.dp, bottom = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(c[0] + if (c[0] == st["warp_conf"] && st["warp"] == "up") " · в работе" else "", style = ty.bodyLarge)
                        Text(c[1] + " · " + (if (c[2] == "gen") "создан " else "импорт ") + c[3].take(10), style = ty.bodySmall, color = cs.onSurfaceVariant)
                    }
                    IconButton({ del = c[0] }) { Icon(Icons.Rounded.DeleteOutline, "Удалить ${c[0]}", tint = cs.outline) }
                }
                Line()
            }
            ActionRow("Новый конфиг", if (configs.isEmpty()) "Займёт до минуты." else null, "Создать") {
                val r = Mod.ctlOwn("warp-gen", timeout = 180)
                load()
                if (r.startsWith("OK")) "Готово: " + r.removePrefix("OK ") else "Ошибка: " + r.lines().last().removePrefix("ERR ")
            }
        }
        Group("Firefox VPN — от Mozilla", "Нужен бесплатный аккаунт Mozilla. Пароль вводится на странице Mozilla, приложение его не видит. Идёт только TCP: сайты и приложения, но не звонки.") {
            SwitchRow("OPERA_ENABLE", "Firefox VPN", enabled = signed || opera)
            if (opera) when (st["opera"]) {
                "on" -> if (st["vpn_up"] == "1") StateLine(cs.outline, "Пауза: включён VPN", "Без VPN включится сам") else if (st["opera_ips"] == "0") StateLine(x.warn, "Ничего не направлено", "Выберите ниже, что пустить через него") else StateLine(x.good, "Работает", listOf(st["opera_loc"].orEmpty(), st["opera_proto"].orEmpty()).filter { it.isNotEmpty() }.joinToString(" · "))
                "starting" -> StateLine(x.warn, "Подключается…")
                "fail" -> StateLine(cs.error, "Не запустился", st["opera_err"].orEmpty().ifEmpty { "Модуль пробует сам" })
                else -> StateLine(cs.outline, "Ждёт сайты или сеть")
            }
            if (fx != null) {
                if (signed) ActionRow("Вход в Mozilla выполнен", null, "Выйти", "Сессия удалится с телефона, Firefox VPN перестанет подключаться.") { Mod.ctl("fx-logout"); load(); null }
                else Row(Modifier.padding(16.dp)) { FilledTonalButton({ login.launch(Intent(ctx, LoginActivity::class.java)) }) { Text("Войти в Mozilla") } }
            }
            Line()
            PickKey("OPERA_FX_COUNTRY", "Страна", listOf("REC" to "Рекомендуемая") + COUNTRIES, enabled = opera, search = true)
            Line()
            SwitchRow("OPERA_ALL_PHONE", "Весь трафик телефона", enabled = opera)
            SwitchRow("OPERA_ALL_TETHER", "Весь трафик раздачи", enabled = opera)
            Line()
            SwitchRow("OPERA_TELEGRAM", "Telegram", enabled = opera)
            SwitchRow("OPERA_GOOGLE", "Google и YouTube", enabled = opera)
            TextRow("OPERA_DOMAINS", "Отдельные сайты", null, "example.com", opera, 3)
            AppsRow("OPERA_APPS", "Приложения целиком", null, opera)
        }
    }
    del?.let { n -> Confirm("Удалить «$n»?", "Конфиг WARP с ключом удалится. Новый можно создать здесь же.", "Удалить", { del = null }, true) { del = null; scope.launch { val r = Mod.ctl("warp-del", n); if (r != "OK") Mod.say(r.removePrefix("ERR ")); load() } } }
}

private suspend fun fxImport(text: String) {
    val j = runCatching { JSONObject(text) }.getOrNull()
    val a = j?.optJSONObject("accountData") ?: j
    val uid = a?.optString("uid").orEmpty()
    val tok = a?.let { it.optString("sessionToken").ifEmpty { it.optString("session_token") } }.orEmpty()
    if (!uid.matches(Regex("[0-9a-fA-F]{32}")) || !tok.matches(Regex("[0-9a-fA-F]{64}"))) { Mod.say("Mozilla не отдала сессию, попробуйте войти ещё раз"); return }
    val r = Mod.ctl("fx-import", uid, tok)
    Mod.say(if (r.startsWith("OK")) "Вход выполнен" else r.removePrefix("ERR ").ifEmpty { "Не удалось сохранить вход" })
}

// ---- сервис

@Composable
fun ServicePage(back: () -> Unit, open: (Page) -> Unit) {
    val st by Mod.status.collectAsState()
    Every(4000) { Mod.refreshStatus() }
    PageScaffold("Сервис и журналы", back) {
        Group {
            if (st["daemon"] == "1") StateLine(LocalExtra.current.good, "Модуль работает", "Сеть: " + st["net_label"].orEmpty().ifEmpty { "не определена" })
            else StateLine(cs.error, "Модуль не запущен", "Раздача и обход не работают")
            ActionRow("Перезапустить модуль", "Правила ставятся заново. Устройства раздачи на несколько секунд останутся без интернета.", "Перезапуск") {
                val r = Mod.ctlOwn("restart", timeout = 90)
                Mod.refreshStatus()
                if (r.startsWith("OK")) "Перезапущен" else "Ошибка: " + r.removePrefix("ERR ")
            }
            Line()
            ActionRow("Новый адрес у оператора", "Телефон на пару секунд отключится от мобильной сети.", "Сменить") { Mod.ctlOwn("net-renew", timeout = 90).let { if (it.startsWith("ERR")) "Ошибка: " + it.removePrefix("ERR ") else "Готово" } }
        }
        Group("Проверка") {
            ActionRow("Что блокирует оператор", "Подмена DNS, обрывы, белые списки, Telegram. Мимо VPN, до минуты.", "Начать") { diag() }
            Line()
            ActionRow("Обновления модуля", "Страница выпусков откроется в браузере, если есть новее.", "Проверить") {
                val r = Mod.ctlOwn("update", "force", timeout = 60).split(' ')
                when (r[0]) { "new" -> { Mod.ctl("open", r.getOrElse(2) { "" }); "Есть ${r.getOrElse(1) { "" }}" }; "none" -> "Установлена последняя версия"; "busy" -> "Проверка уже идёт"; else -> "Ошибка: не удалось спросить GitHub" }
            }
        }
        Group("Журналы", "Обычно пишутся только предупреждения и ошибки. Адреса серверов и ключи из отправляемого файла вырезаются.") {
            NavRow("Посмотреть") { open(Page.LOGS) }
            Line()
            SwitchRow("LOG_VERBOSE", "Подробный журнал", "Каждое действие модуля и адреса сайтов, открытых через VPN. Включайте на время, чтобы поймать сбой.")
            Line()
            ActionRow("Отправить логи", "Один файл: журналы, настройки, состояние сети.", "Собрать") { Mod.ctlOwn("logs-send", timeout = 180).let { if (it.startsWith("OK")) "Файл в «Загрузках»" else "Ошибка: " + it.removePrefix("ERR ") } }
        }
        Group("Настройки модуля") {
            ActionRow("Сохранить в файл", "Настройки и свои сайты. Серверов VPN в нём нет.", "Сохранить") { Mod.ctl("conf-export").let { if (it.startsWith("OK")) "Файл в «Загрузках»: " + it.substringAfterLast('/') else "Ошибка: " + it.removePrefix("ERR ") } }
            Line()
            SwitchRow("STATUS_IN_DESCRIPTION", "Состояние в менеджере root", "Строка под названием модуля в списке.")
        }
    }
}

/** Строки модуля «R ключ|итог|название|пояснение» — словами. */
private suspend fun diag(): String {
    val out = Mod.ctlOwn("diag", timeout = 180)
    if (out.startsWith("ERR")) return "Ошибка: " + out.removePrefix("ERR ")
    return out.lines().filter { it.startsWith("R ") }.map { it.split('|') }.filter { it.size >= 4 }
        .joinToString("\n") { (when (it[1]) { "ok" -> "✓ "; "bad" -> "✗ "; "warn" -> "⚠ "; else -> "• " }) + it[2] + " — " + it[3] }.ifEmpty { "Ошибка: модуль не ответил" }
}

@Composable
fun LogsPage(back: () -> Unit) {
    val ctx = LocalContext.current
    var kind by rememberSaveable { mutableStateOf("log") }
    var text by remember { mutableStateOf("") }
    val scope = rememberCoroutineScope()
    suspend fun load() {
        val r = when (kind) { "vpn" -> Mod.ctl("vpn", "log", "300"); "prev" -> Mod.ctl("log-prev"); "app" -> appLog(); else -> Mod.ctl("log", "400") }
        text = r.trim().lines().reversed().joinToString("\n")
    }
    LaunchedEffect(kind) { text = "…"; load() }
    Column(Modifier.fillMaxSize()) {
        PageHeader("Журналы", back) {
            IconButton({ copy(ctx, text) }) { Icon(Icons.Rounded.ContentCopy, "Скопировать") }
            IconButton({ scope.launch { load() } }) { Icon(Icons.Rounded.Refresh, "Обновить") }
        }
        Row(Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = 16.dp), Arrangement.spacedBy(8.dp)) {
            listOf("log" to "Модуль", "vpn" to "VPN", "prev" to "До перезапуска", "app" to "Приложение").forEach { (k, t) -> FilterChip(kind == k, { kind = k }, { Text(t) }) }
        }
        LogBox(text.ifBlank { "Пусто: предупреждений и ошибок не было." }, Modifier.weight(1f).padding(16.dp))
    }
}

/** Свой журнал приложения: только предупреждения и ошибки, их и пишем. */
private suspend fun appLog(): String = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
    runCatching { Runtime.getRuntime().exec(arrayOf("logcat", "-d", "-t", "300", "-v", "time", "$TAG:W", "vt_webui:W", "AndroidRuntime:E", "*:S")).inputStream.bufferedReader().readText() }
        .getOrDefault("").lines().filter { !it.startsWith("---") }.joinToString("\n")
}

@Composable
fun AboutPage(back: () -> Unit) {
    val ctx = LocalContext.current
    val st by Mod.status.collectAsState()
    var core by remember { mutableStateOf("") }
    LaunchedEffect(Unit) { val j = Mod.vpnCmd("version"); core = j.optString("core") }
    val scope = rememberCoroutineScope()
    fun link(u: String) { scope.launch { Mod.ctl("open", u) } }
    PageScaffold("О приложении", back) {
        Group {
            StateLine(cs.primary, "Приложение", BuildConfig.VERSION_NAME)
            StateLine(cs.primary, "Модуль", st["module_version"])
            StateLine(cs.primary, "Ядро sing-box", core)
        }
        Group("Автор", "Native VPN делает fennec. Основа — модуль VPN Tethering Ultra, автор Kubarev. Лицензия GPL-3.0.") {
            StateLine(cs.primary, "Разработка", "fennec")
        }
        Group("Открытый код", "VPN работает на ядре sing-box (GPLv3), обход — на zapret, DNS — на dnsproxy. Своих серверов у проекта нет, сбора данных тоже.") {
            NavRow("Модуль и приложение") { link("https://github.com/Mi-H1997/vpn-tethering-ultra") }
            Line()
            NavRow("Исходный проект, автор Kubarev") { link("https://github.com/JagKubarev/vpn-tethering-ultra") }
            Line()
            NavRow("sing-box") { link("https://github.com/SagerNet/sing-box") }
        }
        TextButton({ ctx.startActivity(Intent(ctx, WebUiActivity::class.java)) }) { Text("Открыть полную страницу модуля") }
    }
}
