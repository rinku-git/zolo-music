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

/**
 * Hoja para agregar pistas a una lista. Modo individual (`recording != null`) muestra el
 * favorito de la pista; modo lote (por ejemplo una edición completa) solo listas.
 */
data class PlaylistPickerState(
    val recording: RecordingSummaryDto? = null,
    val title: String = "",
    val subtitle: String = "",
    val recordingIds: List<String> = emptyList(),
    val playlists: List<PlaylistDto> = emptyList(),
    val favoriteIds: Set<String> = emptySet(),
    val loading: Boolean = false,
    val working: Boolean = false,
    val error: String? = null,
    val message: String? = null,
) {
    val isOpen: Boolean
        get() = recordingIds.isNotEmpty()

    val isFavorite: Boolean
        get() {
            val id = recording?.id ?: return false
            return id in favoriteIds
        }
}

@HiltViewModel
class PlaylistPickerViewModel @Inject constructor(
    private val repo: LibraryRepository,
) : ViewModel() {

    private val _state = MutableStateFlow(PlaylistPickerState())
    val state = _state.asStateFlow()

    /** Abre la hoja para una sola pista, con favorito. */
    fun open(recording: RecordingSummaryDto) {
        openWith(
            PlaylistPickerState(
                recording = recording,
                title = recording.title,
                subtitle = recording.artists.joinToString(", "),
                recordingIds = listOf(recording.id),
            ),
        )
    }

    /** Abre la hoja para varias pistas, por ejemplo todas las de una edición. */
    fun openBulk(title: String, subtitle: String, recordingIds: List<String>) {
        if (recordingIds.isEmpty()) return
        openWith(
            PlaylistPickerState(
                title = title,
                subtitle = subtitle,
                recordingIds = recordingIds,
            ),
        )
    }

    private fun openWith(initial: PlaylistPickerState) {
        _state.value = initial.copy(loading = true)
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
        val ids = _state.value.recordingIds
        if (ids.isEmpty() || _state.value.working) return
        _state.update { it.copy(working = true, error = null, message = null) }
        viewModelScope.launch {
            try {
                ids.forEach { repo.addPlaylistItem(playlist.id, it) }
                _state.update {
                    it.copy(
                        working = false,
                        message = addedMessage(ids.size, playlist.title),
                        playlists = it.playlists.map { row ->
                            if (row.id == playlist.id) {
                                row.copy(itemCount = row.itemCount + ids.size)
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

    /** Crea una lista y agrega las pistas en una sola acción. */
    fun createPlaylistAndAdd(title: String) {
        val ids = _state.value.recordingIds
        val clean = title.trim()
        if (clean.isEmpty() || ids.isEmpty() || _state.value.working) return
        _state.update { it.copy(working = true, error = null, message = null) }
        viewModelScope.launch {
            try {
                val created = repo.createPlaylist(clean)
                ids.forEach { repo.addPlaylistItem(created.id, it) }
                _state.update {
                    it.copy(
                        working = false,
                        message = addedMessage(ids.size, created.title),
                        playlists = listOf(created.copy(itemCount = ids.size)) + it.playlists,
                    )
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(working = false, error = e.userMessage()) }
            }
        }
    }

    private fun addedMessage(count: Int, playlistTitle: String): String =
        if (count == 1) {
            "Agregado a “$playlistTitle”."
        } else {
            "$count pistas agregadas a “$playlistTitle”."
        }
}
