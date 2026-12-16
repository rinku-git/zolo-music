package com.zolo.music.ui.viewmodel

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.zolo.music.data.CatalogRepository
import com.zolo.music.data.LibraryRepository
import com.zolo.music.data.api.ExploreCollectionDto
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.data.userMessage
import com.zolo.music.playback.PlaybackController
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class CollectionUiState(
    val collection: ExploreCollectionDto? = null,
    val loading: Boolean = false,
    val error: String? = null,
    val favoriteIds: Set<String> = emptySet(),
    val message: String? = null,
)

@HiltViewModel
class CollectionViewModel @Inject constructor(
    private val repo: CatalogRepository,
    private val library: LibraryRepository,
    private val playback: PlaybackController,
    savedStateHandle: SavedStateHandle,
) : ViewModel() {

    private val kind: String = savedStateHandle.get<String>("kind") ?: "genre"
    private val id: String = checkNotNull(savedStateHandle.get<String>("id"))
    private val _state = MutableStateFlow(CollectionUiState())
    val state = _state.asStateFlow()

    init {
        load()
    }

    fun load() {
        if (_state.value.loading) return
        viewModelScope.launch {
            _state.update { it.copy(loading = true, error = null) }
            try {
                val collection = if (kind == "mood") repo.mood(id) else repo.genre(id)
                _state.update { it.copy(collection = collection, loading = false) }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(loading = false, error = e.userMessage()) }
                return@launch
            }
            try {
                val favorites = library.favorites()
                _state.update { it.copy(favoriteIds = favorites.map { fav -> fav.id }.toSet()) }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
            }
        }
    }

    private fun playable(): List<RecordingSummaryDto> =
        _state.value.collection?.recordings.orEmpty().filter { it.hasFile && it.id.isNotBlank() }

    private fun sourceLabel(): String? {
        val collection = _state.value.collection ?: return null
        val kindLabel = if (collection.kind == "mood") "Estado de ánimo" else "Género"
        return "$kindLabel · ${collection.title}"
    }

    fun play(index: Int) {
        val recordings = _state.value.collection?.recordings.orEmpty()
        val selected = recordings.getOrNull(index) ?: return
        val tracks = playable()
        val start = tracks.indexOfFirst { it.id == selected.id }
        if (start < 0) return
        playback.playTracks(tracks.map { it.toPlaybackTrack() }, start, source = sourceLabel())
    }

    fun playAll() {
        val tracks = playable()
        if (tracks.isEmpty()) return
        playback.playTracks(tracks.map { it.toPlaybackTrack() }, 0, source = sourceLabel())
    }

    fun shuffle() {
        val tracks = playable()
        if (tracks.isEmpty()) return
        playback.playTracks(
            tracks.map { it.toPlaybackTrack() },
            tracks.indices.random(),
            shuffle = true,
            source = sourceLabel(),
        )
    }

    fun enqueueTrack(recording: RecordingSummaryDto) {
        if (!recording.hasFile || recording.id.isBlank()) return
        playback.enqueueTracks(listOf(recording.toPlaybackTrack()), source = sourceLabel())
        _state.update { it.copy(message = "“${recording.title}” agregada a la fila.") }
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

    fun clearMessage() {
        _state.update { it.copy(message = null) }
    }
}
