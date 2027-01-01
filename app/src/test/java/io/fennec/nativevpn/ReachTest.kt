package io.fennec.nativevpn

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ReachTest {
    @Test fun verdicts() {
        fun t(l: String) = reachRow(l)!!.let { "${it.first}: ${it.second}" }
        assertEquals("Telegram: напрямую", t("kws2.web.telegram.org|149.154.167.220|ok|ok"))
        assertEquals("youtube.com: через обход", t("www.youtube.com|1.2.3.4|tls|ok"))
        assertEquals("x.com: только VPN: адрес закрыт", t("x.com|1.2.3.4|tcp|-"))
        assertEquals("discord.com: с обходом встаёт на 16 КБ", t("discord.com|1.2.3.4|tls|data:16"))
        assertEquals("работает", tgServers("1,2,3,4,5"))
        assertEquals("отвечают не все серверы, молчат 2, 5", tgServers("1,3,4"))
        assertNull(reachRow(""))
    }
}
