package com.zolo.music.playback

import com.zolo.music.data.api.ZoloApi
import java.io.IOException
import java.time.Instant
import java.util.concurrent.ConcurrentHashMap
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class PlaybackUrlProvider @Inject constructor(
    private val api: ZoloApi,
) {
    private data class Cached(val url: String, val expiresAtMs: Long)

    private val cache = ConcurrentHashMap<String, Cached>()

    fun urlFor(recordingId: String, forceRefresh: Boolean = false): String {
        val now = System.currentTimeMillis()
        if (!forceRefresh) {
            cache[recordingId]
                ?.takeIf { it.expiresAtMs - now > 60_000L }
                ?.let { return it.url }
        }

        val response = api.playbackCall(recordingId).execute()
        if (!response.isSuccessful) {
            throw IOException("No se pudo firmar la pista (${response.code()})")
        }
        val ticket = response.body() ?: throw IOException("Respuesta de reproducción vacía")
        val expiresAt = runCatching { Instant.parse(ticket.expiresAt).toEpochMilli() }
            .getOrDefault(now + 50 * 60_000L)
        cache[recordingId] = Cached(ticket.url, expiresAt)
        return ticket.url
    }

    fun invalidate(recordingId: String) {
        cache.remove(recordingId)
    }
}
