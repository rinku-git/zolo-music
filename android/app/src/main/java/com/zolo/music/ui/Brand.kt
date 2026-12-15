package com.zolo.music.ui

import androidx.compose.foundation.Canvas
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import com.zolo.music.ui.theme.ZoloGold

/** Onda de audio dorada del isotipo de Zolo; se usa en login y en el saludo de inicio. */
@Composable
fun ZoloWaveMark(
    modifier: Modifier = Modifier,
    colors: List<Color> = listOf(Color(0xFFFFE873), ZoloGold),
) {
    Canvas(modifier) {
        val heights = floatArrayOf(0.22f, 0.4f, 0.66f, 0.92f, 0.58f, 0.9f, 0.62f, 0.38f, 0.2f)
        val barWidth = size.width / (heights.size * 2.1f)
        val gap = (size.width - barWidth * heights.size) / (heights.size - 1)
        heights.forEachIndexed { index, heightFactor ->
            val barHeight = size.height * heightFactor
            drawRoundRect(
                brush = Brush.verticalGradient(colors = colors),
                topLeft = Offset(
                    x = index * (barWidth + gap),
                    y = (size.height - barHeight) / 2f,
                ),
                size = Size(barWidth, barHeight),
                cornerRadius = CornerRadius(barWidth / 2f, barWidth / 2f),
            )
        }
    }
}
