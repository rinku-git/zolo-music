package com.zolo.music.data

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import com.zolo.music.data.api.PlayEventDto
import com.zolo.music.data.api.PlaysRequestDto
import com.zolo.music.data.api.ZoloApi
import dagger.hilt.android.qualifiers.ApplicationContext
import java.time.Instant
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.sync.Mutex
import kotlinx.serialization.Serializable
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json

/** Escucha pendiente de enviar. Se guarda en disco hasta que el servidor la confirma. */
@Serializable
data class PendingPlay(
    val clientEventId: String,
    val recordingId: String,
    val playedAtMs: Long,
    val msPlayed: Int,
    val completed: Boolean,
)

private val Context.playQueueDataStore: DataStore<Preferences> by preferencesDataStore(
    name = "zolo_play_queue",
)

/**
 * Historial de escuchas: cola local de envío y lectura del historial reciente del servidor.
 *
 * Cada escucha lleva un `client_event_id` generado aquí, así que reenviar un lote después
 * de un fallo no duplica datos en el servidor.
 */
@Singleton
class HistoryRepository @Inject constructor(
    @ApplicationContext private val context: Context,
    private val api: ZoloApi,
    private val json: Json,
) {
    private val flushMutex = Mutex()

    private val pendingKey = stringPreferencesKey("pending")

    /** Número de escuchas guardadas en disco pendientes de enviar al servidor. */
    val pendingCount: Flow<Int> = context.playQueueDataStore.data.map { prefs ->
        decode(prefs[pendingKey]).size
    }

    /**
     * Guarda o actualiza una escucha con un [clientEventId] estable. Al cruzar el umbral
     * se crea; al terminar la pista se reenvía con la posición final y no se duplica.
     */
    suspend fun record(
        recordingId: String,
        clientEventId: String,
        playedAtMs: Long,
        msPlayed: Int,
        completed: Boolean,
    ) {
        if (recordingId.isBlank()) return
        val play = PendingPlay(
            clientEventId = clientEventId,
            recordingId = recordingId,
            playedAtMs = playedAtMs,
            msPlayed = msPlayed.coerceIn(0, MAX_PLAYED_MS),
            completed = completed,
        )
        context.playQueueDataStore.edit { prefs ->
            val current = decode(prefs[pendingKey])
            val existing = current.firstOrNull { it.clientEventId == play.clientEventId }
            val merged = if (existing == null) {
                play
            } else {
                play.copy(
                    playedAtMs = minOf(existing.playedAtMs, play.playedAtMs),
                    msPlayed = maxOf(existing.msPlayed, play.msPlayed),
                    completed = existing.completed || play.completed,
                )
            }
            val updated = (current.filterNot { it.clientEventId == play.clientEventId } + merged)
                .takeLast(MAX_PENDING)
            prefs[pendingKey] = json.encodeToString(updated)
        }
    }

    /** Envía lo pendiente en lotes. Si falla, deja el resto para el siguiente intento. */
    suspend fun flush() {
        if (!flushMutex.tryLock()) return
        try {
            while (true) {
                val pending = context.playQueueDataStore.data.map { decode(it[pendingKey]) }.first()
                if (pending.isEmpty()) return
                val batch = pending.take(BATCH_SIZE)
                apiCall(json) {
                    api.recordPlays(PlaysRequestDto(events = batch.map { it.toDto() }))
                }
                val sent = batch.map { it.clientEventId }.toSet()
                context.playQueueDataStore.edit { prefs ->
                    prefs[pendingKey] = json.encodeToString(
                        decode(prefs[pendingKey]).filterNot { it.clientEventId in sent },
                    )
                }
            }
        } catch (e: Exception) {
            if (e is CancellationException) throw e
        } finally {
            flushMutex.unlock()
        }
    }

    /** Historial reciente del usuario según el servidor, de la más reciente a la más antigua. */
    suspend fun recent(limit: Int = 12): List<RecentTrack> =
        apiCall(json) { api.recentPlays(limit) }.tracks.map { track ->
            RecentTrack(
                id = track.id,
                title = track.title,
                artist = track.artists.joinToString(", ").takeIf { it.isNotBlank() },
                artUrl = track.artUrl,
                playedAtMs = track.playedAt?.let { runCatching { Instant.parse(it).toEpochMilli() }.getOrNull() }
                    ?: 0L,
            )
        }

    private fun PendingPlay.toDto() = PlayEventDto(
        clientEventId = clientEventId,
        recordingId = recordingId,
        playedAt = Instant.ofEpochMilli(playedAtMs).toString(),
        msPlayed = msPlayed,
        completed = completed,
    )

    private fun decode(raw: String?): List<PendingPlay> {
        if (raw.isNullOrBlank()) return emptyList()
        return runCatching { json.decodeFromString<List<PendingPlay>>(raw) }.getOrDefault(emptyList())
    }

    private companion object {
        const val BATCH_SIZE = 100
        const val MAX_PENDING = 500
        const val MAX_PLAYED_MS = 24 * 60 * 60 * 1000
    }
}
