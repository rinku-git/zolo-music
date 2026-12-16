package com.zolo.music.ui.viewmodel

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.zolo.music.data.CatalogRepository
import com.zolo.music.data.LibraryRepository
import com.zolo.music.data.api.ArtistDto
import com.zolo.music.data.api.GenreCardDto
import com.zolo.music.data.api.MoodDto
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

enum class SearchFilter(val label: String) {
    ALL("Todo"),
    ARTISTS("Artistas"),
    RELEASES("Álbumes"),
    RECORDINGS("Pistas"),
}

data class SearchUiState(
    val query: String = "",
    val filter: SearchFilter = SearchFilter.ALL,
    val artists: List<ArtistDto> = emptyList(),
    val releases: List<ReleaseDto> = emptyList(),
    val recordings: List<RecordingSummaryDto> = emptyList(),
    val loading: Boolean = false,
    val error: String? = null,
    val finished: Boolean = false,
    // Explorar
    val genres: List<GenreCardDto> = emptyList(),
    val moods: List<MoodDto> = emptyList(),
    val exploreLoading: Boolean = true,
    val exploreError: String? = null,
    // Acciones sobre pistas
    val favoriteIds: Set<String> = emptySet(),
    val message: String? = null,
) {
    val isEmpty: Boolean
        get() = artists.isEmpty() && releases.isEmpty() && recordings.isEmpty()
}

@HiltViewModel
class SearchViewModel @Inject constructor(
    private val repo: CatalogRepository,
    private val library: LibraryRepository,
    private val playback: PlaybackController,
) : ViewModel() {

    private data class Request(val query: String, val attempt: Int = 0)

    private val _state = MutableStateFlow(SearchUiState())
    val state = _state.asStateFlow()

    private val requests = MutableStateFlow(Request(""))

    init {
        loadExplore()
        loadFavorites()
        viewModelScope.launch {
            requests.collectLatest { request ->
                val query = request.query.trim()
                if (query.isBlank()) {
                    _state.update {
                        it.copy(
                            artists = emptyList(),
                            releases = emptyList(),
                            recordings = emptyList(),
                            loading = false,
                            error = null,
                            finished = false,
                        )
                    }
                    return@collectLatest
                }
                // Espera un poco entre pulsaciones; collectLatest cancela la espera anterior.
                delay(350)
                _state.update { it.copy(query = request.query, loading = true, error = null) }
                try {
                    val results = repo.search(query)
                    _state.update {
                        it.copy(
                            query = request.query,
                            artists = results.artists,
                            releases = results.releases,
                            recordings = results.recordings,
                            loading = false,
                            finished = true,
                            error = null,
                        )
                    }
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

    fun onFilterChange(filter: SearchFilter) {
        _state.update { it.copy(filter = filter) }
    }

    fun retry() {
        val current = requests.value
        if (current.query.isBlank()) return
        requests.value = current.copy(attempt = current.attempt + 1)
    }

    fun loadExplore() {
        viewModelScope.launch {
            _state.update { it.copy(exploreLoading = true, exploreError = null) }
            try {
                val genres = repo.genres()
                val moods = repo.moods()
                _state.update {
                    it.copy(
                        genres = genres,
                        moods = moods,
                        exploreLoading = false,
                        exploreError = null,
                    )
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update {
                    it.copy(exploreLoading = false, exploreError = e.userMessage())
                }
            }
        }
    }

    private fun loadFavorites() {
        viewModelScope.launch {
            try {
                val favorites = library.favorites()
                _state.update { it.copy(favoriteIds = favorites.map { fav -> fav.id }.toSet()) }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
            }
        }
    }

    /** Reproduce desde [index] usando las pistas encontradas como cola. */
    fun playRecording(index: Int) {
        val recordings = _state.value.recordings
        val selected = recordings.getOrNull(index) ?: return
        val playable = recordings.filter { it.hasFile && it.id.isNotBlank() }
        val start = playable.indexOfFirst { it.id == selected.id }
        if (start < 0) return
        playback.playTracks(
            playable.map { it.toPlaybackTrack() },
            start,
            source = SEARCH_SOURCE,
        )
    }

    fun toggleTrackFavorite(recordingId: String) {
        if (recordingId.isBlank()) return
        val adding = recordingId !in _state.value.favoriteIds
        _state.update {
            it.copy(
                favoriteIds = if (adding) it.favoriteIds + recordingId else it.favoriteIds - recordingId,
                message = null,
            )
        }
        viewModelScope.launch {
            try {
                if (adding) {
                    library.addFavorite(recordingId)
                } else {
                    library.removeFavorite(recordingId)
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update {
                    it.copy(
                        favoriteIds = if (adding) it.favoriteIds - recordingId else it.favoriteIds + recordingId,
                        message = e.userMessage(),
                    )
                }
            }
        }
    }

    fun enqueueTrack(recording: RecordingSummaryDto) {
        if (!recording.hasFile || recording.id.isBlank()) return
        playback.enqueueTracks(listOf(recording.toPlaybackTrack()), source = SEARCH_SOURCE)
        _state.update { it.copy(message = "“${recording.title}” agregada a la fila.") }
    }

    fun clearMessage() {
        _state.update { it.copy(message = null) }
    }

    private companion object {
        const val SEARCH_SOURCE = "Resultados de búsqueda"
    }
}

fun RecordingSummaryDto.toPlaybackTrack(): PlaybackTrack =
    PlaybackTrack(
        recordingId = id,
        title = title,
        artist = artists.joinToString(", ").takeIf { it.isNotBlank() },
        artUrl = artUrl,
        durationMs = durationMs?.toLong(),
    )
