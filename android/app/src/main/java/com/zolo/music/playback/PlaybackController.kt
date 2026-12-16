package com.zolo.music.playback

import android.content.ComponentName
import android.content.Context
import android.net.Uri
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import com.google.common.util.concurrent.ListenableFuture
import com.google.common.util.concurrent.MoreExecutors
import com.zolo.music.data.RecentRepository
import com.zolo.music.data.RecentTrack
import com.zolo.music.data.api.ReleaseDetailDto
import com.zolo.music.data.api.ReleaseTrackDto
import dagger.hilt.android.qualifiers.ApplicationContext
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

data class PlaybackTrack(
    val recordingId: String,
    val title: String,
    val artist: String? = null,
    val artUrl: String? = null,
)

data class QueueItemUi(
    val mediaId: String,
    val title: String,
    val artist: String? = null,
)

data class PlaybackUiState(
    val title: String? = null,
    val artist: String? = null,
    val artUrl: String? = null,
    val isPlaying: Boolean = false,
    val isBuffering: Boolean = false,
    val positionMs: Long = 0L,
    val durationMs: Long = 0L,
    val hasNext: Boolean = false,
    val hasPrevious: Boolean = false,
    val shuffleEnabled: Boolean = false,
    val queue: List<QueueItemUi> = emptyList(),
    val currentIndex: Int = -1,
    val error: String? = null,
)

@Singleton
class PlaybackController @Inject constructor(
    @ApplicationContext private val context: Context,
    private val recents: RecentRepository,
) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val _state = MutableStateFlow(PlaybackUiState())
    val state: StateFlow<PlaybackUiState> = _state.asStateFlow()

    private var controller: MediaController? = null
    private var future: ListenableFuture<MediaController>? = null
    private var pending: (() -> Unit)? = null
    private var ticker: Job? = null

    private val listener = object : Player.Listener {
        override fun onEvents(player: Player, events: Player.Events) {
            refresh(player)
        }

        override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
            mediaItem?.let { recordRecent(it) }
        }

        override fun onPlayerError(error: PlaybackException) {
            _state.update {
                it.copy(
                    isBuffering = false,
                    isPlaying = false,
                    error = error.message ?: "No se pudo reproducir la pista.",
                )
            }
        }
    }

    /** Guarda la pista en el historial local que alimenta la pantalla de inicio. */
    private fun recordRecent(mediaItem: MediaItem) {
        val metadata = mediaItem.mediaMetadata
        val title = metadata.title?.toString().orEmpty()
        if (mediaItem.mediaId.isBlank() || title.isBlank()) return
        scope.launch {
            recents.record(
                RecentTrack(
                    id = mediaItem.mediaId,
                    title = title,
                    artist = metadata.artist?.toString(),
                    artUrl = metadata.artworkUri?.toString(),
                    playedAtMs = System.currentTimeMillis(),
                ),
            )
        }
    }

    init {
        connect()
        ticker = scope.launch {
            while (isActive) {
                controller?.let { refresh(it, positionOnly = true) }
                delay(500)
            }
        }
    }

    private fun connect() {
        val token = SessionToken(context, ComponentName(context, PlaybackService::class.java))
        val pendingFuture = MediaController.Builder(context, token).buildAsync()
        future = pendingFuture
        pendingFuture.addListener(
            {
                runCatching { pendingFuture.get() }
                    .onSuccess { connected ->
                        controller = connected
                        connected.addListener(listener)
                        refresh(connected)
                        pending?.invoke()
                        pending = null
                    }
                    .onFailure { error ->
                        _state.update {
                            it.copy(error = error.message ?: "No se pudo iniciar el reproductor.")
                        }
                    }
            },
            MoreExecutors.directExecutor(),
        )
    }

    fun playRelease(release: ReleaseDetailDto, tracks: List<ReleaseTrackDto>, startIndex: Int) {
        val playable = tracks.filter { it.hasFile && it.recordingId.isNotBlank() }
        if (playable.isEmpty()) {
            _state.update { it.copy(error = "Esta edición no tiene pistas disponibles.") }
            return
        }

        val selected = tracks.getOrNull(startIndex) ?: playable.first()
        val index = playable.indexOfFirst { it.recordingId == selected.recordingId }
        if (index < 0) {
            _state.update { it.copy(error = "La pista no tiene archivo disponible.") }
            return
        }

        playTracks(releaseQueue(release, playable), index)
    }

    /** Reproduce la edición en orden aleatorio, reemplazando la cola actual. */
    fun playReleaseShuffled(release: ReleaseDetailDto, tracks: List<ReleaseTrackDto>) {
        val playable = tracks.filter { it.hasFile && it.recordingId.isNotBlank() }
        if (playable.isEmpty()) {
            _state.update { it.copy(error = "Esta edición no tiene pistas disponibles.") }
            return
        }
        playTracks(releaseQueue(release, playable).shuffled(), 0)
    }

    /** Agrega la edición al final de la cola; si no hay reproducción, empieza a sonar. */
    fun enqueueRelease(release: ReleaseDetailDto, tracks: List<ReleaseTrackDto>) {
        val playable = tracks.filter { it.hasFile && it.recordingId.isNotBlank() }
        if (playable.isEmpty()) {
            _state.update { it.copy(error = "Esta edición no tiene pistas disponibles.") }
            return
        }
        enqueueTracks(releaseQueue(release, playable))
    }

    private fun releaseQueue(
        release: ReleaseDetailDto,
        tracks: List<ReleaseTrackDto>,
    ): List<PlaybackTrack> = tracks.map { track ->
        PlaybackTrack(
            recordingId = track.recordingId,
            title = track.title,
            artist = track.artists.joinToString(", ")
                .ifBlank { release.albumArtist?.name.orEmpty() },
            artUrl = release.artUrl,
        )
    }

    /** Encola pistas después de la actual sin tocar lo que ya suena. */
    fun enqueueTracks(tracks: List<PlaybackTrack>) {
        val playable = tracks.filter { it.recordingId.isNotBlank() }
        if (playable.isEmpty()) return
        val items = playable.map { track -> track.toMediaItem() }
        val action: () -> Unit = {
            controller?.let { player ->
                if (player.mediaItemCount == 0 || player.currentMediaItem == null) {
                    player.setMediaItems(items, 0, 0L)
                    player.prepare()
                    player.play()
                } else {
                    player.addMediaItems(items)
                }
            }
            _state.update { it.copy(error = null) }
        }

        val player = controller
        if (player == null) {
            pending = action
        } else {
            action()
        }
    }

    /** Encola pistas sueltas (por ejemplo resultados de búsqueda) y empieza por [startIndex]. */
    fun playTracks(tracks: List<PlaybackTrack>, startIndex: Int) {
        val playable = tracks.filter { it.recordingId.isNotBlank() }
        if (playable.isEmpty()) {
            _state.update { it.copy(error = "No hay pistas disponibles para reproducir.") }
            return
        }

        val index = startIndex.coerceIn(0, playable.lastIndex)
        val items = playable.map { track -> track.toMediaItem() }

        val action: () -> Unit = {
            controller?.let { player ->
                // Una cola explícita se reproduce en el orden recibido.
                player.shuffleModeEnabled = false
                player.setMediaItems(items, index, 0L)
                player.prepare()
                player.play()
            }
            _state.update { it.copy(error = null) }
        }

        val player = controller
        if (player == null) {
            pending = action
        } else {
            action()
        }
    }

    fun toggle() {
        val player = controller ?: return
        when {
            player.isPlaying -> player.pause()
            player.playbackState == Player.STATE_ENDED ||
                player.playbackState == Player.STATE_IDLE -> {
                player.prepare()
                player.play()
            }
            else -> player.play()
        }
    }

    fun next() {
        controller?.seekToNextMediaItem()
    }

    fun previous() {
        controller?.seekToPreviousMediaItem()
    }

    fun seekTo(positionMs: Long) {
        controller?.seekTo(positionMs)
    }

    /** Activa o desactiva el orden aleatorio manteniendo la cola actual. */
    fun setShuffleEnabled(enabled: Boolean) {
        controller?.shuffleModeEnabled = enabled
    }

    fun playQueueItem(index: Int) {
        val player = controller ?: return
        if (index !in 0 until player.mediaItemCount) return
        player.seekToDefaultPosition(index)
        player.play()
    }

    fun clearQueue() {
        controller?.run {
            stop()
            clearMediaItems()
        }
        _state.value = PlaybackUiState()
    }

    fun clearError() {
        _state.update { it.copy(error = null) }
    }

    private fun refresh(player: Player, positionOnly: Boolean = false) {
        val metadata = player.currentMediaItem?.mediaMetadata
        val duration = player.duration.takeIf { it > 0 && it != C.TIME_UNSET } ?: 0L

        if (positionOnly) {
            _state.update {
                it.copy(
                    isPlaying = player.isPlaying,
                    isBuffering = player.playbackState == Player.STATE_BUFFERING,
                    positionMs = player.currentPosition.coerceAtLeast(0L),
                    durationMs = duration,
                )
            }
            return
        }

        _state.update {
            it.copy(
                title = metadata?.title?.toString(),
                artist = metadata?.artist?.toString(),
                artUrl = metadata?.artworkUri?.toString(),
                isPlaying = player.isPlaying,
                isBuffering = player.playbackState == Player.STATE_BUFFERING,
                positionMs = player.currentPosition.coerceAtLeast(0L),
                durationMs = duration,
                hasNext = player.hasNextMediaItem(),
                hasPrevious = player.hasPreviousMediaItem(),
                shuffleEnabled = player.shuffleModeEnabled,
                queue = queueItems(player),
                currentIndex = player.currentMediaItemIndex,
            )
        }
    }

    private fun queueItems(player: Player): List<QueueItemUi> =
        (0 until player.mediaItemCount).map { index ->
            val metadata = player.getMediaItemAt(index).mediaMetadata
            QueueItemUi(
                mediaId = player.getMediaItemAt(index).mediaId,
                title = metadata.title?.toString().orEmpty(),
                artist = metadata.artist?.toString(),
            )
        }
}

private fun PlaybackTrack.toMediaItem(): MediaItem =
    MediaItem.Builder()
        .setUri(recordingUri(recordingId))
        .setMediaId(recordingId)
        .setMediaMetadata(
            MediaMetadata.Builder()
                .setTitle(title)
                .apply {
                    artist?.takeIf { it.isNotBlank() }?.let { setArtist(it) }
                    artUrl?.let { setArtworkUri(Uri.parse(it)) }
                }
                .build(),
        )
        .build()
