package com.zolo.music.ui.viewmodel

import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.zolo.music.data.CatalogRepository
import com.zolo.music.data.LibraryRepository
import com.zolo.music.data.api.ArtistDetailDto
import com.zolo.music.data.api.ArtistPopularTrackDto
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

data class ArtistUiState(
    val artist: ArtistDetailDto? = null,
    val popular: List<ArtistPopularTrackDto> = emptyList(),
    val loading: Boolean = false,
    val error: String? = null,
    /** Artista seguido por el usuario (aparece en Biblioteca). */
    val following: Boolean = false,
    /** Pistas marcadas como favoritas (grabaciones). */
    val favoriteIds: Set<String> = emptySet(),
    /** Filtro de la discografía: null = todo, o tipo de lanzamiento. */
    val selectedType: String? = null,
    val message: String? = null,
)

@HiltViewModel
class ArtistViewModel @Inject constructor(
    private val repo: CatalogRepository,
    private val library: LibraryRepository,
    private val playback: PlaybackController,
    savedStateHandle: SavedStateHandle,
) : ViewModel() {

    private val artistId: String = checkNotNull(savedStateHandle.get<String>("artistId"))
    private val _state = MutableStateFlow(ArtistUiState())
    val state = _state.asStateFlow()

    init {
        load()
    }

    fun load() {
        if (_state.value.loading) return
        viewModelScope.launch {
            _state.update { it.copy(loading = true, error = null) }
            try {
                val artist = repo.artist(artistId)
                // Populares es opcional: si falla, la ficha del artista sigue funcionando.
                val popular = try {
                    repo.artistPopular(artistId)
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Exception) {
                    emptyList()
                }
                _state.update {
                    it.copy(
                        artist = artist,
                        popular = popular,
                        following = artist.following,
                        loading = false,
                    )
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

    fun selectType(type: String?) {
        _state.update { it.copy(selectedType = type) }
    }

    private fun playbackTracks(): List<PlaybackTrack> {
        val artist = _state.value.artist ?: return emptyList()
        return _state.value.popular
            .filter { it.hasFile && it.recordingId.isNotBlank() }
            .map { track ->
                PlaybackTrack(
                    recordingId = track.recordingId,
                    title = track.title,
                    artist = track.artists.joinToString(", ").ifBlank { artist.name },
                    artUrl = track.artUrl ?: artist.artUrl,
                    durationMs = track.durationMs?.toLong(),
                )
            }
    }

    private fun sourceLabel(): String? =
        _state.value.artist?.let { "Artista · ${it.name}" }

    /** Reproduce desde una pista de Populares, reemplazando la cola actual. */
    fun play(index: Int) {
        val playable = playbackTracks()
        if (playable.isEmpty()) return
        playback.playTracks(
            playable,
            index.coerceIn(0, playable.lastIndex),
            source = sourceLabel(),
        )
    }

    fun playAll() {
        val playable = playbackTracks()
        if (playable.isEmpty()) return
        playback.playTracks(playable, 0, source = sourceLabel())
    }

    fun shuffle() {
        val playable = playbackTracks()
        if (playable.isEmpty()) return
        playback.playTracks(
            playable,
            playable.indices.random(),
            shuffle = true,
            source = sourceLabel(),
        )
    }

    fun enqueueAll() {
        val playable = playbackTracks()
        if (playable.isEmpty()) {
            _state.update { it.copy(message = "Este artista no tiene pistas disponibles.") }
            return
        }
        playback.enqueueTracks(playable, source = sourceLabel())
        _state.update { it.copy(message = "Pistas del artista agregadas a la fila.") }
    }

    fun enqueueTrack(track: ArtistPopularTrackDto) {
        val artist = _state.value.artist ?: return
        if (!track.hasFile || track.recordingId.isBlank()) return
        playback.enqueueTracks(
            listOf(
                PlaybackTrack(
                    recordingId = track.recordingId,
                    title = track.title,
                    artist = track.artists.joinToString(", ").ifBlank { artist.name },
                    artUrl = track.artUrl ?: artist.artUrl,
                    durationMs = track.durationMs?.toLong(),
                ),
            ),
            source = sourceLabel(),
        )
        _state.update { it.copy(message = "“${track.title}” agregada a la fila.") }
    }

    fun toggleFollow() {
        val artist = _state.value.artist ?: return
        val following = !_state.value.following
        _state.update { it.copy(following = following, message = null) }
        viewModelScope.launch {
            try {
                if (following) {
                    library.followArtist(artist.id)
                } else {
                    library.unfollowArtist(artist.id)
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update {
                    it.copy(
                        following = !following,
                        message = if (following) {
                            "No se pudo seguir al artista."
                        } else {
                            "No se pudo dejar de seguir al artista."
                        },
                    )
                }
            }
        }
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
