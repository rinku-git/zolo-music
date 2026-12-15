package com.zolo.music.ui.viewmodel

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.zolo.music.data.CatalogRepository
import com.zolo.music.data.api.ReleaseDetailDto
import com.zolo.music.data.userMessage
import com.zolo.music.playback.PlaybackController
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class ReleaseUiState(
    val release: ReleaseDetailDto? = null,
    val loading: Boolean = false,
    val error: String? = null,
)

@HiltViewModel
class ReleaseViewModel @Inject constructor(
    private val repo: CatalogRepository,
    private val playback: PlaybackController,
    savedStateHandle: SavedStateHandle,
) : ViewModel() {

    private val releaseId: String = checkNotNull(savedStateHandle.get<String>("releaseId"))
    private val _state = MutableStateFlow(ReleaseUiState())
    val state = _state.asStateFlow()

    init {
        load()
    }

    fun load() {
        if (_state.value.loading) return
        viewModelScope.launch {
            _state.update { it.copy(loading = true, error = null) }
            try {
                val release = repo.release(releaseId)
                _state.value = ReleaseUiState(release = release, loading = false)
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(loading = false, error = e.userMessage()) }
            }
        }
    }

    fun play(index: Int) {
        val release = _state.value.release ?: return
        playback.playRelease(release, release.tracks, index)
    }

    fun playAll() {
        val release = _state.value.release ?: return
        val index = release.tracks.indexOfFirst { it.hasFile }
        if (index >= 0) {
            playback.playRelease(release, release.tracks, index)
        }
    }
}
