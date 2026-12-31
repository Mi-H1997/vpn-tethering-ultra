package io.github.jagkubarev.vpntether

import android.graphics.Bitmap
import android.graphics.Canvas
import android.util.LruCache
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowBack
import androidx.compose.material.icons.automirrored.rounded.KeyboardArrowRight
import androidx.compose.material.icons.rounded.Search
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

val cs @Composable get() = MaterialTheme.colorScheme
val ty @Composable get() = MaterialTheme.typography

/** Страница: заголовок, при back — стрелка назад; содержимое прокручивается. */
@Composable
fun PageScaffold(title: String, back: (() -> Unit)? = null, actions: @Composable RowScope.() -> Unit = {}, content: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxSize()) {
        PageHeader(title, back, actions)
        Column(
            Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp).padding(bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp), content = content,
        )
    }
}

@Composable
fun PageHeader(title: String, back: (() -> Unit)? = null, actions: @Composable RowScope.() -> Unit = {}) {
    Row(Modifier.fillMaxWidth().heightIn(min = 60.dp).padding(start = if (back == null) 20.dp else 4.dp, end = 8.dp), verticalAlignment = Alignment.CenterVertically) {
        if (back != null) IconButton(back) { Icon(Icons.AutoMirrored.Rounded.ArrowBack, "Назад") }
        Text(title, Modifier.weight(1f).semantics { heading() }, style = ty.headlineSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
        actions()
    }
}

/** Группа строк на одной карточке, с подписью сверху. */
@Composable
fun Group(title: String? = null, note: String? = null, content: @Composable ColumnScope.() -> Unit) {
    Column {
        if (title != null) Text(title, Modifier.padding(start = 6.dp, top = 6.dp, bottom = 8.dp).semantics { heading() }, style = ty.titleSmall, color = cs.onSurfaceVariant)
        Surface(Modifier.fillMaxWidth(), shape = MaterialTheme.shapes.large, color = cs.surfaceContainerLow) { Column(Modifier.padding(vertical = 4.dp), content = content) }
        if (note != null) Text(note, Modifier.padding(start = 6.dp, end = 6.dp, top = 8.dp), style = ty.bodySmall, color = cs.onSurfaceVariant)
    }
}

@Composable
fun Line() = HorizontalDivider(Modifier.padding(horizontal = 16.dp), color = cs.outlineVariant.copy(alpha = 0.6f))

@Composable
private fun RowTexts(title: String, desc: String?, modifier: Modifier) {
    Column(modifier) {
        Text(title, style = ty.bodyLarge)
        if (!desc.isNullOrEmpty()) Text(desc, Modifier.padding(top = 2.dp), style = ty.bodySmall, color = cs.onSurfaceVariant)
    }
}

private fun Modifier.row() = fillMaxWidth().heightIn(min = 56.dp).padding(horizontal = 16.dp, vertical = 10.dp)

/** Переключатель настройки модуля (0/1). */
@Composable
fun SwitchRow(key: String, title: String, desc: String? = null, enabled: Boolean = true, invert: Boolean = false, on: String = "1", off: String = "0") {
    val conf by Mod.conf.collectAsState()
    val checked = (conf[key] == on) != invert
    SwitchLine(title, desc, checked, enabled && conf.isNotEmpty()) { Mod.set(key to if (it != invert) on else off) }
}

@Composable
fun SwitchLine(title: String, desc: String?, checked: Boolean, enabled: Boolean = true, onChange: (Boolean) -> Unit) {
    Row(
        Modifier.toggleable(checked, enabled = enabled, role = Role.Switch, onValueChange = onChange).alpha(if (enabled) 1f else 0.45f).row(),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        RowTexts(title, desc, Modifier.weight(1f).padding(end = 14.dp))
        Switch(checked, null, enabled = enabled)
    }
}

@Composable
fun NavRow(title: String, desc: String? = null, icon: ImageVector? = null, value: String? = null, enabled: Boolean = true, onClick: () -> Unit) {
    Row(Modifier.clickable(enabled = enabled, onClick = onClick).alpha(if (enabled) 1f else 0.45f).row(), verticalAlignment = Alignment.CenterVertically) {
        if (icon != null) {
            Box(Modifier.size(38.dp).clip(MaterialTheme.shapes.small).background(cs.secondaryContainer), Alignment.Center) { Icon(icon, null, Modifier.size(21.dp), tint = cs.onSecondaryContainer) }
            Spacer(Modifier.width(14.dp))
        }
        RowTexts(title, desc, Modifier.weight(1f).padding(end = 8.dp))
        if (value != null) Text(value, Modifier.padding(end = 4.dp), style = ty.bodyMedium, color = cs.onSurfaceVariant, maxLines = 1)
        Icon(Icons.AutoMirrored.Rounded.KeyboardArrowRight, null, tint = cs.outline)
    }
}

/** Действие с кнопкой: пока идёт — кружок, ответ — под текстом. */
@Composable
fun ActionRow(title: String, desc: String? = null, button: String, confirm: String? = null, enabled: Boolean = true, action: suspend () -> String?) {
    var running by remember { mutableStateOf(false) }
    var result by rememberSaveable { mutableStateOf<String?>(null) }
    var ask by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val go = { running = true; result = null; scope.launch { try { result = action() } finally { running = false } }; Unit }
    Column(Modifier.row()) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            RowTexts(title, desc, Modifier.weight(1f).padding(end = 12.dp))
            FilledTonalButton({ if (confirm != null) ask = true else go() }, enabled = enabled && !running, contentPadding = PaddingValues(horizontal = 16.dp)) {
                if (running) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp) else Text(button)
            }
        }
        result?.takeIf { it.isNotBlank() }?.let { Text(it, Modifier.padding(top = 8.dp), style = ty.bodySmall, color = if (it.startsWith("Ошибка")) cs.error else cs.onSurface) }
    }
    if (ask) Confirm(title, confirm!!, button, { ask = false }) { ask = false; go() }
}

@Composable
fun Confirm(title: String, text: String, ok: String, dismiss: () -> Unit, danger: Boolean = false, onOk: () -> Unit) {
    AlertDialog(
        dismiss, { TextButton(onOk) { Text(ok, color = if (danger) cs.error else cs.primary) } }, dismissButton = { TextButton(dismiss) { Text("Отмена") } },
        title = { Text(title) }, text = { Text(text) },
    )
}

/** Выбор одного значения из списка: открывает лист с вариантами. */
@Composable
fun PickRow(title: String, desc: String? = null, value: String, options: List<Pair<String, String>>, enabled: Boolean = true, search: Boolean = false, onPick: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Row(Modifier.clickable(enabled = enabled) { open = true }.alpha(if (enabled) 1f else 0.45f).row(), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f).padding(end = 8.dp)) {
            Text(title, style = ty.bodyLarge)
            Text(options.firstOrNull { it.first == value }?.second ?: value.ifEmpty { "не выбрано" }, Modifier.padding(top = 2.dp), style = ty.bodyMedium, color = cs.primary)
            if (!desc.isNullOrEmpty()) Text(desc, Modifier.padding(top = 2.dp), style = ty.bodySmall, color = cs.onSurfaceVariant)
        }
        Icon(Icons.AutoMirrored.Rounded.KeyboardArrowRight, null, tint = cs.outline)
    }
    if (open) PickSheet(title, value, options, search, { open = false }) { open = false; if (it != value) onPick(it) }
}

@Composable
fun PickKey(key: String, title: String, options: List<Pair<String, String>>, desc: String? = null, enabled: Boolean = true, search: Boolean = false) {
    val conf by Mod.conf.collectAsState()
    PickRow(title, desc, conf[key] ?: "", options, enabled && conf.isNotEmpty(), search) { Mod.set(key to it) }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PickSheet(title: String, value: String, options: List<Pair<String, String>>, search: Boolean, dismiss: () -> Unit, onPick: (String) -> Unit) {
    var q by remember { mutableStateOf("") }
    ModalBottomSheet(dismiss, sheetState = rememberModalBottomSheetState(options.size > 6), containerColor = cs.surfaceContainerHigh) {
        Text(title, Modifier.padding(horizontal = 24.dp).padding(bottom = 8.dp), style = ty.titleLarge)
        if (search) SearchField(q) { q = it }
        LazyColumn(Modifier.fillMaxWidth().navigationBarsPadding()) {
            items(options.filter { it.second.contains(q, true) || it.first.contains(q, true) }, { it.first }) { (v, t) ->
                Row(Modifier.fillMaxWidth().selectable(v == value, role = Role.RadioButton) { onPick(v) }.heightIn(min = 52.dp).padding(horizontal = 20.dp), verticalAlignment = Alignment.CenterVertically) {
                    RadioButton(v == value, null)
                    Text(t, Modifier.padding(start = 14.dp, top = 8.dp, bottom = 8.dp), style = ty.bodyLarge)
                }
            }
            item { Spacer(Modifier.height(12.dp)) }
        }
    }
}

@Composable
fun SearchField(value: String, onChange: (String) -> Unit) {
    OutlinedTextField(
        value, onChange, Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 6.dp), placeholder = { Text("Поиск") },
        leadingIcon = { Icon(Icons.Rounded.Search, null) }, singleLine = true, shape = MaterialTheme.shapes.medium,
    )
}

/** Текстовая настройка: показывает значение, правится в окне. */
@Composable
fun TextRow(
    key: String, title: String, desc: String? = null, hint: String = "", enabled: Boolean = true, lines: Int = 1, number: Boolean = false,
    clean: (String) -> String = { it.trim().replace(Regex("\\s+"), " ") },
) {
    val conf by Mod.conf.collectAsState()
    val v = conf[key] ?: ""
    EditRow(title, desc, v, hint, enabled && conf.isNotEmpty(), lines, number) { Mod.set(key to clean(it)) }
}

@Composable
fun EditRow(title: String, desc: String?, value: String, hint: String, enabled: Boolean = true, lines: Int = 1, number: Boolean = false, onSave: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Row(Modifier.clickable(enabled = enabled) { open = true }.alpha(if (enabled) 1f else 0.45f).row(), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f).padding(end = 8.dp)) {
            Text(title, style = ty.bodyLarge)
            Text(value.ifEmpty { "не задано" }, Modifier.padding(top = 2.dp), style = ty.bodyMedium, color = if (value.isEmpty()) cs.outline else cs.primary, maxLines = 3, overflow = TextOverflow.Ellipsis)
            if (!desc.isNullOrEmpty()) Text(desc, Modifier.padding(top = 2.dp), style = ty.bodySmall, color = cs.onSurfaceVariant)
        }
        Icon(Icons.AutoMirrored.Rounded.KeyboardArrowRight, null, tint = cs.outline)
    }
    if (open) TextDialog(title, value, hint, lines, number, { open = false }) { open = false; onSave(it) }
}

@Composable
fun TextDialog(title: String, value: String, hint: String, lines: Int, number: Boolean = false, dismiss: () -> Unit, onSave: (String) -> Unit) {
    var t by rememberSaveable { mutableStateOf(value) }
    AlertDialog(
        dismiss, { TextButton({ onSave(t) }) { Text("Сохранить") } }, dismissButton = { TextButton(dismiss) { Text("Отмена") } }, title = { Text(title) },
        text = {
            OutlinedTextField(
                t, { t = it }, Modifier.fillMaxWidth(), placeholder = { Text(hint) }, singleLine = lines == 1, minLines = lines, maxLines = 10,
                keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.None, autoCorrectEnabled = false, keyboardType = if (number) KeyboardType.Number else KeyboardType.Text),
            )
        },
    )
}

@Composable
fun Segments(options: List<Pair<String, String>>, value: String, modifier: Modifier = Modifier, enabled: Boolean = true, onPick: (String) -> Unit) {
    SingleChoiceSegmentedButtonRow(modifier.fillMaxWidth()) {
        options.forEachIndexed { i, (v, t) ->
            SegmentedButton(v == value, { if (v != value) onPick(v) }, SegmentedButtonDefaults.itemShape(i, options.size), enabled = enabled, icon = {}) { Text(t, maxLines = 1, overflow = TextOverflow.Ellipsis) }
        }
    }
}

@Composable
fun SegmentsRow(title: String, desc: String?, options: List<Pair<String, String>>, value: String, enabled: Boolean = true, onPick: (String) -> Unit) {
    Column(Modifier.alpha(if (enabled) 1f else 0.45f).row()) {
        RowTexts(title, desc, Modifier)
        Segments(options, value, Modifier.padding(top = 10.dp), enabled, onPick)
    }
}

/** Сообщение-плашка: что случилось и что с этим сделать. */
@Composable
fun Banner(text: String, button: String? = null, warn: Boolean = true, onClick: () -> Unit = {}) {
    val x = LocalExtra.current
    Surface(Modifier.fillMaxWidth(), shape = MaterialTheme.shapes.medium, color = if (warn) x.warnSoft else cs.primaryContainer) {
        Row(Modifier.padding(start = 16.dp, end = 8.dp, top = 8.dp, bottom = 8.dp).heightIn(min = 36.dp), verticalAlignment = Alignment.CenterVertically) {
            Text(text, Modifier.weight(1f), style = ty.bodyMedium, color = if (warn) x.warn else cs.onPrimaryContainer)
            if (button != null) TextButton(onClick) { Text(button, color = if (warn) x.warn else cs.primary) }
        }
    }
}

@Composable
fun Dot(color: Color, size: Int = 10) = Box(Modifier.size(size.dp).clip(CircleShape).background(color))

/** Состояние строкой: точка, заголовок, пояснение. */
@Composable
fun StateLine(color: Color, title: String, desc: String? = null, trailing: @Composable () -> Unit = {}) {
    Row(Modifier.row(), verticalAlignment = Alignment.CenterVertically) {
        Dot(color)
        RowTexts(title, desc, Modifier.weight(1f).padding(start = 14.dp, end = 8.dp))
        trailing()
    }
}

@Composable
fun LogBox(text: String, modifier: Modifier = Modifier) {
    Surface(modifier.fillMaxWidth(), shape = MaterialTheme.shapes.medium, color = cs.surfaceContainerLow) {
        SelectionContainer { Text(text, Modifier.verticalScroll(rememberScrollState()).padding(14.dp), style = ty.bodySmall.copy(fontFamily = FontFamily.Monospace)) }
    }
}

// ---- приложения телефона

data class AppInfo(val pkg: String, val label: String, val system: Boolean)

object Apps {
    private var cache: List<AppInfo>? = null
    private val icons = LruCache<String, ImageBitmap>(200)

    suspend fun list(c: android.content.Context): List<AppInfo> = cache ?: withContext(Dispatchers.IO) {
        val pm = c.packageManager
        pm.getInstalledApplications(0).map {
            AppInfo(it.packageName, it.loadLabel(pm).toString(), it.flags and android.content.pm.ApplicationInfo.FLAG_SYSTEM != 0 && pm.getLaunchIntentForPackage(it.packageName) == null)
        }.filter { it.pkg != c.packageName }.sortedWith(compareBy({ it.system }, { it.label.lowercase() })).also { cache = it }
    }

    suspend fun icon(c: android.content.Context, pkg: String): ImageBitmap? = icons.get(pkg) ?: withContext(Dispatchers.IO) {
        runCatching {
            val d = c.packageManager.getApplicationIcon(pkg.substringBefore('@'))
            val n = (40 * c.resources.displayMetrics.density).toInt()
            val b = Bitmap.createBitmap(n, n, Bitmap.Config.ARGB_8888)
            d.setBounds(0, 0, n, n)
            d.draw(Canvas(b))
            b.asImageBitmap().also { icons.put(pkg, it) }
        }.getOrNull()
    }
}

@Composable
fun AppIcon(pkg: String, size: Int = 40) {
    val c = LocalContext.current
    val b by produceState<ImageBitmap?>(null, pkg) { value = Apps.icon(c, pkg) }
    Box(Modifier.size(size.dp)) { b?.let { androidx.compose.foundation.Image(it, null, Modifier.fillMaxSize()) } }
}

/** Список приложений в настройке: пакеты через пробел. */
@Composable
fun AppsRow(key: String, title: String, desc: String? = null, enabled: Boolean = true) {
    val conf by Mod.conf.collectAsState()
    val ctx = LocalContext.current
    val picked = (conf[key] ?: "").split(' ').filter { it.isNotEmpty() }
    var open by remember { mutableStateOf(false) }
    val names by produceState("", picked) {
        val all = Apps.list(ctx).associateBy { it.pkg }
        value = picked.joinToString(", ") { all[it.substringBefore('@')]?.label ?: it }
    }
    Row(Modifier.clickable(enabled = enabled && conf.isNotEmpty()) { open = true }.alpha(if (enabled) 1f else 0.45f).row(), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f).padding(end = 8.dp)) {
            Text(title, style = ty.bodyLarge)
            Text(if (picked.isEmpty()) "никто" else names, Modifier.padding(top = 2.dp), style = ty.bodyMedium, color = if (picked.isEmpty()) cs.outline else cs.primary, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (desc != null) Text(desc, Modifier.padding(top = 2.dp), style = ty.bodySmall, color = cs.onSurfaceVariant)
        }
        Icon(Icons.AutoMirrored.Rounded.KeyboardArrowRight, null, tint = cs.outline)
    }
    if (open) AppsSheet(title, picked.toSet(), { open = false }) { open = false; if (it != picked.toSet()) Mod.set(key to it.joinToString(" ")) }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun AppsSheet(title: String, picked: Set<String>, dismiss: () -> Unit, onDone: (Set<String>) -> Unit) {
    val ctx = LocalContext.current
    val all by produceState<List<AppInfo>?>(null) { value = Apps.list(ctx) }
    var sel by remember { mutableStateOf(picked) }
    var q by remember { mutableStateOf("") }
    var system by remember { mutableStateOf(false) }
    ModalBottomSheet(dismiss, sheetState = rememberModalBottomSheetState(true), containerColor = cs.surfaceContainerHigh) {
        Row(Modifier.padding(start = 24.dp, end = 16.dp), verticalAlignment = Alignment.CenterVertically) {
            Text(title, Modifier.weight(1f), style = ty.titleLarge)
            Button({ onDone(sel) }) { Text("Готово") }
        }
        SearchField(q) { q = it }
        Row(Modifier.toggleable(system, role = Role.Checkbox) { system = it }.padding(horizontal = 20.dp, vertical = 6.dp).fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Checkbox(system, null)
            Text("Показывать системные", Modifier.padding(start = 10.dp), style = ty.bodyMedium)
        }
        val list = all
        if (list == null) Box(Modifier.fillMaxWidth().height(200.dp), Alignment.Center) { CircularProgressIndicator() }
        else {
            // клоны и удалённые приложения из настройки не пропадают молча
            val known = remember(list) { list.map { it.pkg }.toSet() }
            val extra = picked.filter { it !in known }.map { AppInfo(it, it, false) }
            val shown = remember(list, q, system) {
                (extra + list).filter { (system || !it.system || it.pkg in picked) && (it.label.contains(q, true) || it.pkg.contains(q, true)) }.sortedBy { it.pkg !in picked }
            }
            LazyColumn(Modifier.fillMaxWidth().fillMaxHeight().windowInsetsPadding(WindowInsets.navigationBars)) {
                items(shown, { it.pkg }) { a ->
                    val on = a.pkg in sel
                    Row(Modifier.fillMaxWidth().toggleable(on, role = Role.Checkbox) { sel = if (it) sel + a.pkg else sel - a.pkg }.padding(horizontal = 20.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                        AppIcon(a.pkg)
                        Column(Modifier.weight(1f).padding(horizontal = 14.dp)) {
                            Text(a.label, style = ty.bodyLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            Text(a.pkg, style = ty.bodySmall, color = cs.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                        Checkbox(on, null)
                    }
                }
            }
        }
    }
}

/** Опрос, пока экран виден. */
@Composable
fun Every(ms: Long, vararg keys: Any?, block: suspend () -> Unit) {
    val owner = LocalLifecycleOwner.current
    LaunchedEffect(owner, *keys) { owner.lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) { while (true) { block(); delay(ms) } } }
}
