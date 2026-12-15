package com.zolo.music.ui.viewmodel

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.zolo.music.data.CatalogRepository
import com.zolo.music.data.RecentRepository
import com.zolo.music.data.RecentTrack
import com.zolo.music.data.api.ReleaseDto
import com.zolo.music.data.userMessage
import com.zolo.music.playback.PlaybackController
import com.zolo.music.playback.PlaybackTrack
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class HomeUiState(
    val newest: List<ReleaseDto> = emptyList(),
    val loading: Boolean = false,
    val error: String? = null,
)

/** Inicio: historial local de reproducción y las ediciones dadas de alta más recientes. */
@HiltViewModel
class HomeViewModel @Inject constructor(
    private val catalog: CatalogRepository,
    private val playback: PlaybackController,
    recents: RecentRepository,
) : ViewModel() {

    private val _state = MutableStateFlow(HomeUiState())
    val state = _state.asStateFlow()

    val recentTracks = recents.tracks.stateIn(
        scope = viewModelScope,
        started = SharingStarted.WhileSubscribed(5_000),
        initialValue = null,
    )

    init {
        refresh()
    }

    fun refresh() {
        if (_state.value.loading) return
        viewModelScope.launch {
            _state.update { it.copy(loading = true, error = null) }
            try {
                val page = catalog.releases(after = null, sort = "newest", limit = 12)
                _state.value = HomeUiState(newest = page.releases, loading = false)
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(loading = false, error = e.userMessage()) }
            }
        }
    }

    /** Reproduce la pista tocada y deja el resto del historial en la cola, en orden. */
    fun playRecent(track: RecentTrack) {
        val list = recentTracks.value ?: return
        if (list.isEmpty()) return
        val index = list.indexOfFirst { it.id == track.id }.coerceAtLeast(0)
        playback.playTracks(
            tracks = list.map { recent ->
                PlaybackTrack(
                    recordingId = recent.id,
                    title = recent.title,
                    artist = recent.artist,
                    artUrl = recent.artUrl,
                )
            },
            startIndex = index,
        )
    }
}
