package io.github.jagkubarev.vpntether

import android.view.HapticFeedbackConstants
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.KeyboardArrowRight
import androidx.compose.material.icons.rounded.PowerSettingsNew
import androidx.compose.material.icons.rounded.WifiTethering
import androidx.compose.material3.Button
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.scale
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.ln
import kotlin.math.sin

@Composable
fun HomePage(go: (Tab) -> Unit, add: () -> Unit, scan: () -> Unit) {
    val vpn by Mod.vpn.collectAsState()
    val speed by Mod.speed.collectAsState()
    val servers by Mod.servers.collectAsState()
    val st by Mod.status.collectAsState()
    Every(1000) { Mod.refreshVpn() }
    Every(4000) { Mod.refreshStatus() }

    Column(Modifier.fillMaxSize()) {
        PageHeader("VPN Tether")
        Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp).padding(bottom = 24.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            val empty = servers.loaded && servers.list.isEmpty()
            PowerDial(vpn, speed.down + speed.up, enabled = !empty) { if (vpn.on) Mod.disconnect() else Mod.connect() }
            StateText(vpn, empty)
            Spacer(Modifier.height(18.dp))
            if (empty) Empty(add, scan)
            else {
                AnimatedVisibility(vpn.on) { Column { SpeedCard(vpn, speed); Spacer(Modifier.height(12.dp)) } }
                Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    if (vpn.fallback) Banner("«${vpn.main}» не отвечает. Работает запасной сервер, модуль вернётся сам, когда основной оживёт.")
                    ServerCard(servers.list.firstOrNull { it.id == vpn.server && vpn.on } ?: servers.current, vpn) { go(Tab.SERVERS) }
                }
            }
            Spacer(Modifier.height(12.dp))
            TetherCard(st, vpn) { go(Tab.TETHER) }
            if (st["daemon"] == "0") {
                Spacer(Modifier.height(12.dp))
                if ((st["uptime"]?.toLongOrNull() ?: 999) < 90) Banner("Модуль запускается после перезагрузки…", warn = false)
                else Banner("Модуль не запущен: раздача и обход не работают.", "Запустить") { Mod.restart() }
            }
        }
    }
}

/** Большая кнопка. Вокруг — шкала из рисок: при подключении по ней бежит дуга, при работе она показывает скорость. */
@Composable
private fun PowerDial(vpn: Vpn, bytesPerSec: Long, enabled: Boolean, onClick: () -> Unit) {
    val view = LocalView.current
    val source = remember { MutableInteractionSource() }
    val pressed by source.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.95f else 1f, spring(stiffness = 500f), label = "scale")
    val x = LocalExtra.current
    val wait = vpn.state == "connecting"
    val trouble = vpn.state == "noreply" || vpn.state == "nonet" || vpn.state == "error"
    val accent = if (trouble) x.warn else cs.primary
    val disc by animateColorAsState(if (vpn.on) accent else cs.surfaceContainerLow, tween(350), label = "disc")
    val icon by animateColorAsState(if (vpn.on) (if (trouble && x.dark) Color(0xFF3B2A12) else cs.onPrimary) else if (enabled) cs.primary else cs.outline, tween(350), label = "icon")
    // шкала логарифмическая: 100 Кбит/с — начало, 500 Мбит/с — конец
    val mbit = bytesPerSec * 8 / 1e6
    val level by animateFloatAsState(if (vpn.state != "up" || mbit < 0.1) 0f else (ln(mbit / 0.1) / ln(5000.0)).toFloat().coerceIn(0.02f, 1f), tween(700), label = "level")
    val turn by if (wait) rememberInfiniteTransition(label = "turn").animateFloat(0f, 1f, infiniteRepeatable(tween(1300, easing = LinearEasing), RepeatMode.Restart), label = "turn")
    else remember { androidx.compose.runtime.mutableFloatStateOf(0f) }
    val idle = cs.outlineVariant
    val halo = accent.copy(alpha = if (x.dark) 0.16f else 0.12f)
    Box(Modifier.padding(top = 4.dp).size(264.dp).scale(scale), Alignment.Center) {
        Canvas(Modifier.fillMaxSize()) {
            val r = size.minDimension / 2
            if (vpn.on) drawCircle(Brush.radialGradient(listOf(halo, Color.Transparent), radius = r), r)
            val n = 72
            for (i in 0 until n) {
                val p = i / n.toFloat()
                val a = (p * 2 * PI - PI / 2)
                val lit = when {
                    wait -> (1f - ((turn - p + 1f) % 1f) / 0.45f).coerceIn(0f, 1f)
                    vpn.state == "up" -> if (p <= level) 1f else 0.28f
                    trouble -> 0.5f
                    else -> 0f
                }
                val len = 9.dp.toPx() + 5.dp.toPx() * (if (vpn.state == "up" && p <= level) 1f else 0f)
                val r0 = r - 20.dp.toPx()
                val c = if (lit > 0f) androidx.compose.ui.graphics.lerp(idle, accent, lit) else idle
                drawLine(
                    c, center + Offset((r0 * cos(a)).toFloat(), (r0 * sin(a)).toFloat()), center + Offset(((r0 + len) * cos(a)).toFloat(), ((r0 + len) * sin(a)).toFloat()),
                    3.dp.toPx(), StrokeCap.Round,
                )
            }
        }
        Surface(
            Modifier.size(184.dp).clickable(source, null, enabled, role = Role.Switch, onClickLabel = if (vpn.on) "Выключить VPN" else "Включить VPN") {
                view.performHapticFeedback(HapticFeedbackConstants.CONTEXT_CLICK); onClick()
            },
            CircleShape, disc, shadowElevation = if (vpn.on) 10.dp else 4.dp, tonalElevation = 0.dp,
        ) { Box(contentAlignment = Alignment.Center) { Icon(Icons.Rounded.PowerSettingsNew, if (vpn.on) "Выключить VPN" else "Включить VPN", Modifier.size(82.dp), tint = icon) } }
    }
}

@Composable
private fun StateText(vpn: Vpn, empty: Boolean) {
    val title = when (vpn.state) {
        "up" -> "Подключено"
        "connecting" -> "Подключаюсь…"
        "noreply" -> "Сервер молчит"
        "nonet" -> "Нет интернета"
        "error" -> "Не подключается"
        else -> if (empty) "Нет серверов" else "VPN выключен"
    }
    var now by remember { mutableLongStateOf(System.currentTimeMillis() / 1000) }
    LaunchedEffect(vpn.since) { while (vpn.since > 0) { now = System.currentTimeMillis() / 1000; delay(500) } }
    Text(title, style = ty.headlineSmall, color = if (vpn.state in listOf("noreply", "nonet", "error")) LocalExtra.current.warn else cs.onSurface)
    val sub = when {
        vpn.state == "up" && vpn.since > 0 -> clock(now - vpn.since)
        vpn.err.isNotEmpty() -> vpn.err + if (vpn.state == "noreply") ". Пробую снова" else ""
        vpn.state == "connecting" -> vpn.name
        vpn.state == "off" && !empty -> "Нажмите, чтобы включить"
        else -> ""
    }
    Text(sub, Modifier.padding(top = 4.dp, start = 24.dp, end = 24.dp), style = ty.bodyLarge.merge(Digits), color = cs.onSurfaceVariant, textAlign = TextAlign.Center)
}

fun clock(s: Long): String {
    val t = abs(s)
    return if (t >= 86400) "${plural((t / 86400).toInt(), "день", "дня", "дней")} %02d:%02d".format(t % 86400 / 3600, t % 3600 / 60) else "%02d:%02d:%02d".format(t / 3600, t % 3600 / 60, t % 60)
}

@Composable
private fun SpeedCard(vpn: Vpn, s: Speed) {
    Surface(Modifier.fillMaxWidth(), shape = MaterialTheme.shapes.large, color = cs.surfaceContainerLow) {
        Box {
            Graph(s.history, Modifier.matchParentSize())
            Row(Modifier.padding(horizontal = 20.dp, vertical = 16.dp)) {
                Metric("Загрузка", s.down, vpn.rx, Modifier.weight(1f))
                Metric("Отдача", s.up, vpn.tx, Modifier.weight(1f))
                Column(Modifier.width(64.dp)) {
                    Text("Ответ", style = ty.labelMedium, color = cs.onSurfaceVariant)
                    Text(if (vpn.latency > 0) "${vpn.latency}" else "—", style = ty.titleLarge.merge(Digits))
                    Text("мс", style = ty.labelMedium, color = cs.onSurfaceVariant)
                }
            }
        }
    }
}

@Composable
private fun Metric(title: String, now: Long, total: Long, modifier: Modifier) {
    val (v, u) = bits(now)
    Column(modifier) {
        Text(title, style = ty.labelMedium, color = cs.onSurfaceVariant)
        Row(verticalAlignment = Alignment.Bottom) {
            Text(v, style = ty.titleLarge.merge(Digits))
            Text(" $u", Modifier.padding(bottom = 2.dp), style = ty.labelMedium, color = cs.onSurfaceVariant)
        }
        Text("всего ${bytes(total)}", style = ty.labelMedium.merge(Digits), color = cs.onSurfaceVariant)
    }
}

/** Скорость за последнюю минуту — заливкой под цифрами. */
@Composable
private fun Graph(h: List<Long>, modifier: Modifier) {
    val c = cs.primary
    Canvas(modifier) {
        if (h.size < 2) return@Canvas
        val top = (h.max()).coerceAtLeast(25_000).toFloat()
        val step = size.width / 59
        val x0 = size.width - step * (h.size - 1)
        fun pt(i: Int) = Offset(x0 + step * i, size.height - size.height * 0.62f * (h[i] / top))
        val line = Path().apply { moveTo(pt(0).x, pt(0).y); for (i in 1 until h.size) { val a = pt(i - 1); val b = pt(i); cubicTo((a.x + b.x) / 2, a.y, (a.x + b.x) / 2, b.y, b.x, b.y) } }
        val area = Path().apply { addPath(line); lineTo(size.width, size.height); lineTo(x0, size.height); close() }
        drawPath(area, Brush.verticalGradient(listOf(c.copy(alpha = 0.18f), c.copy(alpha = 0.02f)), 0f, size.height))
        drawPath(line, c.copy(alpha = 0.45f), style = Stroke(1.5.dp.toPx()))
    }
}

@Composable
private fun ServerCard(s: Server?, vpn: Vpn, onClick: () -> Unit) {
    Surface(onClick, Modifier.fillMaxWidth(), shape = MaterialTheme.shapes.large, color = cs.surfaceContainerLow) {
        Row(Modifier.heightIn(min = 68.dp).padding(horizontal = 16.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
            Badge(s?.name ?: "?")
            Column(Modifier.weight(1f).padding(horizontal = 14.dp)) {
                Text(s?.let { plainName(it.name) } ?: "Выберите сервер", style = ty.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                if (s != null) Text(s.label, style = ty.bodySmall, color = cs.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            if (s != null && !vpn.on) PingText(s.ping)
            Icon(Icons.AutoMirrored.Rounded.KeyboardArrowRight, null, tint = cs.outline)
        }
    }
}

@Composable
private fun TetherCard(st: Map<String, String>, vpn: Vpn, onClick: () -> Unit) {
    val ifs = st["ifaces"]?.split(' ', ',', '/')?.filter { it.isNotEmpty() } ?: emptyList()
    val toVpn = st["target"] != "direct"
    val up = vpn.on || st["vpn_up"] == "1"
    val (t, d) = when {
        st.isEmpty() -> "Раздача" to "Узнаю состояние…"
        ifs.isEmpty() -> "Раздача выключена" to if (toVpn) "Включите точку доступа — пойдёт через VPN" else "Включите точку доступа — пойдёт напрямую"
        toVpn && up -> "Раздача через VPN" to "Устройства получают тот же VPN, что и телефон"
        toVpn && st["mode"] == "blocked" -> "Раздача ждёт VPN" to "Без VPN интернет устройствам закрыт"
        toVpn -> "Раздача напрямую" to "VPN выключен; включите — раздача перейдёт на него сама"
        else -> "Раздача напрямую" to "Мимо VPN, с обходом блокировок"
    }
    Surface(onClick, Modifier.fillMaxWidth(), shape = MaterialTheme.shapes.large, color = cs.surfaceContainerLow) {
        Row(Modifier.heightIn(min = 68.dp).padding(horizontal = 16.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
            Surface(Modifier.size(42.dp), CircleShape, if (ifs.isNotEmpty()) cs.primaryContainer else cs.surfaceVariant) {
                Box(contentAlignment = Alignment.Center) { Icon(Icons.Rounded.WifiTethering, null, Modifier.size(22.dp), tint = if (ifs.isNotEmpty()) cs.onPrimaryContainer else cs.onSurfaceVariant) }
            }
            Column(Modifier.weight(1f).padding(horizontal = 14.dp)) {
                Text(t, style = ty.titleMedium)
                Text(d, style = ty.bodySmall, color = cs.onSurfaceVariant)
            }
            Icon(Icons.AutoMirrored.Rounded.KeyboardArrowRight, null, tint = cs.outline)
        }
    }
}

@Composable
private fun Empty(add: () -> Unit, scan: () -> Unit) {
    Surface(Modifier.fillMaxWidth(), shape = MaterialTheme.shapes.large, color = cs.surfaceContainerLow) {
        Column(Modifier.padding(20.dp)) {
            Text("Добавьте сервер или подписку", style = ty.titleMedium)
            Text(
                "Ссылку даёт ваш VPN-сервис или ваш сервер: vless, vmess, trojan, ss, hysteria2, socks, http, адрес подписки или JSON sing-box. Своих серверов у приложения нет.",
                Modifier.padding(top = 6.dp, bottom = 16.dp), style = ty.bodyMedium, color = cs.onSurfaceVariant,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Button(add, Modifier.weight(1f)) { Text("Вставить ссылку") }
                FilledTonalButton(scan) { Text("QR-код") }
            }
        }
    }
}

/** Кружок с флагом из имени сервера; флага нет — первые буквы. */
@Composable
fun Badge(name: String, selected: Boolean = false) {
    val flag = flagOf(name)
    Surface(Modifier.size(42.dp), CircleShape, if (selected) cs.primaryContainer else cs.surfaceVariant) {
        Box(contentAlignment = Alignment.Center) {
            if (flag != null) Text(flag, style = ty.titleLarge)
            else Text(plainName(name).filter { it.isLetterOrDigit() }.take(2).uppercase().ifEmpty { "?" }, style = ty.titleSmall, fontWeight = FontWeight.SemiBold, color = if (selected) cs.onPrimaryContainer else cs.onSurfaceVariant)
        }
    }
}

private val FLAG = Regex("[\\x{1F1E6}-\\x{1F1FF}]{2}")

fun flagOf(name: String): String? = FLAG.find(name)?.value

fun plainName(name: String): String = FLAG.replace(name, "").trim().trim('|', '-', '·').trim().ifEmpty { name }

@Composable
fun PingText(ms: Int, modifier: Modifier = Modifier) {
    if (ms == 0) return
    val x = LocalExtra.current
    Text(if (ms < 0) "нет ответа" else "$ms мс", modifier.padding(end = 4.dp), style = ty.labelLarge.merge(Digits), color = if (ms < 0) cs.error else if (ms < 300) x.good else x.warn)
}
