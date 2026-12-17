package com.zolo.music.data

import com.zolo.music.data.api.UserDto
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

sealed interface SessionState {
    data object Loading : SessionState
    data object LoggedOut : SessionState
    data class LoggedIn(val user: SessionUser) : SessionState
}

data class SessionUser(
    val id: String,
    val username: String,
    val role: String,
    val totpEnabled: Boolean,
    val avatarUrl: String? = null,
)

fun UserDto.toSessionUser(): SessionUser = SessionUser(
    id = id,
    username = username,
    role = role,
    totpEnabled = totpEnabled,
    avatarUrl = avatarUrl,
)

@Singleton
class SessionStateHolder @Inject constructor() {
    private val _state = MutableStateFlow<SessionState>(SessionState.Loading)
    val state: StateFlow<SessionState> = _state.asStateFlow()

    fun set(value: SessionState) {
        _state.value = value
    }
}
