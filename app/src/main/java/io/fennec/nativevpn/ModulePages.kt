package io.fennec.nativevpn

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.os.SystemClock
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Block
import androidx.compose.material.icons.rounded.Language
import androidx.compose.material.icons.rounded.PlayCircle
import androidx.compose.material.icons.rounded.Tune
import androidx.compose.material3.Button
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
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

fun ifaces(st: Map<String, String>) = st["ifaces"]?.split(' ', ',', '/')?.filter { it.isNotEmpty() } ?: emptyList()

fun vpnUp(st: Map<String, String>, vpn: Vpn) =
    if (st["vpn_tun"] == "tun77" || (st["vpn_tun"] == null && vpn.on)) vpn.state == "up" else st["vpn_up"] == "1"

// ---- раздача

data class Client(val ip: String, val mac: String, val name: String, val blocked: Boolean, val down: Long, val up: Long, val rate: Long)

@Composable
fun TetherPage() {
    val ctx = LocalContext.current
    val st by Mod.status.collectAsState()
    val vpn by Mod.vpn.collectAsState()
    val conf by Mod.conf.collectAsState()
    val applying by Mod.applying.collectAsState()
    var clients by remember { mutableStateOf<List<Client>>(emptyList()) }
    val scope = rememberCoroutineScope()
    Every(3000) { Mod.refreshVpn(); Mod.refreshStatus(); clients = readClients(clients) }

    PageScaffold("Раздача") {
        val on = ifaces(st).isNotEmpty()
        val toVpn = st["target"] != "direct"
        val status = tetherStatus(st, vpn)
        Group {
            val color = when {
                status.warn -> LocalExtra.current.warn
                !on -> cs.outline
                else -> LocalExtra.current.good
            }
            StateLine(color, status.title, status.detail)
            Segments(listOf("vpn" to "Через VPN", "direct" to "Напрямую"), if (toVpn) "vpn" else "direct", Modifier.padding(horizontal = 16.dp, vertical = 8.dp), st["daemon"] == "1" && !applying) { Mod.toggleMode() }
            TextButton({ tetherSettings(ctx) }, Modifier.padding(horizontal = 8.dp)) { Text("Открыть настройки точки доступа") }
        }
        Group(if (clients.isEmpty()) "Устройства" else "Устройства · ${clients.size}") {
            if (clients.isEmpty()) StateLine(cs.outline, if (on) "Никто не подключён" else "Раздача выключена")
            clients.forEachIndexed { i, c ->
                if (i > 0) Line()
                Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(c.name.ifEmpty { c.ip.ifEmpty { c.mac } }, style = ty.bodyLarge)
                        val (v, u) = bits(c.rate)
                        Text(
                            listOfNotNull(if (c.name.isNotEmpty() && c.ip.isNotEmpty()) c.ip else c.mac, if (c.blocked) "заблокировано" else if (c.rate > 1000) "$v $u" else null, if (c.down + c.up > 0) "всего ${bytes(c.down + c.up)}" else null).joinToString(" · "),
                            style = ty.bodySmall.merge(Digits), color = if (c.blocked) cs.error else cs.onSurfaceVariant,
                        )
                    }
                    IconButton({
                        scope.launch {
                            val r = Mod.ctl(if (c.blocked) "client-unblock" else "client-block", c.mac, c.name)
                            if (r != "OK") Mod.say(r.removePrefix("ERR "))
                            clients = readClients(clients)
                        }
                    }) { Icon(Icons.Rounded.Block, if (c.blocked) "Вернуть интернет" else "Закрыть интернет", tint = if (c.blocked) cs.error else cs.outline) }
                }
            }
        }
        Group("Защита") {
            SwitchRow("KILL_SWITCH", "Не выпускать мимо VPN", "Пока VPN переподключается или сбоит, раздача ждёт, а не уходит с вашим адресом.")
            Line()
            SwitchRow("KILL_SWITCH_STRICT", "Без VPN — пауза", "VPN выключен: устройства без интернета, пока он не включится. Иначе раздача идёт напрямую.", conf["KILL_SWITCH"] == "1")
        }
        Group("Оператор") {
            SwitchRow("TETHER_STEALTH", "Скрывать раздачу", "Оператор не видит, что телефон раздаёт интернет.")
            Line()
            SwitchRow("TETHER_TTL_FIX", "Выравнивать TTL", "Пакеты устройств выглядят как пакеты самого телефона. На самих устройствах ничего менять не нужно.", conf["TETHER_STEALTH"] == "1")
            Line()
            SwitchRow("TETHER_TTL_STRICT", "Отбрасывать чужой TTL", "Пакет, который всё же выдал бы раздачу, не уходит. Строго: часть устройств может остаться без интернета.", conf["TETHER_STEALTH"] == "1")
        }
        Group("Для VPN-приложений", "Своему VPN модуля это не нужно: он пропускает раздачу всегда.") {
            PickKey(
                "TETHER_RELAY", "Если VPN-приложение не пускает раздачу", listOf("auto" to "Помогать, когда нужно", "1" to "Помогать всегда", "0" to "Не вмешиваться"),
                "Некоторые клиенты пропускают только приложения телефона: DNS есть, а сайты на ноутбуке не открываются. Модуль открывает их сам, строго через VPN.",
            )
        }
    }
}

private var clientsAt = 0L

private suspend fun readClients(prev: List<Client>): List<Client> {
    val now = SystemClock.elapsedRealtime()
    val dt = now - clientsAt
    clientsAt = now
    return Mod.ctl("clients").lines().mapNotNull { l ->
        val f = l.split('|')
        if (f.size < 9) return@mapNotNull null
        val d = f[7].toLongOrNull() ?: 0
        val u = f[8].toLongOrNull() ?: 0
        val p = prev.firstOrNull { it.mac == f[1] }
        val rate = if (p != null && dt in 500..20_000) maxOf(0, d + u - p.down - p.up) * 1000 / dt else 0
        Client(f[0], f[1], f[3], f[6] == "1", d, u, rate)
    }
}

fun tetherSettings(c: Context) {
    for (i in listOf(Intent("android.settings.TETHER_SETTINGS"), Intent().setClassName("com.android.settings", "com.android.settings.TetherSettings"), Intent(android.provider.Settings.ACTION_WIRELESS_SETTINGS))) {
        try { c.startActivity(i); return } catch (_: ActivityNotFoundException) { } catch (_: SecurityException) { }
    }
}

// ---- обход

@Composable
fun BypassPage(open: (Page) -> Unit) {
    val st by Mod.status.collectAsState()
    val vpn by Mod.vpn.collectAsState()
    val conf by Mod.conf.collectAsState()
    Every(4000) { Mod.refreshStatus() }
    val on = conf["ZAPRET_ENABLE"] == "1"
    PageScaffold("Обход блокировок") {
        Group(note = "YouTube, Discord, Instagram и другие закрытые сайты открываются без VPN: модуль меняет первые пакеты соединения, и фильтр оператора его не узнаёт.") {
            val x = LocalExtra.current
            val net = st["net_label"].orEmpty()
            when {
                conf.isEmpty() || st.isEmpty() -> StateLine(cs.outline, "Узнаю состояние…")
                !on -> StateLine(cs.outline, "Выключен")
                vpnUp(st, vpn) -> StateLine(cs.primary, "Включён, обнаружен VPN", "Обход понадобится, когда VPN выключен или часть приложений идёт мимо него")
                st["zapret"] == "on" -> StateLine(x.good, "Работает", listOf(net, st["zapret2_strategy"].orEmpty()).filter { it.isNotEmpty() }.joinToString(" · "))
                else -> StateLine(x.warn, "Включён, но не запущен", st["zapret_err"] ?: "Подробности — в журнале модуля")
            }
            SwitchRow("ZAPRET_ENABLE", "Обход блокировок")
        }
        Group("Настройка") {
            NavRow("Стратегия", "Какими приёмами обходить; подбор для этой сети", Icons.Rounded.Tune, enabled = on) { open(Page.STRATEGY) }
            Line()
            NavRow("Сайты", "Все или по списку, свои сайты, проверка", Icons.Rounded.Language, enabled = on) { open(Page.SITES) }
            Line()
            NavRow("YouTube, Instagram и QUIC", "Что делать, если видео зависает", Icons.Rounded.PlayCircle, enabled = on) { open(Page.VIDEO) }
        }
        Group("Для кого") {
            SwitchRow("ZAPRET_PHONE", "Приложения телефона", "Выключено — обход только для устройств в раздаче.", on)
            Line()
            AppsRow("ZAPRET_EXCL_APPS", "Без обхода", "Приложения, которым он мешает, например банки.", on && conf["ZAPRET_PHONE"] == "1")
        }
    }
}

@Composable
fun StrategyPage(back: () -> Unit) {
    val conf by Mod.conf.collectAsState()
    val st by Mod.status.collectAsState()
    var names by remember { mutableStateOf<List<String>>(emptyList()) }
    var netKey by remember { mutableStateOf("") }
    var netName by remember { mutableStateOf("") }
    var netStrat by remember { mutableStateOf("") }
    var note by remember { mutableStateOf("") }
    val scope = rememberCoroutineScope()
    suspend fun load() {
        if (names.isEmpty()) names = Mod.sh("cd ${Mod.DIR}/zapret2/strategies && ls *.conf").out.lines().filter { it.endsWith(".conf") }.map { it.removeSuffix(".conf") }.sortedWith(compareBy({ !it.startsWith("vt_") }, { it.lowercase() }))
        val l = Mod.ctl("znet2").lines()
        l.firstOrNull { it.startsWith("C ") }?.drop(2)?.split('|')?.let { netKey = it[0]; netName = it.getOrElse(1) { "" } }
        val n = l.firstOrNull { it.startsWith("N $netKey|") }?.drop(2)?.split('|')
        netStrat = n?.getOrNull(1) ?: ""
        note = n?.getOrNull(3) ?: ""
    }
    LaunchedEffect(Unit) { load() }
    val options = names.map { it to it + if (it == "vt_soft_crck_v6_long") " · по умолчанию" else "" }
    PageScaffold("Стратегия", back) {
        PickPanel { scope.launch { load(); Mod.refreshStatus() } }
        Group("Эта сеть") {
            PickRow(
                netName.ifEmpty { "Сеть ещё не определена" }, note.ifEmpty { "Своя стратегия для каждой сети Wi-Fi и оператора переключается сама." }, netStrat, listOf("" to "Как общая") + options, netKey.isNotEmpty() && conf["ZAPRET_PER_NET"] == "1", true,
            ) { v ->
                scope.launch {
                    val r = if (v.isEmpty()) Mod.ctl("znet2-del", netKey) else Mod.ctl("znet2-set", v, "вручную")
                    if (r.startsWith("ERR")) Mod.say(r.removePrefix("ERR ").replaceFirstChar { it.uppercase() })
                    load(); Mod.applyLater()
                }
            }
            Line()
            SwitchRow("ZAPRET_PER_NET", "Помнить стратегию для каждой сети")
        }
        Group("Для остальных сетей") { PickKey("ZAPRET2_STRATEGY", "Общая стратегия", options, search = true) }
        Group("Сам") {
            SwitchRow("ZAPRET_WATCHDOG", "Проверять, работает ли обход", "Раз в ${conf["ZAPRET_WATCHDOG_MIN"] ?: 15} мин открывает закрытые сайты.", conf["ZAPRET_PER_NET"] == "1")
            Line()
            SwitchRow("ZAPRET_AUTOPICK", "Сразу подбирать новую", "Перестало работать — модуль сам возвращает рабочую стратегию или ищет другую. Пробная функция.", conf["ZAPRET_PER_NET"] == "1" && conf["ZAPRET_WATCHDOG"] == "1")
            Line()
            SwitchRow("ZAPRET_ALT", "Своя стратегия упрямым сайтам", "Сайтам, которые не открывает основная, до трёх на сеть.", conf["ZAPRET_PER_NET"] == "1")
        }
        if (st["zwd_last"].orEmpty().isNotEmpty()) Text("Последняя проверка: ${st["zwd_last"]!!.replace('|', ' ')}", Modifier.padding(horizontal = 6.dp), style = ty.bodySmall, color = cs.onSurfaceVariant)
    }
}

private class StratRun(val name: String, val ok: Int, val total: Int, val broken: Int, val ms: Long, val runs: Int)

/** Лучших модуль перепроверяет: у стратегии несколько строк. Показываем одну, по худшему прогону, как выбирает сам модуль. */
private fun bestRuns(rows: List<List<String>>): List<StratRun> = rows.filter { it.getOrNull(6)?.startsWith("nfqws: ") != true }
    .groupBy { it[4] }.map { (k, v) ->
        val worst = v.minBy { it[0].toIntOrNull() ?: 0 }
        StratRun(k.removePrefix("z2:"), worst[0].toIntOrNull() ?: 0, worst[1].toIntOrNull() ?: 0, v.maxOf { it[2].toIntOrNull() ?: 0 }, v.sumOf { it[3].toLongOrNull() ?: 0 } / v.size, v.size)
    }.sortedWith(compareBy({ -it.ok }, { it.broken }, { -it.runs }, { it.ms })).take(5)

/** Подбор стратегии: идёт в модуле, приложение можно закрыть. */
@Composable
private fun PickPanel(onDone: () -> Unit) {
    var s by remember { mutableStateOf<Map<String, String>>(emptyMap()) }
    var rows by remember { mutableStateOf<List<List<String>>>(emptyList()) }
    var reach by remember { mutableStateOf<List<Triple<String, String, Boolean>>>(emptyList()) }
    var started by remember { mutableStateOf(0L) }
    val scope = rememberCoroutineScope()
    val st by Mod.status.collectAsState()
    val vpn by Mod.vpn.collectAsState()
    val running = s["alive"] == "1" && s["kind"] == null
    val checking = s["alive"] == "1" && s["kind"] == "check"
    suspend fun poll() {
        val was = s["alive"]
        s = Mod.parse(Mod.ctl("zscan-status"))
        rows = Mod.ctl("zscan-results").lines().map { it.split('|') }.filter { it.size >= 6 }
        reach = Mod.ctl("zscan-reach").lines().mapNotNull(::reachRow)
        if (was == "1" && s["alive"] == "0") onDone()
    }
    Every(1500) { poll() }
    Group("Подбор", "Модуль пробует приёмы по очереди на закрытых сайтах и запоминает лучший для этой сети. Приложение можно закрыть.") {
        Column(Modifier.padding(16.dp)) {
            val starting = !running && System.currentTimeMillis() - started < 6000
            Text(
                when {
                    running -> s["stage"].orEmpty().ifEmpty { "Идёт подбор" }.replaceFirstChar { it.uppercase() }
                    starting -> "Запускается…"
                    checking -> "Идёт проверка текущей стратегии"
                    s["state"] == "done" -> "Готово" + s["msg"].orEmpty().let { if (it.isEmpty()) "" else ": $it" }
                    s["state"] == "error" -> s["msg"].orEmpty().replaceFirstChar { it.uppercase() }
                    s["state"] == "stopped" -> "Остановлено"
                    else -> "Сайты не открываются? Подберите стратегию, это около трёх минут."
                },
                style = ty.bodyLarge,
            )
            val total = s["total"]?.toIntOrNull() ?: 0
            val done = s["done"]?.toIntOrNull() ?: 0
            if (running) {
                if (total > 0) LinearProgressIndicator({ done / total.toFloat() }, Modifier.fillMaxWidth().padding(top = 12.dp)) else LinearProgressIndicator(Modifier.fillMaxWidth().padding(top = 12.dp))
                if (total > 0) Text("$done из $total", Modifier.padding(top = 4.dp), style = ty.bodySmall, color = cs.onSurfaceVariant)
            }
            if (s["state"] != null) remember(rows) { bestRuns(rows) }.forEach { r ->
                Row(Modifier.fillMaxWidth().padding(top = 8.dp)) {
                    Column(Modifier.weight(1f)) {
                        Text(r.name, style = ty.bodyMedium)
                        if (r.runs > 1) Text("Проверена ${r.runs} ${if (r.runs in 2..4) "раза" else "раз"}", style = ty.bodySmall, color = cs.onSurfaceVariant)
                    }
                    Text("${r.ok} из ${r.total}", style = ty.bodyMedium.merge(Digits), color = if (r.ok == r.total) LocalExtra.current.good else cs.onSurfaceVariant)
                }
            }
            if (!running && reach.isNotEmpty()) {
                Text("Что открывается без VPN", Modifier.padding(top = 16.dp), style = ty.titleSmall)
                reach.forEach { (name, text, ok) ->
                    Row(Modifier.fillMaxWidth().padding(top = 6.dp)) {
                        Text(name, Modifier.weight(1f).padding(end = 12.dp), style = ty.bodyMedium)
                        Text(text, style = ty.bodyMedium, color = if (ok) LocalExtra.current.good else cs.onSurfaceVariant)
                    }
                }
            }
            Row(Modifier.padding(top = 14.dp), Arrangement.spacedBy(10.dp)) {
                if (running) FilledTonalButton({ scope.launch { Mod.ctl("zscan-stop"); poll() } }) { Text("Остановить") }
                else Button({
                    started = System.currentTimeMillis()
                    scope.launch { val r = Mod.ctl("zscan-start", "quick"); if (r != "OK") { started = 0; Mod.say(r.removePrefix("ERR ").replaceFirstChar { it.uppercase() }) }; poll() }
                }, enabled = !starting && !checking) { Text("Подобрать для этой сети") }
            }
            if (vpnUp(st, vpn) && !running) Text("Подбор идёт мимо VPN, выключать его не нужно.", Modifier.padding(top = 8.dp), style = ty.bodySmall, color = cs.onSurfaceVariant)
        }
    }
}

@Composable
fun SitesPage(back: () -> Unit) {
    val scope = rememberCoroutineScope()
    var list by rememberSaveable { mutableStateOf<String?>(null) }
    var saved by rememberSaveable { mutableStateOf("") }
    var auto by remember { mutableStateOf<List<String>>(emptyList()) }
    var host by rememberSaveable { mutableStateOf("") }
    suspend fun load() {
        saved = Mod.ctl("zlist"); if (list == null) list = saved
        auto = Mod.ctl("zauto").lines().filter { it.isNotBlank() }
    }
    LaunchedEffect(Unit) { load() }
    PageScaffold("Сайты", back) {
        Group { PickKey("ZAPRET_MODE", "Какие сайты обходить", listOf("list" to "Из списков и найденные сами", "all" to "Все сайты"), "По списку спокойнее: остальные сайты обход не трогает.") }
        Group("Свои сайты", "По одному в строке, поддомены входят. Сайты .ru, .рф и .su обходятся, только если они есть здесь.") {
            Column(Modifier.padding(16.dp)) {
                OutlinedTextField(list ?: "", { list = it }, Modifier.fillMaxWidth(), minLines = 3, maxLines = 10, placeholder = { Text("example.com") }, shape = MaterialTheme.shapes.medium)
                if (list != null && list!!.trim() != saved.trim()) Button({
                    scope.launch {
                        val r = Mod.ctl("zlist-set", list!!.trim().split(Regex("\\s+")).joinToString(" "))
                        if (r.startsWith("ERR")) Mod.say(r.removePrefix("ERR ").replaceFirstChar { it.uppercase() }) else { Mod.say("Список сохранён"); list = null; load(); Mod.applyLater() }
                    }
                }, Modifier.padding(top = 10.dp)) { Text("Сохранить") }
            }
        }
        Group("Проверить сайт", "Мимо VPN: сначала как есть, потом с обходом.") {
            Column(Modifier.padding(horizontal = 16.dp).padding(top = 12.dp)) {
                OutlinedTextField(host, { host = it.trim() }, Modifier.fillMaxWidth(), singleLine = true, placeholder = { Text("youtube.com") }, shape = MaterialTheme.shapes.medium)
            }
            ActionRow("Открывается ли", button = "Проверить", enabled = host.contains('.')) { siteTest(host.removePrefix("https://").removePrefix("http://").substringBefore('/').lowercase()) }
        }
        if (auto.isNotEmpty()) Group("Добавлены модулем · ${auto.size}", "Сайты, которые сбоили; модуль добавил их в обход сам.") {
            Text(auto.take(60).joinToString(", ") + if (auto.size > 60) " …" else "", Modifier.padding(16.dp), style = ty.bodySmall)
            TextButton({ scope.launch { Mod.ctl("zauto-clear"); load(); Mod.say("Список очищен") } }, Modifier.padding(horizontal = 8.dp)) { Text("Очистить") }
        }
    }
}

private suspend fun siteTest(host: String): String {
    val out = Mod.ctlOwn("sitetest", host, timeout = 60)
    if (out.startsWith("ERR")) return "Ошибка: " + out.removePrefix("ERR ")
    fun open(k: String): Pair<Boolean, String>? = out.lines().firstOrNull { it.startsWith("$k ") }?.split(' ')?.let { f ->
        val code = f.getOrElse(1) { "000" }
        (code != "000") to if (code != "000") "открывается (${f.getOrElse(2) { "" }} с)" else "не открывается"
    }
    val a = open("direct")
    val b = open("zapret")
    return listOfNotNull(a?.let { "Без обхода: ${it.second}" }, b?.let { "С обходом: ${it.second}" }).joinToString("\n").ifEmpty { "Ошибка: модуль не ответил" }
}

/** Ступени доступности: ok, tcp — адрес молчит, tls — рвут по имени, data:КБ — встало посреди передачи. */
private fun stageText(s: String): String = when {
    s == "ok" -> "открывается"
    s == "tcp" -> "адрес закрыт"
    s == "tls" -> "обрывается при подключении"
    s == "nohttp" || s == "proto" -> "подключается, но не отвечает"
    s.startsWith("data") -> "встаёт на " + s.substringAfter(':', "?") + " КБ"
    else -> "не проверено"
}

/** Строка zscan-reach «сайт|адрес|напрямую|через обход» -> имя, вывод, открылось ли без VPN. */
internal fun reachRow(l: String): Triple<String, String, Boolean>? {
    val f = l.trim().split('|')
    if (f.size < 4) return null
    val name = when {
        f[0].endsWith(".web.telegram.org") -> "Telegram"
        f[0].endsWith(".googlevideo.com") -> "Видео YouTube"
        else -> f[0].removePrefix("www.")
    }
    return Triple(name, when {
        f[2] == "ok" -> "напрямую"
        f[3] == "ok" -> "через обход"
        f[2] == "tcp" -> "только VPN: адрес закрыт"
        f[3] == "-" -> "напрямую " + stageText(f[2])
        else -> "с обходом " + stageText(f[3])
    }, f[2] == "ok" || f[3] == "ok")
}

private fun tgMissing(dcs: String) = listOf("1", "2", "3", "4", "5") - dcs.split(',').toSet()
internal fun tgServers(dcs: String) = tgMissing(dcs).let { if (it.isEmpty()) "работает" else "отвечают не все серверы, молчат " + it.joinToString(", ") }

/** Telegram без VPN: адрес, TLS, ответ серверов, объём — как есть и с обходом. */
suspend fun telegramTest(): String {
    val out = Mod.ctlOwn("sitetest", "telegram", timeout = 90)
    if (out.startsWith("ERR")) return "Ошибка: " + out.removePrefix("ERR ")
    fun stage(k: String) = out.lines().firstOrNull { it.startsWith("$k ") }?.split(' ')?.let { f ->
        val r = f.getOrElse(1) { "" }
        (if (r == "ok" && tgMissing(f.getOrElse(4) { "" }).any { it == "2" || it == "4" }) "part" else r) to when (r) {
            "ok" -> tgServers(f.getOrElse(4) { "" })
            "data" -> stageText("data:" + ((f.getOrElse(3) { "0" }.toIntOrNull() ?: 0) / 1024))
            else -> stageText(r)
        }
    }
    val d = stage("direct") ?: return "Ошибка: модуль не ответил"
    val z = stage("zapret")
    val hint = when {
        d.first == "ok" -> "Обход и VPN для Telegram не нужны."
        z?.first == "ok" -> "Помогает обход."
        d.first == "part" || z?.first == "part" -> "Часть серверов закрыта: у части аккаунтов нужен VPN или WARP."
        d.first == "tcp" -> "Обход не поможет: включите VPN или WARP."
        else -> "Попробуйте подбор стратегии, иначе нужен VPN или WARP."
    }
    return listOfNotNull("Напрямую: ${d.second}", z?.let { "С обходом: ${it.second}" }, hint).joinToString("\n")
}

@Composable
fun VideoPage(back: () -> Unit) {
    val conf by Mod.conf.collectAsState()
    // телефону подделка идёт только вместе с закрытием, раздаче — и сама по себе (как в демоне)
    val quicPhone = if (conf["QUIC_BLOCK_YT"] != "1") "off" else if (conf["QUIC_YT_FAKE"] == "1") "fake" else "block"
    val quicTether = if (conf["ZAPRET_QUIC_FAKE"] == "1") "fake" else if (conf["ZAPRET_QUIC_BLOCK"] == "1") "block" else "off"
    val z = conf["ZAPRET_ENABLE"] == "1"
    PageScaffold("YouTube, Instagram и QUIC", back) {
        Group("YouTube") {
            SwitchRow("YT_DEAD_FAILFAST", "Повторять зависшие соединения", "Видео не начинается — соединение рвётся сразу, и YouTube открывает новое, не дожидаясь минуты.", z)
            Line()
            val v = when { conf["YT_RACE"] == "1" && conf["YT_WSSIZE_RAMP"] == "1" -> "race"; conf["YT_WSSIZE_RAMP"] == "1" && conf["YT_RAMP_REQ"] == "1" -> "req"; conf["YT_WSSIZE_RAMP"] == "1" -> "ramp"; else -> "off" }
            PickRow("Если видеосервер молчит", "Приём действует только на серверы, которые дважды замолчали.", v, listOf("req" to "Просить видео маленькими частями", "ramp" to "Маленькие части только вначале", "race" to "Несколько соединений сразу, полная скорость", "off" to "Ничего не делать"), z && conf["YT_DEAD_FAILFAST"] == "1") {
                Mod.set("YT_WSSIZE_RAMP" to (if (it == "off") "0" else "1"), "YT_RAMP_REQ" to (if (it == "req") "1" else "0"), "YT_RACE" to (if (it == "race") "1" else "0"))
            }
            Line()
            SwitchRow("YT_GGC_BLOCK", "Не брать видео у оператора", "Видео идёт с серверов Google, а не с кэша оператора. Не включайте, если без кэша видео не грузится.", z)
        }
        Group("Instagram, Facebook, WhatsApp") {
            SwitchRow("DNS_META_EU", "Европейские адреса", "Открываются с обходом, без VPN. Нужен зашифрованный DNS.", conf["DNSPROXY_ENABLE"] == "1")
            Line()
            SwitchRow("META_SWAP", "Выручать при сбоях сети", "Мобильный оператор временами не пускает новые соединения к Instagram и WhatsApp — модуль отдаёт приложениям запасные.", z && conf["ZAPRET_PHONE"] == "1")
        }
        val q = listOf("fake" to "Пробивать", "block" to "Закрыть", "off" to "Как есть")
        Group("QUIC", "QUIC — протокол видео поверх UDP. «Закрыть» переводит приложения на обычный HTTPS, «Пробивать» пускает QUIC через обход.") {
            SegmentsRow("YouTube и Google Play", null, q, quicPhone) {
                Mod.set("QUIC_BLOCK_YT" to (if (it == "off") "0" else "1"), "QUIC_YT_FAKE" to (if (it == "fake") "1" else "0"))
            }
            Line()
            SegmentsRow("Устройства в раздаче", null, q, quicTether, z) {
                Mod.set("ZAPRET_QUIC_BLOCK" to (if (it == "off") "0" else "1"), "ZAPRET_QUIC_FAKE" to (if (it == "fake") "1" else "0"))
            }
            Line()
            AppsRow("QUIC_BLOCK_APPS", "Закрыть QUIC приложениям", "Помогает, когда в приложении не грузится часть картинок.")
        }
    }
}
