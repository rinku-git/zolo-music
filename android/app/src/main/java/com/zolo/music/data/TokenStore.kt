package com.zolo.music.data

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.longPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import com.zolo.music.data.api.TokenResponse
import dagger.hilt.android.qualifiers.ApplicationContext
import java.time.Instant
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first

private val Context.sessionDataStore: DataStore<Preferences> by preferencesDataStore(name = "zolo_session")

data class StoredSession(
    val accessToken: String,
    val refreshToken: String,
    val accessExpiresAtMs: Long,
    val refreshExpiresAtMs: Long,
    val user: SessionUser,
) {
    fun accessExpired(nowMs: Long = System.currentTimeMillis()): Boolean =
        nowMs >= accessExpiresAtMs - 60_000L
}

@Singleton
class TokenStore @Inject constructor(@ApplicationContext context: Context) {

    private val dataStore = context.sessionDataStore
    private val _session = MutableStateFlow<StoredSession?>(null)
    val session: StateFlow<StoredSession?> = _session.asStateFlow()

    val accessToken: String? get() = _session.value?.accessToken
    val refreshToken: String? get() = _session.value?.refreshToken

    suspend fun load() {
        val prefs = dataStore.data.first()
        val access = prefs[Keys.access] ?: return
        val refresh = prefs[Keys.refresh] ?: return
        val userId = prefs[Keys.userId] ?: return
        val username = prefs[Keys.username] ?: return
        _session.value = StoredSession(
            accessToken = access,
            refreshToken = refresh,
            accessExpiresAtMs = prefs[Keys.accessExpires] ?: 0L,
            refreshExpiresAtMs = prefs[Keys.refreshExpires] ?: 0L,
            user = SessionUser(
                id = userId,
                username = username,
                role = prefs[Keys.role] ?: "listener",
                totpEnabled = prefs[Keys.totpEnabled] ?: false,
                avatarUrl = prefs[Keys.avatarUrl],
            ),
        )
    }

    suspend fun save(response: TokenResponse) {
        val now = System.currentTimeMillis()
        val stored = StoredSession(
            accessToken = response.accessToken,
            refreshToken = response.refreshToken,
            accessExpiresAtMs = parseInstant(response.expiresAt, now + 14 * 60_000L),
            refreshExpiresAtMs = parseInstant(
                response.refreshExpiresAt,
                now + 30L * 24 * 60 * 60_000L,
            ),
            user = response.user.toSessionUser(),
        )
        _session.value = stored
        dataStore.edit { prefs ->
            prefs[Keys.access] = stored.accessToken
            prefs[Keys.refresh] = stored.refreshToken
            prefs[Keys.accessExpires] = stored.accessExpiresAtMs
            prefs[Keys.refreshExpires] = stored.refreshExpiresAtMs
            prefs[Keys.userId] = stored.user.id
            prefs[Keys.username] = stored.user.username
            prefs[Keys.role] = stored.user.role
            prefs[Keys.totpEnabled] = stored.user.totpEnabled
            val avatar = stored.user.avatarUrl
            if (avatar.isNullOrBlank()) prefs.remove(Keys.avatarUrl) else prefs[Keys.avatarUrl] = avatar
        }
    }

    /** Actualiza los datos del usuario (por ejemplo tras cambiar la foto) sin tocar los tokens. */
    suspend fun updateUser(user: SessionUser) {
        val current = _session.value ?: return
        _session.value = current.copy(user = user)
        dataStore.edit { prefs ->
            prefs[Keys.username] = user.username
            prefs[Keys.role] = user.role
            prefs[Keys.totpEnabled] = user.totpEnabled
            val avatar = user.avatarUrl
            if (avatar.isNullOrBlank()) prefs.remove(Keys.avatarUrl) else prefs[Keys.avatarUrl] = avatar
        }
    }

    suspend fun clear() {
        _session.value = null
        dataStore.edit { it.clear() }
    }

    private fun parseInstant(value: String, fallback: Long): Long =
        runCatching { Instant.parse(value).toEpochMilli() }.getOrDefault(fallback)

    private object Keys {
        val access = stringPreferencesKey("access_token")
        val refresh = stringPreferencesKey("refresh_token")
        val accessExpires = longPreferencesKey("access_expires_at")
        val refreshExpires = longPreferencesKey("refresh_expires_at")
        val userId = stringPreferencesKey("user_id")
        val username = stringPreferencesKey("username")
        val role = stringPreferencesKey("role")
        val totpEnabled = booleanPreferencesKey("totp_enabled")
        val avatarUrl = stringPreferencesKey("avatar_url")
    }
}
