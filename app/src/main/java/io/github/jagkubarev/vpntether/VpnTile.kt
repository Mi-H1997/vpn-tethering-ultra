package io.github.jagkubarev.vpntether

import android.app.PendingIntent
import android.content.Intent
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** Плитка быстрых настроек: VPN вкл/выкл, под названием — сервер или что с ним. */
class VpnTile : TileService() {
    private var job: Job? = null

    override fun onStartListening() {
        draw(Mod.vpn.value)
        job?.cancel()
        job = Mod.scope.launch { while (true) { Mod.refreshVpn(); draw(Mod.vpn.value); delay(2000) } }
    }

    override fun onStopListening() { job?.cancel() }

    override fun onClick() {
        Mod.scope.launch {
            Mod.refreshVpn()
            if (Mod.vpn.value.on) {
                Mod.disconnect().join()
            } else {
                if (!Mod.servers.value.loaded) Mod.loadServers()
                if (Mod.servers.value.list.isEmpty()) { openApp(); return@launch }
                Mod.connect().join()
            }
            draw(Mod.vpn.value)
        }
    }

    private fun draw(v: Vpn) {
        val t = qsTile ?: return
        t.state = if (v.on) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        if (Build.VERSION.SDK_INT >= 29) t.subtitle = when (v.state) {
            "up" -> plainName(v.name)
            "connecting" -> "Подключаюсь…"
            "noreply" -> "Сервер молчит"
            "nonet" -> "Нет интернета"
            "error" -> "Ошибка"
            else -> "Выключен"
        }
        t.updateTile()
    }

    @Suppress("DEPRECATION")
    @android.annotation.SuppressLint("StartActivityAndCollapseDeprecated")
    private fun openApp() {
        val i = Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        if (Build.VERSION.SDK_INT >= 34) startActivityAndCollapse(PendingIntent.getActivity(this, 0, i, PendingIntent.FLAG_IMMUTABLE)) else startActivityAndCollapse(i)
    }
}
