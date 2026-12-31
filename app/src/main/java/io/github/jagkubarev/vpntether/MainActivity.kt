package io.github.jagkubarev.vpntether

import android.content.Intent
import android.net.Uri
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.AltRoute
import androidx.compose.material.icons.rounded.Dns
import androidx.compose.material.icons.rounded.Menu
import androidx.compose.material.icons.rounded.PowerSettingsNew
import androidx.compose.material.icons.rounded.WifiTethering
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp

enum class Tab(val title: String, val icon: ImageVector) {
    HOME("VPN", Icons.Rounded.PowerSettingsNew),
    SERVERS("Серверы", Icons.Rounded.Dns),
    TETHER("Раздача", Icons.Rounded.WifiTethering),
    BYPASS("Обход", Icons.Rounded.AltRoute),
    MORE("Ещё", Icons.Rounded.Menu),
}

enum class Page { STRATEGY, SITES, VIDEO, VPN, DNS, TELEGRAM, EXITS, SERVICE, LOGS, ABOUT }

class MainActivity : ComponentActivity() {
    // ссылка из другого приложения: vless://…, «Поделиться» текстом
    private var incoming by mutableStateOf<String?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        Look.load(this)
        if (savedInstanceState == null) take(intent)
        Mod.check()
        setContent {
            val dark = Look.dark()
            LaunchedEffect(dark) {
                val s = if (dark) SystemBarStyle.dark(0) else SystemBarStyle.light(0, 0)
                enableEdgeToEdge(s, s)
            }
            AppTheme { Root(incoming) { incoming = null } }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        take(intent)
    }

    override fun onResume() {
        super.onResume()
        // root могли выдать, пока приложение было свёрнуто
        if (Mod.access.value != Mod.Access.CHECK) Mod.check()
    }

    private fun take(i: Intent?) {
        val t = when (i?.action) {
            Intent.ACTION_VIEW -> i.data?.let { if (it.host == "import" || it.host == "install-config") it.getQueryParameter("url") ?: it.toString() else it.toString() }
            Intent.ACTION_SEND -> i.getStringExtra(Intent.EXTRA_TEXT)
            else -> null
        }
        if (!t.isNullOrBlank()) incoming = t
    }
}

@Composable
private fun Root(incoming: String?, taken: () -> Unit) {
    val access by Mod.access.collectAsState()
    val applying by Mod.applying.collectAsState()
    val snack = remember { SnackbarHostState() }
    var tab by rememberSaveable { mutableStateOf(Tab.HOME) }
    var pages by rememberSaveable { mutableStateOf(listOf<Page>()) }
    var adding by rememberSaveable { mutableStateOf<String?>(null) }
    var scanning by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(Unit) { Mod.messages.collect { snack.currentSnackbarData?.dismiss(); if (it.isNotBlank()) snack.showSnackbar(it) } }
    LaunchedEffect(incoming, access) { if (incoming != null && access == Mod.Access.OK) { adding = incoming; taken() } }

    if (access != Mod.Access.OK) { Gate(access); return }
    BackHandler(pages.isNotEmpty() || tab != Tab.HOME) { if (pages.isNotEmpty()) pages = pages.dropLast(1) else tab = Tab.HOME }
    val back = { pages = pages.dropLast(1) }
    val open = { p: Page -> pages = pages + p }
    val holder = rememberSaveableStateHolder()

    Scaffold(
        containerColor = cs.background,
        snackbarHost = { SnackbarHost(snack) },
        bottomBar = {
            Column {
                // настройка записана, модуль её принимает — видно, что она ещё не действует
                Box(Modifier.fillMaxWidth().height(2.dp)) { if (applying) LinearProgressIndicator(Modifier.fillMaxSize()) }
                NavigationBar(containerColor = cs.surfaceContainer) {
                    Tab.entries.forEach { t -> NavigationBarItem(tab == t, { tab = t; pages = emptyList() }, { Icon(t.icon, null) }, label = { Text(t.title, maxLines = 1) }) }
                }
            }
        },
    ) { pad ->
        AnimatedContent(
            pages.lastOrNull() to tab, Modifier.padding(pad).fillMaxSize(),
            transitionSpec = {
                if (initialState.second != targetState.second || initialState.first == targetState.first) fadeIn() togetherWith fadeOut()
                else { val d = if (targetState.first != null) 1 else -1; (slideInHorizontally { d * it / 8 } + fadeIn()) togetherWith (slideOutHorizontally { -d * it / 8 } + fadeOut()) }
            },
            label = "page",
        ) { (page, t) ->
            Box(Modifier.fillMaxSize(), Alignment.TopCenter) {
                Box(Modifier.widthIn(max = 640.dp)) {
                    holder.SaveableStateProvider("$page/$t") {
                        val add = { adding = "" }
                        val scan = { scanning = true }
                        when (page) {
                            null -> when (t) {
                                Tab.HOME -> HomePage({ tab = it }, add, scan)
                                Tab.SERVERS -> ServersPage(add, scan)
                                Tab.TETHER -> TetherPage()
                                Tab.BYPASS -> BypassPage(open)
                                Tab.MORE -> MorePage(open)
                            }
                            Page.STRATEGY -> StrategyPage(back)
                            Page.SITES -> SitesPage(back)
                            Page.VIDEO -> VideoPage(back)
                            Page.VPN -> VpnSettingsPage(back)
                            Page.DNS -> DnsPage(back)
                            Page.TELEGRAM -> TelegramPage(back)
                            Page.EXITS -> ExitsPage(back)
                            Page.SERVICE -> ServicePage(back, open)
                            Page.LOGS -> LogsPage(back)
                            Page.ABOUT -> AboutPage(back)
                        }
                    }
                }
            }
        }
    }
    adding?.let { a -> androidx.compose.runtime.key(a) { AddSheet(a, { adding = null }) { adding = null; scanning = true } } }
    if (scanning) ScanScreen({ scanning = false }) { scanning = false; adding = it }
}

/** Вход: нет root, нет модуля, модуль старый. */
@Composable
private fun Gate(a: Mod.Access) {
    val ctx = LocalContext.current
    Surface(Modifier.fillMaxSize(), color = cs.background) {
        Column(Modifier.fillMaxSize().padding(32.dp), Arrangement.Center, Alignment.CenterHorizontally) {
            if (a == Mod.Access.CHECK) {
                CircularProgressIndicator()
                Text("Связываюсь с модулем…", Modifier.padding(top = 18.dp), style = ty.bodyLarge, color = cs.onSurfaceVariant)
                return@Column
            }
            val (t, d) = when (a) {
                Mod.Access.NO_ROOT -> "Нужен доступ root" to "KernelSU и APatch: включите VPN Tether в списке «Суперпользователь» менеджера — сами они не спрашивают.\n\nMagisk: нажмите «Разрешить» в окне запроса."
                Mod.Access.NO_MODULE -> "Модуль не установлен" to "Приложение управляет модулем VPN Tethering Ultra. Установите его в менеджере root и перезагрузите телефон."
                else -> "Модуль старее приложения" to "Обновите модуль до 3.31.0-fork4 или новее и перезагрузите телефон: в нём появился свой VPN."
            }
            Text(t, style = ty.headlineSmall, textAlign = TextAlign.Center)
            Text(d, Modifier.padding(top = 12.dp, bottom = 24.dp), style = ty.bodyLarge, color = cs.onSurfaceVariant, textAlign = TextAlign.Center)
            Button({ Mod.check(true) }) { Text("Проверить снова") }
            if (a == Mod.Access.OLD) TextButton({ ctx.startActivity(Intent(ctx, WebUiActivity::class.java)) }) { Text("Открыть страницу модуля") }
            if (a == Mod.Access.NO_MODULE) TextButton({ runCatching { ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse("https://github.com/Mi-H1997/vpn-tethering-ultra/releases"))) } }) { Text("Скачать модуль") }
        }
    }
}
