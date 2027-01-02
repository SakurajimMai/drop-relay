package com.droprelay.app.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import com.droprelay.app.data.AppThemeMode

/**
 * Exact Kettu.sh (`https://www.kettu.sh/`) dual-theme semantic tokens
 * synchronized 1:1 with `web/static/css/app.css` (`--kt-*`).
 */
@Immutable
data class KettuPalette(
    val isDark: Boolean,
    val page: Color,
    val sidebar: Color,
    val card: Color,
    val soft: Color,
    val ice: Color,
    val iceStrong: Color,
    val ink: Color,
    val text: Color,
    val muted: Color,
    val line: Color,
    val lineStrong: Color,
    val solid: Color,
    val onSolid: Color,
    val fox: Color,
    val foxSoft: Color,
    val blue: Color,
    val blueSoft: Color,
    val green: Color,
    val greenSoft: Color,
    val amber: Color,
    val amberSoft: Color,
    val red: Color,
    val redSoft: Color,
    val codeBg: Color,
)

val LightKettuPalette = KettuPalette(
    isDark = false,
    page = Color(0xFFF5F6F8),
    sidebar = Color(0xFFF1F3F7),
    card = Color(0xFFFFFFFF),
    soft = Color(0xFFF5F6F8),
    ice = Color(0xFFECEFF4),
    iceStrong = Color(0xFFE2E6EE),
    ink = Color(0xFF10131C),
    text = Color(0xB310131C),
    muted = Color(0x8A10131C),
    line = Color(0x1710131C),
    lineStrong = Color(0x2910131C),
    solid = Color(0xFF10131C),
    onSolid = Color(0xFFFFFFFF),
    fox = Color(0xFFEA5519),
    foxSoft = Color(0xFFFDF0E9),
    blue = Color(0xFF2B66D9),
    blueSoft = Color(0xFFEDF3FD),
    green = Color(0xFF17814F),
    greenSoft = Color(0xFFE9F6EF),
    amber = Color(0xFF946000),
    amberSoft = Color(0xFFFBF3E0),
    red = Color(0xFFC23730),
    redSoft = Color(0xFFFCEDEC),
    codeBg = Color(0xFFF3F4F7),
)

val DarkKettuPalette = KettuPalette(
    isDark = true,
    page = Color(0xFF0B0E18),
    sidebar = Color(0xFF0E121E),
    card = Color(0xFF171B26),
    soft = Color(0xFF121622),
    ice = Color(0xFF1D2230),
    iceStrong = Color(0xFF262C3D),
    ink = Color(0xFFF4F5F7),
    text = Color(0xB8F4F5F7),
    muted = Color(0x8FF4F5F7),
    line = Color(0x18FFFFFF),
    lineStrong = Color(0x29FFFFFF),
    solid = Color(0xFFF4F5F7),
    onSolid = Color(0xFF10131C),
    fox = Color(0xFFFF7A42),
    foxSoft = Color(0x29FF7A42),
    blue = Color(0xFF82A9FF),
    blueSoft = Color(0x266B9BFF),
    green = Color(0xFF5BCF98),
    greenSoft = Color(0x263FBF86),
    amber = Color(0xFFEEC269),
    amberSoft = Color(0x24F0C062),
    red = Color(0xFFF58D86),
    redSoft = Color(0x26F87171),
    codeBg = Color(0xFF121520),
)

val LocalKettuPalette = staticCompositionLocalOf { LightKettuPalette }

private val DropRelayLightColorScheme = lightColorScheme(
    primary = LightKettuPalette.solid,
    onPrimary = LightKettuPalette.onSolid,
    primaryContainer = LightKettuPalette.foxSoft,
    onPrimaryContainer = LightKettuPalette.fox,
    secondary = LightKettuPalette.blue,
    onSecondary = Color.White,
    secondaryContainer = LightKettuPalette.blueSoft,
    onSecondaryContainer = LightKettuPalette.blue,
    tertiary = LightKettuPalette.fox,
    background = LightKettuPalette.page,
    onBackground = LightKettuPalette.ink,
    surface = LightKettuPalette.card,
    onSurface = LightKettuPalette.ink,
    surfaceVariant = LightKettuPalette.ice,
    onSurfaceVariant = LightKettuPalette.text,
    outline = LightKettuPalette.lineStrong,
    outlineVariant = LightKettuPalette.line,
    error = LightKettuPalette.red,
    onError = Color.White,
)

private val DropRelayDarkColorScheme = darkColorScheme(
    primary = DarkKettuPalette.solid,
    onPrimary = DarkKettuPalette.onSolid,
    primaryContainer = DarkKettuPalette.foxSoft,
    onPrimaryContainer = DarkKettuPalette.fox,
    secondary = DarkKettuPalette.blue,
    onSecondary = DarkKettuPalette.onSolid,
    secondaryContainer = DarkKettuPalette.blueSoft,
    onSecondaryContainer = DarkKettuPalette.blue,
    tertiary = DarkKettuPalette.fox,
    background = DarkKettuPalette.page,
    onBackground = DarkKettuPalette.ink,
    surface = DarkKettuPalette.card,
    onSurface = DarkKettuPalette.ink,
    surfaceVariant = DarkKettuPalette.ice,
    onSurfaceVariant = DarkKettuPalette.text,
    outline = DarkKettuPalette.lineStrong,
    outlineVariant = DarkKettuPalette.line,
    error = DarkKettuPalette.red,
    onError = DarkKettuPalette.onSolid,
)

private val DropRelayTypography = Typography(
    headlineSmall = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Bold,
        fontSize = 21.sp,
        lineHeight = 27.sp,
        letterSpacing = (-0.3).sp,
    ),
    titleMedium = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.SemiBold,
        fontSize = 16.sp,
        lineHeight = 22.sp,
        letterSpacing = (-0.15).sp,
    ),
    titleSmall = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.SemiBold,
        fontSize = 14.sp,
        lineHeight = 20.sp,
    ),
    bodyMedium = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Normal,
        fontSize = 14.sp,
        lineHeight = 20.sp,
    ),
    bodySmall = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Normal,
        fontSize = 12.sp,
        lineHeight = 17.sp,
    ),
    labelLarge = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.SemiBold,
        fontSize = 13.sp,
        lineHeight = 18.sp,
    ),
    labelSmall = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontWeight = FontWeight.Medium,
        fontSize = 11.sp,
        lineHeight = 15.sp,
    ),
)

@Composable
fun DropRelayTheme(
    themeMode: AppThemeMode,
    content: @Composable () -> Unit,
) {
    val systemDark = isSystemInDarkTheme()
    val useDark = when (themeMode) {
        AppThemeMode.LIGHT -> false
        AppThemeMode.DARK -> true
        AppThemeMode.SYSTEM -> systemDark
    }
    val palette = if (useDark) DarkKettuPalette else LightKettuPalette
    val colorScheme = if (useDark) DropRelayDarkColorScheme else DropRelayLightColorScheme

    CompositionLocalProvider(LocalKettuPalette provides palette) {
        MaterialTheme(
            colorScheme = colorScheme,
            typography = DropRelayTypography,
            content = content,
        )
    }
}
