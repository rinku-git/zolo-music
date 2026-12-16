package com.zolo.music.ui.viewmodel

import androidx.lifecycle.ViewModel
import com.zolo.music.playback.PlaybackController
import com.zolo.music.playback.PlaybackUiState
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.flow.StateFlow

@HiltViewModel
class PlayerViewModel @Inject constructor(
    private val controller: PlaybackController,
) : ViewModel() {

    val state: StateFlow<PlaybackUiState> = controller.state

    fun toggle() = controller.toggle()
    fun toggleShuffle() = controller.setShuffleEnabled(!controller.state.value.shuffleEnabled)
    fun next() = controller.next()
    fun previous() = controller.previous()
    fun seekTo(positionMs: Long) = controller.seekTo(positionMs)
    fun playQueueItem(index: Int) = controller.playQueueItem(index)
    fun clearQueue() = controller.clearQueue()
    fun clearError() = controller.clearError()
}
