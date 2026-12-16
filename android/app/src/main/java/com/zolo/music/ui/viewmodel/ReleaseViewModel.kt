package com.zolo.music.ui.viewmodel

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.zolo.music.data.CatalogRepository
import com.zolo.music.data.LibraryRepository
import com.zolo.music.data.api.ReleaseDetailDto
import com.zolo.music.data.api.ReleaseTrackDto
import com.zolo.music.data.userMessage
import com.zolo.music.playback.PlaybackController
import com.zolo.music.playback.PlaybackTrack
import com.zolo.music.ui.releaseTypeLabel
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
    /** Álbum guardado en la biblioteca del usuario. */
    val favorited: Boolean = false,
    /** Pistas marcadas como favoritas (grabaciones). */
    val favoriteIds: Set<String> = emptySet(),
    val message: String? = null,
)

@HiltViewModel
class ReleaseViewModel @Inject constructor(
    private val repo: CatalogRepository,
    private val library: LibraryRepository,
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
                _state.update {
                    it.copy(release = release, loading = false, favorited = release.favorited)
                }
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

    private fun releaseSource(release: ReleaseDetailDto): String =
        "${releaseTypeLabel(release.type)} · ${release.title}"

    fun play(index: Int) {
        val release = _state.value.release ?: return
        playback.playRelease(release, release.tracks, index, source = releaseSource(release))
    }

    fun playAll() {
        val release = _state.value.release ?: return
        val index = release.tracks.indexOfFirst { it.hasFile }
        if (index >= 0) {
            playback.playRelease(release, release.tracks, index, source = releaseSource(release))
        }
    }

    fun shuffle() {
        val release = _state.value.release ?: return
        playback.playReleaseShuffled(release, release.tracks, source = releaseSource(release))
    }

    fun enqueue() {
        val release = _state.value.release ?: return
        playback.enqueueRelease(release, release.tracks, source = releaseSource(release))
        _state.update { it.copy(message = "Edición agregada a la fila.") }
    }

    fun enqueueTrack(track: ReleaseTrackDto) {
        val release = _state.value.release ?: return
        if (!track.hasFile || track.recordingId.isBlank()) return
        playback.enqueueTracks(
            listOf(
                PlaybackTrack(
                    recordingId = track.recordingId,
                    title = track.title,
                    artist = track.artists.joinToString(", ")
                        .ifBlank { release.albumArtist?.name.orEmpty() },
                    artUrl = release.artUrl,
                    durationMs = track.durationMs?.toLong(),
                ),
            ),
            source = releaseSource(release),
        )
        _state.update { it.copy(message = "“${track.title}” agregada a la fila.") }
    }

    /** Guarda o quita el álbum de la biblioteca; revierte si el servidor falla. */
    fun toggleLibrary() {
        val releaseId = _state.value.release?.id ?: return
        val adding = !_state.value.favorited
        _state.update { it.copy(favorited = adding, message = null) }
        viewModelScope.launch {
            try {
                if (adding) {
                    library.addReleaseFavorite(releaseId)
                } else {
                    library.removeReleaseFavorite(releaseId)
                }
                _state.update {
                    it.copy(message = if (adding) "Guardado en tu biblioteca." else "Quitado de tu biblioteca.")
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(favorited = !adding, message = e.userMessage()) }
            }
        }
    }

    fun toggleTrackFavorite(recordingId: String) {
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
