package com.zolo.music.data

import android.os.Build
import com.zolo.music.data.api.LoginRequest
import com.zolo.music.data.api.RefreshRequest
import com.zolo.music.data.api.ZoloApi
import com.zolo.music.data.api.PingDto
import com.zolo.music.data.api.UserSessionDto
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.StateFlow
import kotlinx.serialization.json.Json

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

    private fun deviceName(): String =
        Build.MODEL?.trim()?.takeIf { it.isNotEmpty() } ?: "Android"
}
