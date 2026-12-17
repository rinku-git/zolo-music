package com.zolo.music.data

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import dagger.hilt.android.qualifiers.ApplicationContext
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import kotlinx.serialization.Serializable
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json

@Serializable
data class RecentTrack(
    val id: String,
    val title: String,
    val artist: String? = null,
    val artUrl: String? = null,
    val playedAtMs: Long = 0L,
)

private val Context.recentsDataStore: DataStore<Preferences> by preferencesDataStore(
    name = "zolo_recents",
)

/**
 * Historial local de reproducción para la sección "Escuchado recientemente".
 *
 * Se guarda solo en el dispositivo (DataStore) porque el backend todavía no expone
 * historial por usuario. Cada pista se identifica por su `recording_id`; al volver a
 * sonar se mueve al frente en vez de duplicarse.
 */
@Singleton
class RecentRepository @Inject constructor(@ApplicationContext private val context: Context) {

    private val json = Json { ignoreUnknownKeys = true }

    val tracks: Flow<List<RecentTrack>> = context.recentsDataStore.data.map { prefs ->
        decode(prefs[Key])
    }

    suspend fun record(track: RecentTrack) {
        if (track.id.isBlank() || track.title.isBlank()) return
        context.recentsDataStore.edit { prefs ->
            val current = decode(prefs[Key])
            val updated = (listOf(track) + current.filterNot { it.id == track.id }).take(MAX_RECENTS)
            prefs[Key] = json.encodeToString(updated)
        }
    }

    /** Borra solo el respaldo local; el historial del servidor no se toca. */
    suspend fun clear() {
        context.recentsDataStore.edit { prefs -> prefs.remove(Key) }
    }

    private fun decode(raw: String?): List<RecentTrack> {
        if (raw.isNullOrBlank()) return emptyList()
        return runCatching { json.decodeFromString<List<RecentTrack>>(raw) }
            .getOrDefault(emptyList())
    }

    private companion object {
        val Key = stringPreferencesKey("tracks")
        const val MAX_RECENTS = 12
    }
}
