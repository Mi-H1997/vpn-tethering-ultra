package io.github.jagkubarev.vpntether

import android.content.Context
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/** Цвета, которых нет в схеме Material: внимание и приглушённый текст. */
data class Extra(val warn: Color, val warnSoft: Color, val good: Color, val dark: Boolean)

val LocalExtra = staticCompositionLocalOf { Extra(Color.Unspecified, Color.Unspecified, Color.Unspecified, false) }

private val Light = lightColorScheme(
    primary = Color(0xFF0B7A5B), onPrimary = Color.White, primaryContainer = Color(0xFFD3EEE2), onPrimaryContainer = Color(0xFF06402F),
    secondary = Color(0xFF4A6359), onSecondary = Color.White, secondaryContainer = Color(0xFFDCE9E2), onSecondaryContainer = Color(0xFF1B2F27),
    background = Color(0xFFF3F6F3), onBackground = Color(0xFF17211D), surface = Color(0xFFF3F6F3), onSurface = Color(0xFF17211D),
    surfaceVariant = Color(0xFFE4EBE6), onSurfaceVariant = Color(0xFF55635C), surfaceContainerLowest = Color.White, surfaceContainerLow = Color.White,
    surfaceContainer = Color(0xFFFCFDFC), surfaceContainerHigh = Color(0xFFFFFFFF), surfaceContainerHighest = Color(0xFFE4EBE6),
    outline = Color(0xFF8A9891), outlineVariant = Color(0xFFD5DED8), error = Color(0xFFB3261E), onError = Color.White,
    errorContainer = Color(0xFFF9DEDC), onErrorContainer = Color(0xFF5C1512),
)

private val Dark = darkColorScheme(
    primary = Color(0xFF5AD8A6), onPrimary = Color(0xFF00382A), primaryContainer = Color(0xFF14382C), onPrimaryContainer = Color(0xFFB4F2D8),
    secondary = Color(0xFFA9C7BA), onSecondary = Color(0xFF15332A), secondaryContainer = Color(0xFF24352E), onSecondaryContainer = Color(0xFFCFE6DB),
    background = Color(0xFF0D1311), onBackground = Color(0xFFE5ECE8), surface = Color(0xFF0D1311), onSurface = Color(0xFFE5ECE8),
    surfaceVariant = Color(0xFF222C28), onSurfaceVariant = Color(0xFF9DABA4), surfaceContainerLowest = Color(0xFF0A0F0D), surfaceContainerLow = Color(0xFF161E1B),
    surfaceContainer = Color(0xFF141B18), surfaceContainerHigh = Color(0xFF1B2420), surfaceContainerHighest = Color(0xFF263029),
    outline = Color(0xFF74837B), outlineVariant = Color(0xFF2A3530), error = Color(0xFFFF8A80), onError = Color(0xFF5C1512),
    errorContainer = Color(0xFF4A1D1A), onErrorContainer = Color(0xFFFFDAD6),
)

/** Оформление: системное, светлое, тёмное — выбор в «Ещё». */
object Look {
    var mode by mutableStateOf("")
        private set

    fun load(c: Context) { mode = prefs(c).getString("theme", "") ?: "" }

    fun set(c: Context, v: String) { mode = v; prefs(c).edit().putString("theme", v).apply() }

    fun prefs(c: Context) = c.getSharedPreferences("app", Context.MODE_PRIVATE)!!

    @Composable
    fun dark() = when (mode) { "light" -> false; "dark" -> true; else -> isSystemInDarkTheme() }
}

val Digits = TextStyle(fontFeatureSettings = "tnum")

@Composable
fun AppTheme(content: @Composable () -> Unit) {
    val dark = Look.dark()
    val base = Typography()
    val extra = if (dark) Extra(Color(0xFFFFC074), Color(0xFF3B2A12), Color(0xFF5AD8A6), true) else Extra(Color(0xFF9A5200), Color(0xFFFCEBD3), Color(0xFF0B7A5B), false)
    CompositionLocalProvider(LocalExtra provides extra) {
        MaterialTheme(
            colorScheme = if (dark) Dark else Light,
            shapes = Shapes(
                extraSmall = RoundedCornerShape(8.dp), small = RoundedCornerShape(10.dp), medium = RoundedCornerShape(16.dp),
                large = RoundedCornerShape(20.dp), extraLarge = RoundedCornerShape(26.dp),
            ),
            typography = base.copy(
                headlineSmall = base.headlineSmall.copy(fontWeight = FontWeight.SemiBold, letterSpacing = (-0.3).sp),
                titleLarge = base.titleLarge.copy(fontWeight = FontWeight.SemiBold),
                titleMedium = base.titleMedium.copy(fontWeight = FontWeight.SemiBold),
                bodyMedium = base.bodyMedium.copy(lineHeight = 19.sp),
                bodySmall = base.bodySmall.copy(lineHeight = 17.sp),
            ),
            content = content,
        )
    }
}
