package com.zolo.music.ui

import android.content.Context
import androidx.compose.ui.graphics.Color
import androidx.palette.graphics.Palette
import coil3.imageLoader
import coil3.request.ImageRequest
import coil3.request.SuccessResult
import coil3.request.allowHardware
import coil3.toBitmap
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * Color dominante de una carátula, oscurecido y desaturado para usarse como fondo
 * del reproductor sin perder contraste ni la estética grafito/dorado de Zolo.
 */
object CoverPalette {
    private const val MAX_CACHE = 48
    private val cache = ConcurrentHashMap<String, Color>()

    private fun cacheKey(artUrl: String): String = artUrl.substringBefore('?')

    fun cached(artUrl: String?): Color? =
        artUrl?.takeIf { it.isNotBlank() }?.let { cache[cacheKey(it)] }

    suspend fun dominantColor(context: Context, artUrl: String?): Color? {
        if (artUrl.isNullOrBlank()) return null
        cached(artUrl)?.let { return it }
        val color = withContext(Dispatchers.IO) {
            runCatching {
                val request = ImageRequest.Builder(context)
                    .data(artUrl)
                    .size(64)
                    .allowHardware(false)
                    .build()
                val image = (context.imageLoader.execute(request) as? SuccessResult)?.image
                    ?: return@runCatching null
                val bitmap = image.toBitmap(image.width, image.height)
                val palette = Palette.from(bitmap).generate()
                val swatch = palette.dominantSwatch
                    ?: palette.vibrantSwatch
                    ?: palette.mutedSwatch
                swatch?.rgb?.let(::sanitize)
            }.getOrNull()
        }
        if (color != null) {
            val key = cacheKey(artUrl)
            if (cache.size >= MAX_CACHE) cache.clear()
            cache[key] = color
        }
        return color
    }

    /** Tono del cover con saturación moderada y luminosidad baja (fondo oscuro). */
    private fun sanitize(rgb: Int): Color {
        val hsv = FloatArray(3)
        android.graphics.Color.colorToHSV(rgb, hsv)
        val saturation = hsv[1].coerceIn(0.35f, 0.65f)
        val value = hsv[2].coerceIn(0.22f, 0.34f)
        return Color(android.graphics.Color.HSVToColor(floatArrayOf(hsv[0], saturation, value)))
    }
}
