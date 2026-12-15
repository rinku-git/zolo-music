package com.zolo.music.ui.viewmodel

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.zolo.music.data.CatalogRepository
import com.zolo.music.data.api.ArtistDto
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.data.api.ReleaseDto
import com.zolo.music.data.userMessage
import com.zolo.music.playback.PlaybackController
import com.zolo.music.playback.PlaybackTrack
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class SearchUiState(
    val query: String = "",
    val artists: List<ArtistDto> = emptyList(),
    val releases: List<ReleaseDto> = emptyList(),
    val recordings: List<RecordingSummaryDto> = emptyList(),
    val loading: Boolean = false,
    val error: String? = null,
    val finished: Boolean = false,
) {
    val isEmpty: Boolean
        get() = artists.isEmpty() && releases.isEmpty() && recordings.isEmpty()
}

@HiltViewModel
class SearchViewModel @Inject constructor(
    private val repo: CatalogRepository,
    private val playback: PlaybackController,
) : ViewModel() {

    private data class Request(val query: String, val attempt: Int = 0)

    private val _state = MutableStateFlow(SearchUiState())
    val state = _state.asStateFlow()

    private val requests = MutableStateFlow(Request(""))

    init {
        viewModelScope.launch {
            requests.collectLatest { request ->
                val query = request.query.trim()
                if (query.isBlank()) {
                    _state.value = SearchUiState(query = request.query)
                    return@collectLatest
                }
                // Espera un poco entre pulsaciones; collectLatest cancela la espera anterior.
                delay(350)
                _state.update { it.copy(query = request.query, loading = true, error = null) }
                try {
                    val results = repo.search(query)
                    _state.value = SearchUiState(
                        query = request.query,
                        artists = results.artists,
                        releases = results.releases,
                        recordings = results.recordings,
                        loading = false,
                        finished = true,
                    )
                } catch (e: Exception) {
                    if (e is CancellationException) throw e
                    _state.update { it.copy(loading = false, error = e.userMessage()) }
                }
            }
        }
    }

    fun onQueryChange(value: String) {
        _state.update { it.copy(query = value) }
        requests.value = Request(value)
    }

    fun retry() {
        val current = requests.value
        if (current.query.isBlank()) return
        requests.value = current.copy(attempt = current.attempt + 1)
    }

    /** Reproduce desde [index] usando las pistas encontradas como cola. */
    fun playRecording(index: Int) {
        val recordings = _state.value.recordings
        val selected = recordings.getOrNull(index) ?: return
        val playable = recordings.filter { it.hasFile }
        val start = playable.indexOfFirst { it.id == selected.id }
        if (start < 0) return
        val tracks = playable.map { recording ->
            PlaybackTrack(
                recordingId = recording.id,
                title = recording.title,
                artist = recording.artists.joinToString(", ")
                    .takeIf { it.isNotBlank() },
            )
        }
        playback.playTracks(tracks, start)
    }
}
