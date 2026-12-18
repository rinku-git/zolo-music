package com.zolo.music.playback

import android.content.ComponentName
import android.content.Context
import android.net.Uri
import android.os.Bundle
import android.util.Log
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.session.MediaController
import androidx.media3.session.SessionCommand
import androidx.media3.session.SessionResult
import androidx.media3.session.SessionToken
import com.google.common.util.concurrent.ListenableFuture
import com.google.common.util.concurrent.MoreExecutors
import com.zolo.music.data.HistoryRepository
import com.zolo.music.data.RecentRepository
import com.zolo.music.data.RecentTrack
import com.zolo.music.data.api.ReleaseDetailDto
import com.zolo.music.data.api.ReleaseTrackDto
import dagger.hilt.android.qualifiers.ApplicationContext
import java.util.UUID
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
    val durationMs: Long? = null,
)

data class QueueItemUi(
    val mediaId: String,
    val title: String,
    val artist: String? = null,
    val artUrl: String? = null,
    val durationMs: Long? = null,
    /** Posición real en la cola de Media3; difiere del orden mostrado cuando hay aleatorio. */
    val windowIndex: Int,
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
    val repeatMode: Int = Player.REPEAT_MODE_OFF,
    /** Contexto desde el que se inició la cola ("Álbum · X", "Lista · Y"…). */
    val source: String? = null,
    val queue: List<QueueItemUi> = emptyList(),
    val currentIndex: Int = -1,
    val error: String? = null,
)

@Singleton
class PlaybackController @Inject constructor(
    @ApplicationContext private val context: Context,
    private val recents: RecentRepository,
    private val history: HistoryRepository,
) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val _state = MutableStateFlow(PlaybackUiState())
    val state: StateFlow<PlaybackUiState> = _state.asStateFlow()

    private var controller: MediaController? = null
    private var future: ListenableFuture<MediaController>? = null
    private var pending: (() -> Unit)? = null
    private var ticker: Job? = null
    private var snapshot: PlaySnapshot? = null

    private val listener = object : Player.Listener {
        override fun onEvents(player: Player, events: Player.Events) {
            refresh(player)
        }

        override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
            finishPlay(completed = reason == Player.MEDIA_ITEM_TRANSITION_REASON_AUTO)
            mediaItem?.let { recordRecent(it) }
        }

        override fun onPlaybackStateChanged(playbackState: Int) {
            // Fin de la cola: no hay transición de pista, pero la escucha sí terminó.
            if (playbackState == Player.STATE_ENDED) finishPlay(completed = true)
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

    /**
     * Cierra la escucha en curso y la envía si cumple el umbral: 30 s o la mitad de la pista.
     * `ms_played` es la posición al cambiar: un salto hacia adelante cuenta como tiempo escuchado.
     */
    private fun finishPlay(completed: Boolean) {
        val play = snapshot ?: return
        snapshot = null
        if (!play.qualifies()) return
        val startedAtMs = System.currentTimeMillis() - play.positionMs
        scope.launch {
            history.record(play.recordingId, play.clientEventId, startedAtMs, play.positionMs.toInt(), completed)
            history.flush()
        }
    }

    /**
     * Envía la escucha en cuanto cruza el umbral, sin esperar al cambio de pista. Así no se
     * pierde si la app se cierra o el reproductor se detiene; al terminar se actualiza.
     */
    private fun flushProgress() {
        val play = snapshot ?: return
        if (play.sent || !play.qualifies()) return
        snapshot = play.copy(sent = true)
        val startedAtMs = System.currentTimeMillis() - play.positionMs
        scope.launch {
            history.record(play.recordingId, play.clientEventId, startedAtMs, play.positionMs.toInt(), false)
            history.flush()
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
        // Envía lo que haya quedado pendiente de sesiones anteriores.
        scope.launch { history.flush() }
        ticker = scope.launch {
            while (isActive) {
                controller?.let { player ->
                    refresh(player, positionOnly = true)
                    flushProgress()
                }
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
                        val shuffleCommand = SessionCommand(COMMAND_SET_SHUFFLE_ORDER, Bundle.EMPTY)
                        if (!connected.availableSessionCommands.contains(shuffleCommand)) {
                            Log.w(TAG, "El servicio no expone el comando de orden aleatorio")
                        }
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

    fun playRelease(
        release: ReleaseDetailDto,
        tracks: List<ReleaseTrackDto>,
        startIndex: Int,
        source: String? = null,
    ) {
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

        playTracks(releaseQueue(release, playable), index, source = source)
    }

    /** Reproduce la edición en orden aleatorio desde una pista al azar, reemplazando la cola actual. */
    fun playReleaseShuffled(
        release: ReleaseDetailDto,
        tracks: List<ReleaseTrackDto>,
        source: String? = null,
    ) {
        val playable = tracks.filter { it.hasFile && it.recordingId.isNotBlank() }
        if (playable.isEmpty()) {
            _state.update { it.copy(error = "Esta edición no tiene pistas disponibles.") }
            return
        }
        playTracks(
            releaseQueue(release, playable),
            playable.indices.random(),
            shuffle = true,
            source = source,
        )
    }

    /** Agrega la edición al final de la cola; si no hay reproducción, empieza a sonar. */
    fun enqueueRelease(release: ReleaseDetailDto, tracks: List<ReleaseTrackDto>, source: String? = null) {
        val playable = tracks.filter { it.hasFile && it.recordingId.isNotBlank() }
        if (playable.isEmpty()) {
            _state.update { it.copy(error = "Esta edición no tiene pistas disponibles.") }
            return
        }
        enqueueTracks(releaseQueue(release, playable), source = source)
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
            durationMs = track.durationMs?.toLong(),
        )
    }

    /** Encola pistas después de la actual sin tocar lo que ya suena. */
    fun enqueueTracks(tracks: List<PlaybackTrack>, source: String? = null) {
        val playable = tracks.filter { it.recordingId.isNotBlank() }
        if (playable.isEmpty()) return
        val items = playable.map { track -> track.toMediaItem() }
        val action: () -> Unit = {
            var started = false
            controller?.let { player ->
                if (player.mediaItemCount == 0 || player.currentMediaItem == null) {
                    started = true
                    player.setMediaItems(items, 0, 0L)
                    player.prepare()
                    player.play()
                } else {
                    player.addMediaItems(items)
                }
            }
            _state.update {
                it.copy(
                    error = null,
                    source = if (started) source ?: it.source ?: DEFAULT_SOURCE else it.source,
                )
            }
        }

        val player = controller
        if (player == null) {
            pending = action
        } else {
            action()
        }
    }

    /**
     * Reproduce pistas sueltas (búsqueda, descargas, edición) desde [startIndex].
     *
     * [shuffle] `true` activa Aleatorio; `null` conserva el estado actual del reproductor.
     * Con Aleatorio activo la pista inicial ([startIndex]) queda siempre primera en la cola;
     * el resto se ordena de forma aleatoria.
     */
    fun playTracks(
        tracks: List<PlaybackTrack>,
        startIndex: Int,
        shuffle: Boolean? = null,
        source: String? = null,
    ) {
        val playable = tracks.filter { it.recordingId.isNotBlank() }
        if (playable.isEmpty()) {
            _state.update { it.copy(error = "No hay pistas disponibles para reproducir.") }
            return
        }

        val index = startIndex.coerceIn(0, playable.lastIndex)
        val items = playable.map { track -> track.toMediaItem() }

        val action: () -> Unit = {
            controller?.let { player ->
                val shuffleEnabled = shuffle ?: player.shuffleModeEnabled
                if (shuffleEnabled) {
                    // Se envía antes de setMediaItems: los comandos de cola se encolan en el
                    // servicio y el orden se aplica cuando la cola ya tiene estas pistas.
                    player.sendShuffleOrder(
                        size = items.size,
                        firstIndex = index,
                        mediaIds = playable.map { it.recordingId },
                        waitForPlaylist = true,
                    )
                }
                player.setMediaItems(items, index, 0L)
                player.shuffleModeEnabled = shuffleEnabled
                player.prepare()
                player.play()
            }
            _state.update { it.copy(error = null, source = source ?: DEFAULT_SOURCE) }
        }

        val player = controller
        if (player == null) {
            pending = action
        } else {
            action()
        }
    }

    /**
     * Pide al servicio aplicar un orden aleatorio que empieza por [firstIndex].
     *
     * Con [waitForPlaylist] el orden se aplica en cuanto la cola tenga [mediaIds] (arranque de
     * una cola nueva); sin él se aplica sobre la cola actual (activar Aleatorio).
     */
    private fun MediaController.sendShuffleOrder(
        size: Int,
        firstIndex: Int,
        mediaIds: List<String>? = null,
        waitForPlaylist: Boolean = false,
    ) {
        if (size <= 0) return
        val order = ZoloShuffleOrder.orderFor(size, firstIndex.coerceIn(0, size - 1))
        val args = Bundle().apply {
            putIntArray(EXTRA_SHUFFLE_ORDER, order)
            if (mediaIds != null) putStringArray(EXTRA_SHUFFLE_MEDIA_IDS, mediaIds.toTypedArray())
            putBoolean(EXTRA_SHUFFLE_WAIT_FOR_PLAYLIST, waitForPlaylist)
        }
        val future = sendCustomCommand(
            SessionCommand(COMMAND_SET_SHUFFLE_ORDER, Bundle.EMPTY),
            args,
        )
        future.addListener(
            {
                runCatching { future.get() }
                    .onSuccess { result ->
                        if (result.resultCode != SessionResult.RESULT_SUCCESS) {
                            Log.w(TAG, "No se pudo aplicar el orden aleatorio: ${result.resultCode}")
                        }
                    }
                    .onFailure { error ->
                        Log.w(TAG, "No se pudo aplicar el orden aleatorio", error)
                    }
            },
            MoreExecutors.directExecutor(),
        )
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

    /**
     * Activa o desactiva el orden aleatorio manteniendo la cola actual. Al activarlo se
     * rebaraja el resto empezando por la pista que está sonando.
     */
    fun setShuffleEnabled(enabled: Boolean) {
        val player = controller ?: return
        if (player.shuffleModeEnabled == enabled) return
        if (enabled) {
            player.sendShuffleOrder(player.mediaItemCount, player.currentMediaItemIndex)
        }
        player.shuffleModeEnabled = enabled
    }

    /** Cicla repetir: apagado → repetir todo → repetir una → apagado. */
    fun cycleRepeatMode() {
        val player = controller ?: return
        player.repeatMode = when (player.repeatMode) {
            Player.REPEAT_MODE_OFF -> Player.REPEAT_MODE_ALL
            Player.REPEAT_MODE_ALL -> Player.REPEAT_MODE_ONE
            else -> Player.REPEAT_MODE_OFF
        }
    }

    fun playQueueItem(index: Int) {
        val player = controller ?: return
        if (index !in 0 until player.mediaItemCount) return
        player.seekToDefaultPosition(index)
        player.play()
    }

    /** Quita una pista de la cola (no la que está sonando). */
    fun removeQueueItem(windowIndex: Int) {
        val player = controller ?: return
        if (windowIndex !in 0 until player.mediaItemCount) return
        if (windowIndex == player.currentMediaItemIndex) return
        player.removeMediaItem(windowIndex)
    }

    fun clearQueue() {
        finishPlay(completed = false)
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
        val position = player.currentPosition.coerceAtLeast(0L)
        player.currentMediaItem?.mediaId?.takeIf { it.isNotBlank() }?.let { id ->
            val current = snapshot
            snapshot = if (current != null && current.recordingId == id) {
                current.copy(positionMs = position, durationMs = duration)
            } else {
                PlaySnapshot(recordingId = id, positionMs = position, durationMs = duration)
            }
        }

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

        val queue = queueItems(player)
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
                repeatMode = player.repeatMode,
                queue = queue,
                currentIndex = queue.indexOfFirst { it.windowIndex == player.currentMediaItemIndex },
            )
        }
    }

    private fun queueItems(player: Player): List<QueueItemUi> {
        val timeline = player.currentTimeline
        if (timeline.isEmpty) return emptyList()
        val shuffle = player.shuffleModeEnabled
        val out = ArrayList<QueueItemUi>(timeline.windowCount)
        var windowIndex = timeline.getFirstWindowIndex(shuffle)
        while (windowIndex != C.INDEX_UNSET) {
            val item = player.getMediaItemAt(windowIndex)
            out += QueueItemUi(
                mediaId = item.mediaId,
                title = item.mediaMetadata.title?.toString().orEmpty(),
                artist = item.mediaMetadata.artist?.toString(),
                artUrl = item.mediaMetadata.artworkUri?.toString(),
                durationMs = item.mediaMetadata.durationMs?.takeIf { it > 0 },
                windowIndex = windowIndex,
            )
            windowIndex = timeline.getNextWindowIndex(windowIndex, Player.REPEAT_MODE_OFF, shuffle)
        }
        return out
    }
}

/** Foto de la pista en curso, para cerrar la escucha al cambiar de canción. */
private data class PlaySnapshot(
    val recordingId: String,
    val positionMs: Long,
    val durationMs: Long,
    val clientEventId: String = UUID.randomUUID().toString(),
    val sent: Boolean = false,
) {
    fun qualifies(): Boolean =
        positionMs >= MIN_PLAY_MS || (durationMs > 0 && positionMs >= durationMs / 2)
}

/** Una escucha cuenta a partir de 30 s o de la mitad de la pista. */
private const val MIN_PLAY_MS = 30_000L

/** Origen que se muestra cuando la cola se inició sin un contexto conocido. */
private const val DEFAULT_SOURCE = "Tu música"

private const val TAG = "ZoloPlayback"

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
                    durationMs?.takeIf { it > 0 }?.let { setDurationMs(it) }
                }
                .build(),
        )
        .build()
