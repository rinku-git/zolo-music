package com.zolo.music.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

val ZoloGold = Color(0xFFFFD700)
val ZoloGraphite = Color(0xFF0A0A0A)
val ZoloSurface = Color(0xFF151515)
val ZoloSurfaceVariant = Color(0xFF232323)
val ZoloText = Color(0xFFF2F2F2)
val ZoloMuted = Color(0xFFBDBDBD)

private val ZoloColors = darkColorScheme(
    primary = ZoloGold,
    onPrimary = Color.Black,
    secondary = Color(0xFFE6C200),
    onSecondary = Color.Black,
    background = ZoloGraphite,
    onBackground = ZoloText,
    surface = ZoloSurface,
    onSurface = ZoloText,
    surfaceVariant = ZoloSurfaceVariant,
    onSurfaceVariant = ZoloMuted,
    outline = Color(0xFF3A3A3A),
    error = Color(0xFFFF6B6B),
)

@Composable
fun ZoloTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = ZoloColors,
        typography = Typography(),
        content = content,
    )
}
