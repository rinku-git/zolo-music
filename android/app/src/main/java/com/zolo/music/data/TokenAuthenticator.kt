package com.zolo.music.data

import android.os.Build
import com.zolo.music.BuildConfig
import com.zolo.music.data.api.RefreshRequest
import com.zolo.music.data.api.TokenResponse
import java.util.concurrent.TimeUnit
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import okhttp3.Authenticator
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.Route
import retrofit2.Call
import retrofit2.Retrofit
import com.jakewharton.retrofit2.converter.kotlinx.serialization.asConverterFactory
import retrofit2.http.Body
import retrofit2.http.POST

internal interface RefreshApi {
    @POST("v1/auth/refresh")
    fun refresh(@Body body: RefreshRequest): Call<TokenResponse>
}

@Singleton
class TokenAuthenticator @Inject constructor(
    private val tokenStore: TokenStore,
    private val sessionState: SessionStateHolder,
    private val json: Json,
) : Authenticator {

    private val refreshApi: RefreshApi by lazy {
        val client = OkHttpClient.Builder()
            .connectTimeout(15, TimeUnit.SECONDS)
            .readTimeout(75, TimeUnit.SECONDS)
            .callTimeout(120, TimeUnit.SECONDS)
            .build()
        Retrofit.Builder()
            .baseUrl(BuildConfig.API_BASE_URL)
            .client(client)
            .addConverterFactory(json.asConverterFactory("application/json".toMediaType()))
            .build()
            .create(RefreshApi::class.java)
    }

    override fun authenticate(route: Route?, response: Response): Request? {
        val path = response.request.url.encodedPath
        if (path.startsWith("/v1/auth/") || response.priorResponse != null) {
            return null
        }

        val requestToken = response.request.header("Authorization")?.removePrefix("Bearer ")
        synchronized(this) {
            val current = tokenStore.accessToken
            if (!current.isNullOrBlank() && current != requestToken) {
                return response.request.newBuilder()
                    .header("Authorization", "Bearer $current")
                    .build()
            }

            val refreshToken = tokenStore.refreshToken
            if (refreshToken.isNullOrBlank()) {
                expire()
                return null
            }

            val refreshed = runCatching {
                refreshApi.refresh(
                    RefreshRequest(
                        refreshToken = refreshToken,
                        deviceName = deviceName(),
                        platform = "android",
                    ),
                ).execute()
            }.getOrNull()

            val body = refreshed?.takeIf { it.isSuccessful }?.body()
            if (body == null) {
                expire()
                return null
            }

            runBlocking { tokenStore.save(body) }
            sessionState.set(SessionState.LoggedIn(body.user.toSessionUser()))
            return response.request.newBuilder()
                .header("Authorization", "Bearer ${body.accessToken}")
                .build()
        }
    }

    private fun expire() {
        runBlocking { tokenStore.clear() }
        sessionState.set(SessionState.LoggedOut)
    }

    private fun deviceName(): String =
        Build.MODEL?.trim()?.takeIf { it.isNotEmpty() } ?: "Android"
}
