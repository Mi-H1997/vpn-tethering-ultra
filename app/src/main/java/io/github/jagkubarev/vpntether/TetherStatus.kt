package io.github.jagkubarev.vpntether

data class TetherStatus(val title: String, val detail: String, val warn: Boolean = false)

// target — намерение пользователя. mode — применённые правила раздачи.
// Адрес на tun сам по себе не подтверждает доступность сервера.
fun tetherStatus(st: Map<String, String>, vpn: Vpn): TetherStatus {
    val toVpn = st["target"] != "direct"
    return when {
        st.isEmpty() -> TetherStatus("Раздача", "Узнаю состояние…")
        st["daemon"] == "0" -> TetherStatus("Модуль не запущен", "Состояние раздачи неизвестно", true)
        ifaces(st).isEmpty() -> TetherStatus("Раздача выключена", "Включите Wi-Fi или USB-раздачу в настройках телефона")
        st["mode"] == "blocked" -> TetherStatus("Раздача ждёт VPN", "Интернет устройствам закрыт", true)
        st["mode"] == "direct" -> TetherStatus("Раздача напрямую", if (toVpn) "Выбран VPN, но сейчас трафик идёт мимо него" else "Мимо VPN", toVpn)
        st["mode"] != "vpn" -> TetherStatus("Раздача", "Уточняю режим…", true)
        st["vpn_up"] != "1" -> TetherStatus("Раздача ждёт VPN", "Туннель пока недоступен", true)
        st["vpn_tun"] != "tun77" && (st["vpn_tun"] != null || !vpn.on) ->
            TetherStatus("Раздача через внешний VPN", "Доступ в интернет не проверен")
        vpn.state == "up" && vpn.on -> TetherStatus("Раздача через VPN", plainName(vpn.name))
        vpn.state == "connecting" -> TetherStatus("Раздача ждёт VPN", "Подключаюсь к серверу…", true)
        else -> TetherStatus("VPN недоступен", vpn.err.ifBlank { "Туннель не отвечает" }, true)
    }
}
