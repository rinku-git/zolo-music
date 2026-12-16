package com.zolo.music.ui.viewmodel

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.zolo.music.data.LibraryRepository
import com.zolo.music.data.api.PlaylistDto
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

data class LibraryUiState(
    val favorites: List<RecordingSummaryDto> = emptyList(),
    val favoritesLoading: Boolean = false,
    val favoritesLoaded: Boolean = false,
    val favoritesError: String? = null,
    val playlists: List<PlaylistDto> = emptyList(),
    val playlistsLoading: Boolean = false,
    val playlistsLoaded: Boolean = false,
    val playlistsError: String? = null,
    val creatingPlaylist: Boolean = false,
    val createdPlaylistId: String? = null,
)

/** Estado compartido por las pestañas de favoritos y listas de la biblioteca. */
@HiltViewModel
class LibraryViewModel @Inject constructor(
    private val repo: LibraryRepository,
    private val playback: PlaybackController,
) : ViewModel() {

    private val _state = MutableStateFlow(LibraryUiState())
    val state = _state.asStateFlow()

    fun loadFavorites(force: Boolean = false) {
        val current = _state.value
        if (!force && (current.favoritesLoading || current.favoritesLoaded)) return
        viewModelScope.launch {
            _state.update { it.copy(favoritesLoading = true, favoritesError = null) }
            try {
                val favorites = repo.favorites()
                _state.update {
                    it.copy(
                        favorites = favorites,
                        favoritesLoading = false,
                        favoritesLoaded = true,
                        favoritesError = null,
                    )
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update {
                    it.copy(favoritesLoading = false, favoritesError = e.userMessage())
                }
            }
        }
    }

    fun loadPlaylists(force: Boolean = false) {
        val current = _state.value
        if (!force && (current.playlistsLoading || current.playlistsLoaded)) return
        viewModelScope.launch {
            _state.update { it.copy(playlistsLoading = true, playlistsError = null) }
            try {
                val playlists = repo.playlists()
                _state.update {
                    it.copy(
                        playlists = playlists,
                        playlistsLoading = false,
                        playlistsLoaded = true,
                        playlistsError = null,
                    )
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update {
                    it.copy(playlistsLoading = false, playlistsError = e.userMessage())
                }
            }
        }
    }

    /** Quita el favorito de inmediato y lo restaura si la llamada falla. */
    fun removeFavorite(recording: RecordingSummaryDto) {
        val before = _state.value.favorites
        _state.update { it.copy(favorites = it.favorites.filterNot { f -> f.id == recording.id }) }
        viewModelScope.launch {
            try {
                repo.removeFavorite(recording.id)
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update {
                    it.copy(favorites = before, favoritesError = e.userMessage())
                }
            }
        }
    }

    fun playFavorite(index: Int) {
        val favorites = _state.value.favorites
        val selected = favorites.getOrNull(index) ?: return
        val playable = favorites.filter { it.hasFile }
        val start = playable.indexOfFirst { it.id == selected.id }
        if (start < 0) return
        playback.playTracks(playable.toPlaybackTracks(), start, source = "Favoritos")
    }

    fun createPlaylist(title: String) {
        val clean = title.trim()
        if (clean.isEmpty() || _state.value.creatingPlaylist) return
        viewModelScope.launch {
            _state.update { it.copy(creatingPlaylist = true, playlistsError = null) }
            try {
                val created = repo.createPlaylist(clean)
                _state.update {
                    it.copy(
                        creatingPlaylist = false,
                        createdPlaylistId = created.id,
                        playlists = listOf(created) + it.playlists,
                    )
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update {
                    it.copy(creatingPlaylist = false, playlistsError = e.userMessage())
                }
            }
        }
    }

    fun consumeCreatedPlaylist() {
        _state.update { it.copy(createdPlaylistId = null) }
    }
}

fun List<RecordingSummaryDto>.toPlaybackTracks(): List<PlaybackTrack> = map { recording ->
    PlaybackTrack(
        recordingId = recording.id,
        title = recording.title,
        artist = recording.artists.joinToString(", ").takeIf { it.isNotBlank() },
        artUrl = recording.artUrl,
        durationMs = recording.durationMs?.toLong(),
    )
}
