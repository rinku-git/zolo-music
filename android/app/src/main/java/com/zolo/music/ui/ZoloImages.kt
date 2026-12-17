package com.zolo.music.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import coil3.request.ImageRequest

/**
 * Clave estable de caché para una imagen. Las URLs de B2 son firmadas y cambian
 * en la query en cada respuesta de la API; la ruta sin query sí es estable.
 */
fun imageCacheKey(url: String): String = url.substringBefore('?')

/**
 * Construye la petición de Coil para una URL de imagen con clave de disco
 * estable, de modo que una portada descargada se reutilice aunque la firma
 * cambie. La caché en memoria sigue usando la URL completa de Coil.
 */
@Composable
fun rememberZoloImageRequest(url: String?): ImageRequest? {
    val context = LocalContext.current.applicationContext
    return remember(url, context) {
        url?.takeIf { it.isNotBlank() }?.let { raw ->
            ImageRequest.Builder(context)
                .data(raw)
                .diskCacheKey(imageCacheKey(raw))
                .build()
        }
    }
}
