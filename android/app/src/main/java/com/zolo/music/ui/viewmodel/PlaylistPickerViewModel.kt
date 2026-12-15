package com.zolo.music.ui.viewmodel

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.zolo.music.data.LibraryRepository
import com.zolo.music.data.api.PlaylistDto
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.data.userMessage
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class PlaylistPickerState(
    val recording: RecordingSummaryDto? = null,
    val playlists: List<PlaylistDto> = emptyList(),
    val favoriteIds: Set<String> = emptySet(),
    val loading: Boolean = false,
    val working: Boolean = false,
    val error: String? = null,
    val message: String? = null,
) {
    val isFavorite: Boolean
        get() {
            val id = recording?.id ?: return false
            return id in favoriteIds
        }
}

/** Diálogo para marcar un favorito o agregar una pista a una lista. */
@HiltViewModel
class PlaylistPickerViewModel @Inject constructor(
    private val repo: LibraryRepository,
) : ViewModel() {

    private val _state = MutableStateFlow(PlaylistPickerState())
    val state = _state.asStateFlow()

    fun open(recording: RecordingSummaryDto) {
        _state.value = PlaylistPickerState(recording = recording, loading = true)
        viewModelScope.launch {
            try {
                val playlists = repo.playlists()
                val favorites = repo.favorites()
                _state.update {
                    it.copy(
                        playlists = playlists,
                        favoriteIds = favorites.map { fav -> fav.id }.toSet(),
                        loading = false,
                    )
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(loading = false, error = e.userMessage()) }
            }
        }
    }

    fun dismiss() {
        _state.value = PlaylistPickerState()
    }

    fun toggleFavorite() {
        val recording = _state.value.recording ?: return
        if (_state.value.working) return
        val adding = !_state.value.isFavorite
        _state.update {
            it.copy(
                working = true,
                error = null,
                message = null,
                favoriteIds = if (adding) it.favoriteIds + recording.id
                else it.favoriteIds - recording.id,
            )
        }
        viewModelScope.launch {
            try {
                if (adding) {
                    repo.addFavorite(recording.id)
                } else {
                    repo.removeFavorite(recording.id)
                }
                _state.update {
                    it.copy(
                        working = false,
                        message = if (adding) "Agregado a favoritos." else "Quitado de favoritos.",
                    )
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update {
                    it.copy(
                        working = false,
                        error = e.userMessage(),
                        favoriteIds = if (adding) it.favoriteIds - recording.id
                        else it.favoriteIds + recording.id,
                    )
                }
            }
        }
    }

    fun addToPlaylist(playlist: PlaylistDto) {
        val recording = _state.value.recording ?: return
        if (_state.value.working) return
        _state.update { it.copy(working = true, error = null, message = null) }
        viewModelScope.launch {
            try {
                repo.addPlaylistItem(playlist.id, recording.id)
                _state.update {
                    it.copy(
                        working = false,
                        message = "Agregado a “${playlist.title}”.",
                        playlists = it.playlists.map { row ->
                            if (row.id == playlist.id) {
                                row.copy(itemCount = row.itemCount + 1)
                            } else {
                                row
                            }
                        },
                    )
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(working = false, error = e.userMessage()) }
            }
        }
    }

    /** Crea una lista y agrega la pista actual en una sola acción. */
    fun createPlaylistAndAdd(title: String) {
        val recording = _state.value.recording ?: return
        val clean = title.trim()
        if (clean.isEmpty() || _state.value.working) return
        _state.update { it.copy(working = true, error = null, message = null) }
        viewModelScope.launch {
            try {
                val created = repo.createPlaylist(clean)
                repo.addPlaylistItem(created.id, recording.id)
                _state.update {
                    it.copy(
                        working = false,
                        message = "Agregado a “${created.title}”.",
                        playlists = listOf(created.copy(itemCount = 1)) + it.playlists,
                    )
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(working = false, error = e.userMessage()) }
            }
        }
    }
}
