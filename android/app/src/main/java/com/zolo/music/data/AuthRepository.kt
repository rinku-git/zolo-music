package com.zolo.music.data

import android.os.Build
import com.zolo.music.data.api.LoginRequest
import com.zolo.music.data.api.RefreshRequest
import com.zolo.music.data.api.UserDto
import com.zolo.music.data.api.ZoloApi
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.StateFlow
import kotlinx.serialization.json.Json
import okhttp3.MediaType.Companion.toMediaTypeOrNull
import okhttp3.MultipartBody
import okhttp3.RequestBody.Companion.toRequestBody

@Singleton
class AuthRepository @Inject constructor(
    private val api: ZoloApi,
    private val tokenStore: TokenStore,
    private val sessionState: SessionStateHolder,
    private val json: Json,
) {

    val state: StateFlow<SessionState> = sessionState.state

    suspend fun restore() {
        try {
            tokenStore.load()
        } catch (e: Exception) {
            if (e is CancellationException) throw e
            sessionState.set(SessionState.LoggedOut)
            return
        }

        val stored = tokenStore.session.value
        if (stored == null) {
            sessionState.set(SessionState.LoggedOut)
            return
        }
        if (!stored.accessExpired()) {
            sessionState.set(SessionState.LoggedIn(stored.user))
            refreshProfileQuietly()
            return
        }

        val refreshed = try {
            apiCall(json) {
                api.refresh(
                    RefreshRequest(
                        refreshToken = stored.refreshToken,
                        deviceName = deviceName(),
                        platform = "android",
                    ),
                )
            }
        } catch (e: ApiException) {
            if (e.code == "network") {
                sessionState.set(SessionState.LoggedIn(stored.user))
                return
            }
            tokenStore.clear()
            sessionState.set(SessionState.LoggedOut)
            return
        } catch (e: Exception) {
            if (e is CancellationException) throw e
            tokenStore.clear()
            sessionState.set(SessionState.LoggedOut)
            return
        }

        tokenStore.save(refreshed)
        sessionState.set(SessionState.LoggedIn(refreshed.user.toSessionUser()))
    }

    suspend fun login(username: String, password: String, totpCode: String): Result<Unit> {
        return try {
            val response = apiCall(json) {
                api.login(
                    LoginRequest(
                        username = username.trim(),
                        password = password,
                        totpCode = totpCode.trim().ifEmpty { null },
                        deviceName = deviceName(),
                        platform = "android",
                    ),
                )
            }
            tokenStore.save(response)
            sessionState.set(SessionState.LoggedIn(response.user.toSessionUser()))
            Result.success(Unit)
        } catch (e: Exception) {
            if (e is CancellationException) throw e
            Result.failure(e)
        }
    }

    suspend fun logout() {
        runCatching { api.logout() }
        tokenStore.clear()
        sessionState.set(SessionState.LoggedOut)
    }

    suspend fun sessions() = apiCall(json) { api.mySessions() }.sessions

    suspend fun revokeSession(id: String) = apiCall(json) { api.revokeMySession(id) }

    suspend fun revokeOtherSessions(): Int =
        apiCall(json) { api.revokeOtherSessions() }.revoked

    suspend fun ping() = apiCall(json) { api.ping() }

    /** Sube una foto de perfil (el servidor la recorta y genera la variante de 320 px). */
    suspend fun uploadAvatar(bytes: ByteArray, contentType: String?) {
        val mediaType = (contentType ?: "image/jpeg").toMediaTypeOrNull()
        val part = MultipartBody.Part.createFormData(
            "avatar",
            "avatar.jpg",
            bytes.toRequestBody(mediaType),
        )
        val response = apiCall(json) { api.uploadAvatar(part) }
        applyUser(response.user)
    }

    suspend fun deleteAvatar() {
        val response = apiCall(json) { api.deleteAvatar() }
        applyUser(response.user)
    }

    private suspend fun applyUser(user: UserDto) {
        val sessionUser = user.toSessionUser()
        tokenStore.updateUser(sessionUser)
        sessionState.set(SessionState.LoggedIn(sessionUser))
    }

    /** Renueva la URL firmada de la foto y datos frescos al arrancar, sin bloquear. */
    private suspend fun refreshProfileQuietly() {
        val me = runCatching { apiCall(json) { api.me() } }.getOrNull() ?: return
        if (tokenStore.session.value == null) return
        applyUser(me.user)
    }

    private fun deviceName(): String =
        Build.MODEL?.trim()?.takeIf { it.isNotEmpty() } ?: "Android"
}
