package com.zolo.music.ui.viewmodel

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.zolo.music.data.LibraryRepository
import com.zolo.music.playback.PlaybackController
import com.zolo.music.playback.PlaybackUiState
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

@HiltViewModel
class PlayerViewModel @Inject constructor(
    private val controller: PlaybackController,
    private val library: LibraryRepository,
) : ViewModel() {

    val state: StateFlow<PlaybackUiState> = controller.state

    private val _favoriteIds = MutableStateFlow<Set<String>>(emptySet())
    val favoriteIds: StateFlow<Set<String>> = _favoriteIds.asStateFlow()

    init {
        viewModelScope.launch {
            try {
                val favorites = library.favorites()
                _favoriteIds.value = favorites.map { it.id }.toSet()
            } catch (e: Exception) {
                if (e is CancellationException) throw e
            }
        }
    }

    fun toggle() = controller.toggle()
    fun toggleShuffle() = controller.setShuffleEnabled(!controller.state.value.shuffleEnabled)
    fun toggleRepeat() = controller.cycleRepeatMode()
    fun next() = controller.next()
    fun previous() = controller.previous()
    fun seekTo(positionMs: Long) = controller.seekTo(positionMs)
    fun playQueueItem(index: Int) = controller.playQueueItem(index)
    fun removeQueueItem(windowIndex: Int) = controller.removeQueueItem(windowIndex)
    fun clearQueue() = controller.clearQueue()
    fun clearError() = controller.clearError()

    fun toggleFavorite(recordingId: String) {
        if (recordingId.isBlank()) return
        val adding = recordingId !in _favoriteIds.value
        _favoriteIds.update { if (adding) it + recordingId else it - recordingId }
        viewModelScope.launch {
            try {
                if (adding) {
                    library.addFavorite(recordingId)
                } else {
                    library.removeFavorite(recordingId)
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _favoriteIds.update {
                    if (adding) it - recordingId else it + recordingId
                }
            }
        }
    }
}
