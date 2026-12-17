package com.zolo.music.ui

import android.content.Context
import android.graphics.Bitmap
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

    fun clearCache() {
        cache.clear()
    }

    suspend fun dominantColor(context: Context, artUrl: String?): Color? {
        if (artUrl.isNullOrBlank()) return null
        cached(artUrl)?.let { return it }
        val color = withContext(Dispatchers.IO) {
            runCatching {
                val request = ImageRequest.Builder(context)
                    .data(artUrl)
                    .size(64)
                    .diskCacheKey(imageCacheKey(artUrl))
                    .allowHardware(false)
                    .build()
                val image = (context.imageLoader.execute(request) as? SuccessResult)?.image
                    ?: return@runCatching null
                val bitmap = image.toBitmap(image.width, image.height)
                val palette = Palette.from(bitmap).generate()
                val swatch = palette.dominantSwatch
                    ?: palette.vibrantSwatch
                    ?: palette.mutedSwatch
                val rgb = swatch?.rgb ?: averageRgb(bitmap) ?: return@runCatching null
                sanitize(rgb)
            }.getOrNull()
        }
        if (color != null) {
            val key = cacheKey(artUrl)
            if (cache.size >= MAX_CACHE) cache.clear()
            cache[key] = color
        }
        return color
    }

    /** Promedio de píxeles opacos como respaldo si Palette no devuelve swatches. */
    private fun averageRgb(bitmap: Bitmap): Int? {
        var r = 0L
        var g = 0L
        var b = 0L
        var count = 0L
        val stepX = (bitmap.width / 16).coerceAtLeast(1)
        val stepY = (bitmap.height / 16).coerceAtLeast(1)
        var y = 0
        while (y < bitmap.height) {
            var x = 0
            while (x < bitmap.width) {
                val pixel = bitmap.getPixel(x, y)
                if (android.graphics.Color.alpha(pixel) >= 128) {
                    r += android.graphics.Color.red(pixel)
                    g += android.graphics.Color.green(pixel)
                    b += android.graphics.Color.blue(pixel)
                    count++
                }
                x += stepX
            }
            y += stepY
        }
        if (count == 0L) return null
        return android.graphics.Color.rgb((r / count).toInt(), (g / count).toInt(), (b / count).toInt())
    }

    /** Tono del cover con saturación y luminosidad medias para que se note de fondo. */
    private fun sanitize(rgb: Int): Color {
        val hsv = FloatArray(3)
        android.graphics.Color.colorToHSV(rgb, hsv)
        val saturation = hsv[1].coerceIn(0.45f, 0.78f)
        val value = hsv[2].coerceIn(0.30f, 0.44f)
        return Color(android.graphics.Color.HSVToColor(floatArrayOf(hsv[0], saturation, value)))
    }
}
