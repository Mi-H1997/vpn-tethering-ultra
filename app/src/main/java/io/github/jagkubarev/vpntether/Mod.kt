package io.github.jagkubarev.vpntether

import android.content.Context
import android.os.SystemClock
import android.util.Base64
import android.util.Log
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import kotlin.math.max

const val TAG = "vt_app"

/** Состояние своего VPN модуля (webctl.sh vpn status). */
data class Vpn(
    val state: String = "off", val server: String = "", val name: String = "", val main: String = "", val fallback: Boolean = false,
    val since: Long = 0, val latency: Int = 0, val err: String = "", val rx: Long = 0, val tx: Long = 0,
    // Процесс может держать маршруты и повторять запуск даже при ошибке ядра.
    val on: Boolean = state != "off",
)

data class Server(
    val id: String, val sub: String, val name: String, val label: String, val host: String, val err: String, val ping: Int,
    val link: Boolean, val insecure: Boolean,
)

data class Sub(
    val id: String, val name: String, val host: String, val updated: Long, val err: String, val used: Long, val total: Long, val expire: Long,
)

data class Servers(val selected: String = "", val subs: List<Sub> = emptyList(), val list: List<Server> = emptyList(), val loaded: Boolean = false) {
    val current get() = list.firstOrNull { it.id == selected }
}

/** Скорость: байт в секунду сейчас и за последнюю минуту. */
data class Speed(val down: Long = 0, val up: Long = 0, val history: List<Long> = emptyList())

/** Связь с модулем: всё — через его webctl.sh от root, теми же командами, что у WebUI. */
object Mod {
    const val DIR = "/data/adb/modules/vpn-to-hotspot-usb"
    const val NEED = 33104 // versionCode модуля, в котором появился свой VPN

    enum class Access { CHECK, NO_ROOT, NO_MODULE, OLD, OK }

    // короткие команды и опрос — в своём шелле: замер серверов или подбор на минуту их не держит
    private val quick = RootShell()
    private val slow = RootShell()

    val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    val access = MutableStateFlow(Access.CHECK)
    val vpn = MutableStateFlow(Vpn())
    val speed = MutableStateFlow(Speed())
    val servers = MutableStateFlow(Servers())
    val conf = MutableStateFlow<Map<String, String>>(emptyMap())
    val status = MutableStateFlow<Map<String, String>>(emptyMap())
    val busy = MutableStateFlow(0)             // замеры и обновления в работе
    val applying = MutableStateFlow(false)     // настройки записаны, модуль их принимает
    val messages = MutableSharedFlow<String>(extraBufferCapacity = 8, onBufferOverflow = BufferOverflow.DROP_OLDEST)

    private var defaults: Map<String, String> = emptyMap()

    fun say(text: String) { messages.tryEmit(text) }

    // ---- команды

    private fun script(args: Array<out String>) = "sh $DIR/webctl.sh " + args.joinToString(" ") { RootShell.quote(it) }

    suspend fun sh(script: String, long: Boolean = false, timeout: Long = 60): RootShell.Result = withContext(Dispatchers.IO) {
        val r = (if (long) slow else quick).run(script, timeout)
        if (r.code != 0 && r.err.isNotBlank()) Log.w(TAG, "код ${r.code}: ${r.err.take(300)}")
        r
    }

    suspend fun ctl(vararg a: String, long: Boolean = false, timeout: Long = 60): String = sh(script(a), long, timeout).out.trim()

    /** Долгая команда со своим шеллом: диагностика и отправка логов не держат ни опрос, ни замеры. */
    suspend fun ctlOwn(vararg a: String, timeout: Long = 300): String = withContext(Dispatchers.IO) {
        val s = RootShell()
        try { s.run(script(a), timeout).out.trim() } finally { s.close() }
    }

    /** Команда своего VPN: ответ — JSON; не ответила — {"ok":false}. */
    suspend fun vpnCmd(vararg a: String, long: Boolean = false, timeout: Long = 60): JSONObject {
        val r = sh(script(arrayOf("vpn", *a)), long, timeout)
        return runCatching { JSONObject(r.out.trim()) }.getOrElse {
            Log.e(TAG, "vpn ${a.first()}: код ${r.code} ${r.out.take(200)} ${r.err.take(200)}")
            JSONObject().put("ok", false).put("err", r.err.ifBlank { "Модуль не ответил" })
        }
    }

    // ---- вход

    private var checking: Job? = null

    fun check(force: Boolean = false) {
        if (checking?.isActive == true || (!force && access.value == Access.OK)) return
        checking = scope.launch {
            access.value = Access.CHECK
            val r = sh("id -u; sed -n 's/^versionCode=//p' $DIR/module.prop 2>/dev/null; [ -f $DIR/webctl.sh ] && echo MOD", timeout = 60)
            val l = r.out.lines().map { it.trim() }
            access.value = when {
                l.firstOrNull() != "0" -> Access.NO_ROOT.also { Log.w(TAG, "нет root: код ${r.code} ${r.err}") }
                "MOD" !in l -> Access.NO_MODULE
                (l.getOrNull(1)?.toIntOrNull() ?: 0) < NEED -> Access.OLD
                else -> Access.OK
            }
            if (access.value == Access.OK) {
                refreshVpn()
                loadServers()
                refreshStatus()
                loadConf()
            }
        }
    }

    // ---- состояние

    private var lastAt = 0L
    private var lastRx = 0L
    private var lastTx = 0L

    suspend fun refreshVpn() {
        val j = vpnCmd("status")
        if (!j.has("state")) return
        val v = Vpn(
            j.optString("state", "off"), j.optString("server"), j.optString("name"), j.optString("main"), j.optBoolean("fallback"),
            j.optLong("since"), j.optInt("latency"), j.optString("err"), j.optLong("rx"), j.optLong("tx"),
            on = j.optBoolean("running", j.optString("state", "off") != "off"),
        )
        val now = SystemClock.elapsedRealtime()
        // ядро перезапускается и счётчиков не дало — это не скачок скорости
        if (v.on && v.rx + v.tx == 0L && lastRx > 0 && v.since == vpn.value.since) { vpn.value = v.copy(rx = lastRx, tx = lastTx); return }
        val dt = now - lastAt
        if (v.on && lastAt > 0 && dt in 300..15_000) {
            // счётчик упал — ядро перезапущено, устройство новое
            val d = max(0, v.rx - lastRx) * 1000 / dt
            val u = max(0, v.tx - lastTx) * 1000 / dt
            speed.update { Speed(d, u, (it.history + (d + u)).takeLast(60)) }
        } else if (!v.on) speed.value = Speed()
        lastAt = now; lastRx = v.rx; lastTx = v.tx
        vpn.value = v
    }

    suspend fun refreshStatus() {
        val out = ctl("status")
        if (out.isNotEmpty()) status.value = parse(out) + (target?.let { mapOf("target" to it) } ?: emptyMap())
    }

    fun parse(text: String) = text.lines().mapNotNull { l -> l.indexOf('=').takeIf { it > 0 }?.let { l.substring(0, it) to l.substring(it + 1).trim() } }.toMap()

    suspend fun loadServers() {
        val j = vpnCmd("list")
        if (!j.optBoolean("ok")) return
        val subs = j.optJSONArray("subs")
        val list = j.optJSONArray("servers")
        servers.value = Servers(
            j.optString("selected"),
            (0 until (subs?.length() ?: 0)).map { i ->
                subs!!.getJSONObject(i).run {
                    Sub(optString("id"), optString("name"), optString("host"), optLong("updated"), optString("err"), optLong("used"), optLong("total"), optLong("expire"))
                }
            },
            (0 until (list?.length() ?: 0)).map { i ->
                list!!.getJSONObject(i).run {
                    Server(
                        optString("id"), optString("sub"), optString("name"), optString("label"), optString("host"), optString("err"), optInt("ping"),
                        optBoolean("link"), optBoolean("insecure"),
                    )
                }
            },
            true,
        )
    }

    // ---- VPN

    private fun <T> work(block: suspend () -> T) = scope.launch {
        busy.update { it + 1 }
        try { block() } finally { busy.update { it - 1 } }
    }

    fun connect(id: String = "") = scope.launch {
        vpn.update { Vpn(state = "connecting", server = id.ifEmpty { servers.value.selected }, name = (servers.value.list.firstOrNull { s -> s.id == id } ?: servers.value.current)?.name ?: "") }
        val j = if (id.isEmpty()) vpnCmd("up") else vpnCmd("up", id)
        if (!j.optBoolean("ok")) { say(j.optString("err")); vpn.value = Vpn() }
        if (id.isNotEmpty()) loadServers()
        delay(300)
        refreshVpn()
    }

    fun disconnect() = scope.launch {
        vpn.value = Vpn()
        val j = vpnCmd("down")
        if (!j.optBoolean("ok")) say(j.optString("err").ifBlank { "Не удалось отключить VPN" })
        refreshVpn()
        delay(2500)
        refreshStatus()
    }

    /** Нажатие на сервер: при включённом VPN — перейти на него, при выключенном — только выбрать. */
    fun choose(s: Server) = scope.launch {
        if (s.err.isNotEmpty()) { say(s.err); return@launch }
        servers.update { it.copy(selected = s.id) }
        if (vpn.value.on) vpn.update { Vpn(state = "connecting", server = s.id, name = s.name) }
        val j = vpnCmd("select", s.id)
        if (!j.optBoolean("ok")) say(j.optString("err"))
        loadServers()
        refreshVpn()
    }

    /** Ссылки, подписки или JSON; много текста — через файл: у аргумента команды есть предел. */
    suspend fun add(ctx: Context, text: String): String? {
        busy.update { it + 1 }
        try {
            val f = File(ctx.cacheDir, "add.txt")
            f.writeText(text)
            val j = vpnCmd("add-file", f.path, long = true, timeout = 90)
            f.delete()
            if (!j.optBoolean("ok")) return j.optString("err").ifBlank { "Не удалось добавить" }
            loadServers()
            val n = j.optInt("added")
            val subs = j.optInt("subs")
            val dup = j.optInt("dup")
            val bad = j.optInt("bad")
            say(
                listOfNotNull(
                    if (n > 0) "Добавлено: ${plural(n, "сервер", "сервера", "серверов")}" else null,
                    if (subs > 0) plural(subs, "подписка", "подписки", "подписок") else null,
                    if (dup > 0) "уже были: $dup" else null,
                    if (bad > 0) "не разобрано: $bad" else null,
                    j.optString("err").ifBlank { null },
                ).joinToString(" · ").ifBlank { "Готово" },
            )
            return null
        } finally {
            busy.update { it - 1 }
        }
    }

    fun ping(what: String = "") = work {
        val j = vpnCmd(*(if (what.isEmpty()) arrayOf("ping") else arrayOf("ping", what)), long = true, timeout = 120)
        if (!j.optBoolean("ok")) say(j.optString("err").ifBlank { "Замер не удался" })
        loadServers()
    }

    fun updateSubs(id: String = "") = work {
        val j = vpnCmd(*(if (id.isEmpty()) arrayOf("sub-update") else arrayOf("sub-update", id)), long = true, timeout = 120)
        say(j.optString("err").ifBlank { if (j.optBoolean("ok")) "Подписки обновлены" else "Не удалось обновить" })
        loadServers()
    }

    fun edit(vararg a: String) = scope.launch {
        val j = vpnCmd(*a)
        if (!j.optBoolean("ok")) say(j.optString("err"))
        loadServers()
        refreshVpn()
    }

    fun b64(s: String): String = Base64.encodeToString(s.toByteArray(), Base64.NO_WRAP)

    // ---- настройки: vpn_tether.conf

    suspend fun loadConf() {
        val d = HashMap<String, String>()
        val u = HashMap<String, String>()
        ctl("conf", timeout = 90).lines().forEach { l ->
            val i = l.indexOf('=')
            if (i > 2) when (l[0]) {
                'D' -> d[l.substring(2, i)] = l.substring(i + 1)
                'U' -> u[l.substring(2, i)] = l.substring(i + 1).trim().trim('"', '\'')
            }
        }
        if (d.isEmpty()) return
        defaults = d
        conf.value = d + u.filterKeys { it in d }
    }

    private var applyJob: Job? = null
    @Volatile private var target: String? = null   // режим раздачи, который модуль сейчас принимает

    /** Записать настройки сразу, а модулю сказать один раз — через секунду после последнего изменения. */
    fun set(vararg kv: Pair<String, String>) {
        val before = conf.value
        conf.update { it + kv }
        scope.launch {
            for ((k, v) in kv) {
                val r = ctl("set", k, v)
                if (r != "OK") {
                    conf.update { it + (k to (before[k] ?: "")) }
                    say(r.removePrefix("ERR ").replaceFirstChar { it.uppercase() }.ifBlank { "Не удалось сохранить" })
                    return@launch
                }
            }
            applyLater()
        }
    }

    fun isDefault(k: String) = conf.value[k] == defaults[k]

    fun applyLater() {
        applyJob?.cancel()
        applying.value = true
        applyJob = scope.launch {
            delay(1000)
            val r = ctl("apply")
            if (r.startsWith("OK ")) {
                val token = r.removePrefix("OK ")
                for (i in 0 until 40) { if (ctl("ack") == token) break; delay(500) }
            } else vpnCmd("reload") // демон не запущен: свой VPN настройки возьмёт и без него
            applying.value = false
            refreshStatus()
        }
    }

    fun restart() = work {
        say("Запускаю модуль…")
        val r = ctlOwn("restart", timeout = 90)
        say(if (r.startsWith("OK")) "Модуль запущен" else r.removePrefix("ERR ").replaceFirstChar { it.uppercase() })
        refreshStatus()
    }

    /** Раздача: через VPN или напрямую. */
    fun toggleMode() = scope.launch {
        applying.value = true
        // выбор виден сразу: первый переход напрямую запускает обход и идёт до полуминуты
        target = if (status.value["target"] == "direct") "vpn" else "direct"
        status.update { it + ("target" to target!!) }
        val r = ctl("toggle")
        if (r.startsWith("OK ")) {
            val token = r.removePrefix("OK ")
            for (i in 0 until 90) { delay(500); if (ctl("ack") == token) break }
        } else say(r.removePrefix("ERR ").replaceFirstChar { it.uppercase() })
        target = null
        applying.value = false
        refreshStatus()
    }
}

fun plural(n: Int, one: String, few: String, many: String): String {
    val w = when {
        n % 10 == 1 && n % 100 != 11 -> one
        n % 10 in 2..4 && n % 100 !in 12..14 -> few
        else -> many
    }
    return "$n $w"
}

fun bytes(n: Long): String = when {
    n < 1000 -> "$n Б"
    n < 1_000_000 -> "${n / 1000} КБ"
    n < 100_000_000 -> String.format(java.util.Locale("ru"), "%.1f МБ", n / 1e6)
    n < 1_000_000_000 -> "${n / 1_000_000} МБ"
    else -> String.format(java.util.Locale("ru"), "%.2f ГБ", n / 1e9)
}

/** Скорость — в мегабитах, как у операторов и в замерах: число и единица отдельно. */
fun bits(bytesPerSec: Long): Pair<String, String> {
    val b = bytesPerSec * 8.0
    return when {
        b < 1e6 -> (b / 1e3).toInt().toString() to "Кбит/с"
        b < 1e8 -> String.format(java.util.Locale("ru"), "%.1f", b / 1e6) to "Мбит/с"
        else -> (b / 1e6).toInt().toString() to "Мбит/с"
    }
}
