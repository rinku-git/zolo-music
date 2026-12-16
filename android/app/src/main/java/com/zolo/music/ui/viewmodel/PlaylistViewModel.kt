package com.zolo.music.ui.viewmodel

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.zolo.music.data.LibraryRepository
import com.zolo.music.data.api.PlaylistItemDto
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.data.userMessage
import com.zolo.music.playback.PlaybackController
import com.zolo.music.playback.PlaybackTrack
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** Fila de una lista con el id del elemento y los datos de su grabación. */
data class PlaylistItemUi(
    val id: String,
    val recording: RecordingSummaryDto,
)

data class PlaylistUiState(
    val title: String = "",
    val description: String = "",
    val items: List<PlaylistItemUi> = emptyList(),
    val loading: Boolean = false,
    val error: String? = null,
    val removing: Set<String> = emptySet(),
    val renaming: Boolean = false,
    val deleted: Boolean = false,
)

@HiltViewModel
class PlaylistViewModel @Inject constructor(
    private val repo: LibraryRepository,
    private val playback: PlaybackController,
    savedStateHandle: SavedStateHandle,
) : ViewModel() {

    private val playlistId: String = checkNotNull(savedStateHandle.get<String>("playlistId"))
    private val _state = MutableStateFlow(PlaylistUiState())
    val state = _state.asStateFlow()

    init {
        load()
    }

    fun load() {
        if (_state.value.loading) return
        viewModelScope.launch {
            _state.update { it.copy(loading = true, error = null) }
            try {
                val detail = repo.playlist(playlistId)
                _state.update {
                    it.copy(
                        title = detail.title,
                        description = detail.description,
                        items = detail.items.map { item -> item.toUi() },
                        loading = false,
                        error = null,
                    )
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(loading = false, error = e.userMessage()) }
            }
        }
    }

    fun play(index: Int) {
        val items = _state.value.items
        val selected = items.getOrNull(index) ?: return
        val playable = items.filter { it.recording.hasFile }
        val start = playable.indexOfFirst { it.id == selected.id }
        if (start < 0) return
        val tracks = playable.map { item ->
            PlaybackTrack(
                recordingId = item.recording.id,
                title = item.recording.title,
                artist = item.recording.artists.joinToString(", ").takeIf { it.isNotBlank() },
                artUrl = item.recording.artUrl,
                durationMs = item.recording.durationMs?.toLong(),
            )
        }
        val title = _state.value.title.takeIf { it.isNotBlank() }
        playback.playTracks(tracks, start, source = title?.let { "Lista · $it" } ?: "Lista")
    }

    fun playAll() {
        if (_state.value.items.none { it.recording.hasFile }) return
        play(0)
    }

    fun removeItem(item: PlaylistItemUi) {
        if (item.id in _state.value.removing) return
        _state.update {
            it.copy(
                items = it.items.filterNot { row -> row.id == item.id },
                removing = it.removing + item.id,
            )
        }
        viewModelScope.launch {
            try {
                repo.removePlaylistItem(playlistId, item.id)
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(error = e.userMessage()) }
                load()
            } finally {
                _state.update { it.copy(removing = it.removing - item.id) }
            }
        }
    }

    fun rename(title: String) {
        val clean = title.trim()
        if (clean.isEmpty() || _state.value.renaming) return
        viewModelScope.launch {
            _state.update { it.copy(renaming = true, error = null) }
            try {
                val updated = repo.renamePlaylist(playlistId, clean)
                _state.update { it.copy(title = updated.title, renaming = false) }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(renaming = false, error = e.userMessage()) }
            }
        }
    }

    fun delete() {
        if (_state.value.deleted) return
        viewModelScope.launch {
            try {
                repo.deletePlaylist(playlistId)
                _state.update { it.copy(deleted = true) }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(error = e.userMessage()) }
            }
        }
    }
}

fun PlaylistItemDto.toUi(): PlaylistItemUi = PlaylistItemUi(
    id = id,
    recording = RecordingSummaryDto(
        id = recordingId,
        title = title,
        artists = artists,
        durationMs = durationMs,
        hasFile = hasFile,
        artUrl = artUrl,
    ),
)
