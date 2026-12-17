package com.zolo.music.ui.viewmodel

import android.content.Context
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import coil3.SingletonImageLoader
import com.zolo.music.data.AuthRepository
import com.zolo.music.data.HistoryRepository
import com.zolo.music.data.OfflineRepository
import com.zolo.music.data.RecentRepository
import com.zolo.music.data.SettingsRepository
import com.zolo.music.data.api.UserSessionDto
import com.zolo.music.data.userMessage
import com.zolo.music.ui.CoverPalette
import dagger.hilt.android.lifecycle.HiltViewModel
import dagger.hilt.android.qualifiers.ApplicationContext
import java.io.File
import javax.inject.Inject
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

sealed interface ServerStatus {
    data object Idle : ServerStatus
    data object Checking : ServerStatus
    data class Online(val version: String) : ServerStatus
    data object Offline : ServerStatus
}

data class SettingsUiState(
    val sessions: List<UserSessionDto> = emptyList(),
    val sessionsLoading: Boolean = false,
    val sessionsError: String? = null,
    val sessionsBusy: Boolean = false,
    val cacheBytes: Long = 0L,
    val serverStatus: ServerStatus = ServerStatus.Idle,
    val notice: String? = null,
)

@HiltViewModel
class SettingsViewModel @Inject constructor(
    @ApplicationContext private val context: Context,
    private val auth: AuthRepository,
    private val settings: SettingsRepository,
    private val offline: OfflineRepository,
    private val recent: RecentRepository,
    private val history: HistoryRepository,
) : ViewModel() {

    private val _state = MutableStateFlow(SettingsUiState())
    val state: StateFlow<SettingsUiState> = _state.asStateFlow()

    val wifiOnlyDownloads: StateFlow<Boolean> = settings.wifiOnlyDownloads
    val downloads = offline.state
    val pendingPlays: StateFlow<Int> = history.pendingCount.stateIn(
        scope = viewModelScope,
        started = SharingStarted.WhileSubscribed(5_000),
        initialValue = 0,
    )

    init {
        refreshAll()
    }

    fun refreshAll() {
        refreshSessions()
        refreshCacheSize()
        checkServer()
    }

    fun refreshSessions() {
        if (_state.value.sessionsLoading) return
        _state.update { it.copy(sessionsLoading = true, sessionsError = null) }
        viewModelScope.launch {
            runCatching { auth.sessions() }
                .onSuccess { list ->
                    _state.update {
                        it.copy(sessions = list.sortedByDescending { s -> s.current }, sessionsLoading = false)
                    }
                }
                .onFailure { error ->
                    _state.update { it.copy(sessionsLoading = false, sessionsError = error.userMessage()) }
                }
        }
    }

    fun revokeSession(session: UserSessionDto) {
        if (_state.value.sessionsBusy) return
        _state.update { it.copy(sessionsBusy = true) }
        viewModelScope.launch {
            runCatching { auth.revokeSession(session.id) }
                .onSuccess { notice("Sesión cerrada en ${sessionLabel(session)}") }
                .onFailure { error -> notice(error.userMessage()) }
            _state.update { it.copy(sessionsBusy = false) }
            refreshSessions()
        }
    }

    fun revokeOtherSessions() {
        if (_state.value.sessionsBusy) return
        _state.update { it.copy(sessionsBusy = true) }
        viewModelScope.launch {
            runCatching { auth.revokeOtherSessions() }
                .onSuccess { count ->
                    notice(
                        if (count == 0) "No había otras sesiones activas"
                        else "$count ${if (count == 1) "sesión cerrada" else "sesiones cerradas"} en otros dispositivos",
                    )
                }
                .onFailure { error -> notice(error.userMessage()) }
            _state.update { it.copy(sessionsBusy = false) }
            refreshSessions()
        }
    }

    fun setWifiOnlyDownloads(enabled: Boolean) {
        viewModelScope.launch { settings.setWifiOnlyDownloads(enabled) }
    }

    fun clearDownloads() {
        offline.removeAll()
        notice("Descargas eliminadas")
    }

    fun clearImageCache() {
        viewModelScope.launch {
            withContext(Dispatchers.IO) {
                val loader = SingletonImageLoader.get(context)
                runCatching { loader.memoryCache?.clear() }
                runCatching { loader.diskCache?.clear() }
                CoverPalette.clearCache()
            }
            refreshCacheSize()
            notice("Caché de imágenes borrada")
        }
    }

    fun clearLocalHistory() {
        viewModelScope.launch {
            recent.clear()
            notice("Historial local borrado")
        }
    }

    fun retryPendingPlays() {
        viewModelScope.launch {
            history.flush()
            val left = history.pendingCount.first()
            notice(
                if (left == 0) "Escuchas pendientes enviadas"
                else "No se pudo enviar todo. Quedan $left pendientes.",
            )
        }
    }

    fun checkServer() {
        _state.update { it.copy(serverStatus = ServerStatus.Checking) }
        viewModelScope.launch {
            runCatching { auth.ping() }
                .onSuccess { ping ->
                    _state.update { it.copy(serverStatus = ServerStatus.Online(ping.version)) }
                }
                .onFailure {
                    _state.update { it.copy(serverStatus = ServerStatus.Offline) }
                }
        }
    }

    fun consumeNotice() {
        _state.update { it.copy(notice = null) }
    }

    private fun notice(message: String) {
        _state.update { it.copy(notice = message) }
    }

    private fun refreshCacheSize() {
        viewModelScope.launch {
            val bytes = withContext(Dispatchers.IO) { directorySize(context.cacheDir.resolve("image_cache")) }
            _state.update { it.copy(cacheBytes = bytes) }
        }
    }

    private fun directorySize(dir: File): Long {
        if (!dir.exists()) return 0L
        return dir.walkBottomUp().filter { it.isFile }.sumOf { it.length() }
    }
}

fun sessionLabel(session: UserSessionDto): String =
    session.deviceName?.takeIf { it.isNotBlank() } ?: platformLabel(session.platform)

fun platformLabel(platform: String?): String = when (platform?.lowercase()) {
    "android" -> "Android"
    "ios" -> "iOS"
    "web" -> "Web"
    "desktop" -> "Escritorio"
    null -> "Dispositivo desconocido"
    "" -> "Dispositivo desconocido"
    else -> platform!!
}
