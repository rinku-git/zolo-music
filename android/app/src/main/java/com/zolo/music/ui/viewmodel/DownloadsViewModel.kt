package com.zolo.music.ui.viewmodel

import androidx.lifecycle.ViewModel
import com.zolo.music.data.DownloadItemUi
import com.zolo.music.data.DownloadTrack
import com.zolo.music.data.OfflineRepository
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.data.toDownloadTrack
import com.zolo.music.playback.PlaybackController
import com.zolo.music.playback.PlaybackTrack
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject

/** Pestaña Descargas y botones de descarga repartidos por la app. */
@HiltViewModel
class DownloadsViewModel @Inject constructor(
    private val offline: OfflineRepository,
    private val playback: PlaybackController,
) : ViewModel() {

    val state = offline.state

    init {
        offline.resumePending()
    }

    fun refresh() = offline.refresh()

    fun download(recording: RecordingSummaryDto) = offline.enqueue(recording.toDownloadTrack())

    fun download(track: DownloadTrack) = offline.enqueue(track)

    fun remove(recordingId: String) = offline.remove(recordingId)

    fun retry(item: DownloadItemUi) = offline.enqueue(item.toDownloadTrack())

    fun pause() = offline.pause()

    fun resume() = offline.resume()

    fun removeAll() = offline.removeAll()

    fun play(item: DownloadItemUi) {
        val completed = state.value.completed
        val start = completed.indexOfFirst { it.recordingId == item.recordingId }
        if (start < 0) return
        playback.playTracks(completed.toPlaybackTracks(), start, source = "Descargas")
    }

    fun playAll() {
        val completed = state.value.completed
        if (completed.isEmpty()) return
        playback.playTracks(completed.toPlaybackTracks(), 0, source = "Descargas")
    }
}

private fun DownloadItemUi.toDownloadTrack(): DownloadTrack = DownloadTrack(
    recordingId = recordingId,
    title = title,
    artist = artist,
    artUrl = artUrl,
    durationMs = durationMs,
)

private fun List<DownloadItemUi>.toPlaybackTracks(): List<PlaybackTrack> = map { item ->
    PlaybackTrack(
        recordingId = item.recordingId,
        title = item.title,
        artist = item.artist,
        artUrl = item.artUrl,
        durationMs = item.durationMs,
    )
}
