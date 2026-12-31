package io.github.jagkubarev.vpntether

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.PersistableBundle
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.core.Animatable
import androidx.compose.foundation.Image
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.draggable
import androidx.compose.foundation.gestures.rememberDraggableState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.ContentPaste
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.ExpandLess
import androidx.compose.material.icons.rounded.ExpandMore
import androidx.compose.material.icons.rounded.FileOpen
import androidx.compose.material.icons.rounded.Image
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.Speed
import androidx.compose.material.icons.rounded.QrCodeScanner
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Share
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import kotlin.math.roundToInt

/** Действие: в свайпе — кнопкой, в меню — строкой. */
class Act(val title: String, val icon: ImageVector, val danger: Boolean = false, val run: () -> Unit)

private sealed interface Ask {
    class Rename(val id: String, val name: String) : Ask
    class Delete(val id: String, val name: String, val sub: Boolean, val count: Int) : Ask
    class ShareIt(val id: String) : Ask
}

@Composable
fun ServersPage(add: () -> Unit, scan: () -> Unit) {
    val data by Mod.servers.collectAsState()
    val vpn by Mod.vpn.collectAsState()
    val busy by Mod.busy.collectAsState()
    var ask by remember { mutableStateOf<Ask?>(null) }
    var opened by remember { mutableStateOf("") }        // открытый свайп — один на список
    val folded = remember { mutableStateMapOf<String, Boolean>() }
    Every(4000) { Mod.refreshVpn(); if (!Mod.servers.value.loaded) Mod.loadServers() }

    Column(Modifier.fillMaxSize()) {
        PageHeader("Серверы") {
            if (data.list.isNotEmpty()) IconButton({ Mod.ping() }, enabled = busy == 0) { Icon(Icons.Rounded.Speed, "Проверить задержку всех") }
            if (data.subs.isNotEmpty()) IconButton({ Mod.updateSubs() }, enabled = busy == 0) { Icon(Icons.Rounded.Refresh, "Обновить подписки") }
            IconButton(scan) { Icon(Icons.Rounded.QrCodeScanner, "Добавить по QR-коду") }
            IconButton(add) { Icon(Icons.Rounded.Add, "Добавить сервер или подписку") }
        }
        Box(Modifier.height(3.dp)) { if (busy > 0) LinearProgressIndicator(Modifier.fillMaxWidth()) }
        if (data.loaded && data.list.isEmpty() && data.subs.isEmpty()) {
            Column(Modifier.fillMaxSize().padding(32.dp), Arrangement.Center, Alignment.CenterHorizontally) {
                Text("Пока пусто", style = ty.titleLarge)
                Text("Добавьте ссылку сервера или подписки — вставкой, QR-кодом или файлом.", Modifier.padding(top = 8.dp, bottom = 20.dp), style = ty.bodyMedium, color = cs.onSurfaceVariant, textAlign = TextAlign.Center)
                Button(add) { Text("Добавить") }
            }
            return@Column
        }
        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(start = 16.dp, end = 16.dp, bottom = 24.dp)) {
            val groups = buildList {
                val own = data.list.filter { it.sub.isEmpty() }
                if (own.isNotEmpty()) add(null to own)
                data.subs.forEach { s -> add(s to data.list.filter { it.sub == s.id }) }
            }
            groups.forEach { (sub, list) ->
                val key = sub?.id ?: "own"
                val fold = folded[key] == true
                item("h$key") {
                    val left = if (sub == null) emptyList() else listOf(
                        Act("Имя", Icons.Rounded.Edit) { ask = Ask.Rename(sub.id, sub.name) },
                        Act("Удалить", Icons.Rounded.DeleteOutline, true) { ask = Ask.Delete(sub.id, sub.name, true, list.size) },
                    )
                    val right = listOfNotNull(
                        Act("Задержка", Icons.Rounded.Speed) { Mod.ping("sub:" + (sub?.id ?: "")) },
                        if (sub == null) null else Act("Обновить", Icons.Rounded.Refresh) { Mod.updateSubs(sub.id) },
                    )
                    val menu = right + listOfNotNull(if (sub == null) null else Act("Поделиться", Icons.Rounded.Share) { ask = Ask.ShareIt(sub.id) }) + left
                    Spacer(Modifier.height(10.dp))
                    SwipeRow("h$key", opened, { opened = it }, right, left) { GroupHead(sub, list.size, fold, menu) { folded[key] = !fold } }
                }
                if (!fold) items(list, { it.id }) { s ->
                    val right = listOfNotNull(
                        if (s.err.isEmpty()) Act("Задержка", Icons.Rounded.Speed) { Mod.ping(s.id) } else null,
                        Act("Поделиться", Icons.Rounded.Share) { ask = Ask.ShareIt(s.id) },
                    )
                    // имя и состав серверов подписки решает она: правка пропала бы при первом обновлении
                    val left = if (s.sub.isNotEmpty()) emptyList() else listOf(
                        Act("Имя", Icons.Rounded.Edit) { ask = Ask.Rename(s.id, s.name) },
                        Act("Удалить", Icons.Rounded.DeleteOutline, true) { ask = Ask.Delete(s.id, s.name, false, 0) },
                    )
                    Spacer(Modifier.height(6.dp))
                    SwipeRow(s.id, opened, { opened = it }, right, left) { ServerRow(s, s.id == data.selected, vpn.on && vpn.server == s.id, right + left) { opened = ""; Mod.choose(s) } }
                }
            }
            item("tip") {
                Text(
                    "Сдвиньте строку вправо — задержка и «Поделиться», влево — имя и удаление. То же — в меню ⋮. Серверы подписки меняет только она.",
                    Modifier.padding(horizontal = 6.dp, vertical = 16.dp), style = ty.bodySmall, color = cs.onSurfaceVariant,
                )
            }
        }
    }
    when (val a = ask) {
        is Ask.Rename -> TextDialog("Имя", a.name, "Имя", 1, dismiss = { ask = null }) { ask = null; if (it.isNotBlank()) Mod.edit("rename", a.id, Mod.b64(it.trim())) }
        is Ask.Delete -> Confirm(
            "Удалить «${plainName(a.name)}»?", if (a.sub) "Подписка и ${plural(a.count, "её сервер", "её сервера", "её серверов")} пропадут из списка." else "Ссылка сервера пропадёт из списка. Вернуть её можно, только добавив заново.",
            "Удалить", { ask = null }, true,
        ) { ask = null; Mod.edit(if (a.sub) "rm-sub" else "rm", a.id) }
        is Ask.ShareIt -> ShareSheet(a.id) { ask = null }
        null -> {}
    }
}

@Composable
private fun GroupHead(sub: Sub?, count: Int, fold: Boolean, menu: List<Act>, onClick: () -> Unit) {
    Row(Modifier.fillMaxWidth().background(cs.background).clickable(onClick = onClick).padding(start = 6.dp).heightIn(min = 52.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f).padding(vertical = 6.dp)) {
            Text(sub?.name?.ifEmpty { sub.host } ?: "Свои серверы", style = ty.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
            val info = if (sub == null) plural(count, "сервер", "сервера", "серверов") else listOfNotNull(
                plural(count, "сервер", "сервера", "серверов"),
                if (sub.total > 0) "${bytes(sub.used)} из ${bytes(sub.total)}" else if (sub.used > 0) "израсходовано ${bytes(sub.used)}" else null,
                if (sub.expire > 0) (if (sub.expire * 1000 < System.currentTimeMillis()) "истекла " else "до ") + SimpleDateFormat("d MMM yyyy", Locale("ru")).format(Date(sub.expire * 1000)) else null,
                if (sub.updated > 0) "обновлена " + ago(sub.updated) else null,
            ).joinToString(" · ")
            Text(info, style = ty.bodySmall, color = cs.onSurfaceVariant)
            if (sub != null && sub.err.isNotEmpty()) Text(sub.err, style = ty.bodySmall, color = cs.error)
        }
        Icon(if (fold) Icons.Rounded.ExpandMore else Icons.Rounded.ExpandLess, if (fold) "Развернуть" else "Свернуть", tint = cs.outline)
        Menu(menu)
    }
}

fun ago(ts: Long): String {
    val m = (System.currentTimeMillis() / 1000 - ts) / 60
    return when {
        m < 1 -> "только что"
        m < 60 -> "$m мин назад"
        m < 1440 -> "${m / 60} ч назад"
        else -> "${m / 1440} дн назад"
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun ServerRow(s: Server, selected: Boolean, active: Boolean, menu: List<Act>, onClick: () -> Unit) {
    var open by remember { mutableStateOf(false) }
    val bad = s.err.isNotEmpty()
    Surface(Modifier.fillMaxWidth(), color = if (selected) cs.primaryContainer else cs.surfaceContainerLow) {
        Row(
            Modifier.combinedClickable(onLongClick = { open = true }, onClick = onClick).semantics { this.selected = selected; customActions = menu.map { a -> CustomAccessibilityAction(a.title) { a.run(); true } } }
                .heightIn(min = 66.dp).padding(start = 12.dp, top = 8.dp, bottom = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Badge(s.name, selected)
            Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
                Text(plainName(s.name), style = ty.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis, color = if (bad) cs.outline else if (selected) cs.onPrimaryContainer else cs.onSurface)
                Text(
                    if (bad) s.err else s.label + (if (s.insecure) " · сертификат не проверяется" else "") + if (active) " · в работе" else "",
                    style = ty.bodySmall, color = if (bad) LocalExtra.current.warn else if (selected) cs.onPrimaryContainer.copy(alpha = 0.75f) else cs.onSurfaceVariant, maxLines = if (bad) 3 else 1, overflow = TextOverflow.Ellipsis,
                )
            }
            if (!bad) PingText(s.ping)
            Menu(menu, open) { open = it }
        }
    }
}

@Composable
private fun Menu(acts: List<Act>, force: Boolean = false, onOpen: (Boolean) -> Unit = {}) {
    var open by remember { mutableStateOf(false) }
    Box {
        IconButton({ open = true }) { Icon(Icons.Rounded.MoreVert, "Действия", tint = cs.onSurfaceVariant) }
        DropdownMenu(open || force, { open = false; onOpen(false) }, containerColor = cs.surfaceContainerHigh) {
            acts.forEach { a ->
                val c = if (a.danger) cs.error else cs.onSurface
                DropdownMenuItem({ Text(a.title, color = c) }, { open = false; onOpen(false); a.run() }, leadingIcon = { Icon(a.icon, null, tint = c) })
            }
        }
    }
}

/** Строка, из-под которой сдвигом выезжают кнопки: вправо — right, влево — left. */
@Composable
private fun SwipeRow(id: String, opened: String, onOpen: (String) -> Unit, right: List<Act>, left: List<Act>, content: @Composable () -> Unit) {
    val scope = rememberCoroutineScope()
    val unit = with(LocalDensity.current) { 84.dp.toPx() }
    val x = remember { Animatable(0f) }
    val max = right.size * unit
    val min = -left.size * unit
    LaunchedEffect(opened) { if (opened != id && x.value != 0f) x.animateTo(0f) }
    Box(Modifier.fillMaxWidth().clip(MaterialTheme.shapes.medium)) {
        if (x.value != 0f) Row(Modifier.matchParentSize()) {
            val acts = if (x.value > 0) right else left
            if (x.value < 0) Spacer(Modifier.weight(1f))
            acts.forEachIndexed { i, a ->
                val bg = if (a.danger) cs.errorContainer else if (i % 2 == 0) cs.secondaryContainer else cs.surfaceContainerHighest
                val fg = if (a.danger) cs.onErrorContainer else cs.onSecondaryContainer
                Column(Modifier.width(84.dp).fillMaxHeight().background(bg).clickable { onOpen(""); a.run() }, Arrangement.Center, Alignment.CenterHorizontally) {
                    Icon(a.icon, null, Modifier.size(22.dp), tint = fg)
                    Text(a.title, Modifier.padding(top = 2.dp), style = ty.labelSmall, color = fg, maxLines = 1)
                }
            }
            if (x.value > 0) Spacer(Modifier.weight(1f))
        }
        Box(
            Modifier.offset { IntOffset(x.value.roundToInt(), 0) }.draggable(
                rememberDraggableState { d -> scope.launch { x.snapTo((x.value + d).coerceIn(min, max)) } }, Orientation.Horizontal,
                onDragStarted = { onOpen(id) },
                onDragStopped = { v ->
                    // бросок в сторону или больше половины пути — открыть, иначе вернуть на место
                    val to = when {
                        x.value > 0 && (v > 600 || (x.value > max / 2 && v > -600)) -> max
                        x.value < 0 && (v < -600 || (x.value < min / 2 && v < 600)) -> min
                        else -> 0f
                    }
                    x.animateTo(to, initialVelocity = v)
                    if (to == 0f) onOpen("")
                },
            ).clip(RoundedCornerShape(16.dp)),
        ) { content() }
    }
}

// ---- добавить

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AddSheet(initial: String, dismiss: () -> Unit, scan: () -> Unit) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var text by rememberSaveable { mutableStateOf(initial) }
    var err by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    val image = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { u ->
        if (u != null) scope.launch { val r = withContext(Dispatchers.IO) { Qr.fromImage(ctx, u) }; if (r != null) { text = r; err = "" } else err = "На картинке не нашёлся QR-код" }
    }
    val file = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { u ->
        if (u != null) scope.launch { val r = withContext(Dispatchers.IO) { readText(ctx, u) }; if (r != null) { text = r; err = "" } else err = "Файл не прочитался или он больше 4 МБ" }
    }
    ModalBottomSheet(dismiss, sheetState = rememberModalBottomSheetState(true), containerColor = cs.surfaceContainerHigh) {
        Column(Modifier.padding(horizontal = 24.dp).navigationBarsPadding().imePadding().padding(bottom = 16.dp)) {
            Text("Добавить сервер или подписку", style = ty.titleLarge)
            OutlinedTextField(
                text, { text = it; err = "" }, Modifier.fillMaxWidth().padding(top = 14.dp), minLines = 3, maxLines = 8, shape = MaterialTheme.shapes.medium, isError = err.isNotEmpty(),
                placeholder = { Text("vless://…, hysteria2://…, https://адрес-подписки или JSON sing-box. Можно несколько строк.") },
                supportingText = if (err.isEmpty()) null else ({ Text(err) }),
                keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.None, autoCorrectEnabled = false),
            )
            Row(Modifier.padding(top = 10.dp), Arrangement.spacedBy(8.dp)) {
                Source("Вставить", Icons.Rounded.ContentPaste, Modifier.weight(1f)) { clip(ctx)?.let { text = it; err = "" } ?: run { err = "Буфер обмена пуст" } }
                Source("Камера", Icons.Rounded.QrCodeScanner, Modifier.weight(1f), scan)
                Source("Картинка", Icons.Rounded.Image, Modifier.weight(1f)) { image.launch(androidx.activity.result.PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) }
                Source("Файл", Icons.Rounded.FileOpen, Modifier.weight(1f)) { file.launch(arrayOf("*/*")) }
            }
            Button({ busy = true; scope.launch { val e = Mod.add(ctx, text.trim()); busy = false; if (e == null) dismiss() else err = e } }, Modifier.fillMaxWidth().padding(top = 16.dp).height(50.dp), enabled = text.isNotBlank() && !busy) {
                if (busy) CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp) else Text("Добавить")
            }
        }
    }
}

@Composable
private fun Source(title: String, icon: ImageVector, modifier: Modifier, onClick: () -> Unit) {
    Surface(onClick, modifier, shape = MaterialTheme.shapes.medium, color = cs.secondaryContainer, contentColor = cs.onSecondaryContainer) {
        Column(Modifier.padding(vertical = 10.dp), horizontalAlignment = Alignment.CenterHorizontally) { Icon(icon, null); Text(title, Modifier.padding(top = 4.dp), style = ty.labelMedium, maxLines = 1) }
    }
}

fun clip(c: Context): String? = c.getSystemService(ClipboardManager::class.java).primaryClip?.takeIf { it.itemCount > 0 }?.getItemAt(0)?.coerceToText(c)?.toString()?.takeIf { it.isNotBlank() }

private fun readText(c: Context, u: Uri): String? = runCatching {
    c.contentResolver.openInputStream(u)!!.use { s ->
        val b = s.readNBytesCompat(4 shl 20) ?: return null
        String(b)
    }
}.getOrNull()

private fun java.io.InputStream.readNBytesCompat(max: Int): ByteArray? {
    val o = java.io.ByteArrayOutputStream()
    val b = ByteArray(16384)
    while (true) {
        val n = read(b)
        if (n < 0) return o.toByteArray()
        o.write(b, 0, n)
        if (o.size() > max) return null
    }
}

// ---- поделиться

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ShareSheet(id: String, dismiss: () -> Unit) {
    val ctx = LocalContext.current
    val j by produceState<JSONObject?>(null) { value = Mod.vpnCmd("share", id) }
    ModalBottomSheet(dismiss, sheetState = rememberModalBottomSheetState(true), containerColor = cs.surfaceContainerHigh) {
        Column(Modifier.fillMaxWidth().padding(horizontal = 24.dp).navigationBarsPadding().padding(bottom = 16.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            val o = j
            if (o == null) { CircularProgressIndicator(Modifier.padding(40.dp)); return@Column }
            if (!o.optBoolean("ok")) { Text(o.optString("err"), Modifier.padding(24.dp)); return@Column }
            val link = o.optString("link")
            val json = o.optString("json")
            val text = link.ifEmpty { json }
            Text(plainName(o.optString("name")), style = ty.titleLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
            val qr = remember(text) { if (text.toByteArray().size <= 2300) Qr.make(text) else null }
            if (qr != null) Surface(Modifier.padding(top = 16.dp), shape = MaterialTheme.shapes.large, color = Color.White) { Image(qr.asImageBitmap(), "QR-код сервера", Modifier.padding(16.dp).size(248.dp), filterQuality = androidx.compose.ui.graphics.FilterQuality.None) }
            else Text("Для QR-кода конфиг слишком длинный — отправьте текстом.", Modifier.padding(top = 20.dp), color = cs.onSurfaceVariant)
            Text("Это ключ к серверу: показывайте только тем, кого готовы пустить.", Modifier.padding(vertical = 14.dp), style = ty.bodySmall, color = LocalExtra.current.warn, textAlign = TextAlign.Center)
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                FilledTonalButton({ copy(ctx, text) }, Modifier.weight(1f)) { Icon(Icons.Rounded.ContentCopy, null, Modifier.size(18.dp)); Text(if (link.isEmpty()) "JSON" else "Ссылка", Modifier.padding(start = 8.dp)) }
                Button({ ctx.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text), null)) }, Modifier.weight(1f)) { Icon(Icons.Rounded.Share, null, Modifier.size(18.dp)); Text("Отправить", Modifier.padding(start = 8.dp)) }
            }
            if (link.isNotEmpty() && json.isNotEmpty()) androidx.compose.material3.TextButton({ copy(ctx, json) }) { Text("Скопировать JSON sing-box") }
        }
    }
}

fun copy(c: Context, text: String) {
    val d = ClipData.newPlainText("VPN Tether", text)
    // ссылка — ключ: Android 13+ не показывает её в окошке буфера
    if (Build.VERSION.SDK_INT >= 33) d.description.extras = PersistableBundle().apply { putBoolean(android.content.ClipDescription.EXTRA_IS_SENSITIVE, true) }
    c.getSystemService(ClipboardManager::class.java).setPrimaryClip(d)
    if (Build.VERSION.SDK_INT < 33) Mod.say("Скопировано")
}
