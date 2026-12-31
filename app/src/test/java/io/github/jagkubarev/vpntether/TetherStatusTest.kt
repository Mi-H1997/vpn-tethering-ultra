package io.github.jagkubarev.vpntether

import org.junit.Assert.*
import org.junit.Test

class TetherStatusTest {
    private val st = mapOf("ifaces" to "wlan2", "target" to "vpn", "mode" to "vpn", "vpn_up" to "1", "vpn_tun" to "tun77")

    @Test fun failedCoreCanStillBeStopped() {
        assertTrue(Vpn(state = "error").on)
        assertFalse(Vpn().on)
        assertFalse(Vpn(state = "error", on = false).on)
    }

    @Test fun appliedModeWinsOverIntentAndInterface() {
        val vpn = Vpn(state = "up")
        assertTrue(tetherStatus(st + ("mode" to "blocked"), vpn).warn)
        assertTrue(tetherStatus(st + ("mode" to "direct"), vpn).warn)
        assertTrue(tetherStatus(st + ("vpn_up" to "0"), vpn).warn)
        assertFalse(tetherStatus(st, vpn).warn)
    }

    @Test fun addressAloneIsNotConnectivity() {
        for (state in listOf("nonet", "noreply", "error", "connecting", "off")) {
            assertTrue(state, tetherStatus(st, Vpn(state = state)).warn)
        }
        val external = tetherStatus(st + ("vpn_tun" to "tun0"), Vpn())
        assertTrue(external.detail.contains("не проверен"))
    }
}
