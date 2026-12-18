package com.zolo.music.playback

import android.content.Intent
import android.os.Bundle
import android.util.Log
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.cache.SimpleCache
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.session.MediaSession
import androidx.media3.session.MediaSessionService
import androidx.media3.session.SessionCommand
import androidx.media3.session.SessionResult
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import dagger.hilt.android.AndroidEntryPoint
import javax.inject.Inject

@UnstableApi
@AndroidEntryPoint
class PlaybackService : MediaSessionService() {

    @Inject
    lateinit var playbackUrls: PlaybackUrlProvider

    @Inject
    lateinit var downloadCache: SimpleCache

    private var mediaSession: MediaSession? = null

    /**
     * Orden aleatorio pendiente de aplicar. Los comandos de sesión se ejecutan antes que los
     * comandos de cola del controlador (que Media3 encola), así que al arrancar una cola el
     * orden llega antes que `setMediaItems`; se aplica cuando la cola ya tiene esas pistas.
     */
    private var pendingShuffleOrder: PendingShuffleOrder? = null

    private data class PendingShuffleOrder(
        val order: IntArray,
        val mediaIds: List<String>?,
        val waitForPlaylist: Boolean,
    )

    private val playerListener = object : Player.Listener {
        override fun onEvents(player: Player, events: Player.Events) {
            if (events.contains(Player.EVENT_TIMELINE_CHANGED)) {
                applyPendingShuffleOrder(player)
            }
        }
    }

    private val sessionCallback = object : MediaSession.Callback {
        override fun onConnect(
            session: MediaSession,
            controller: MediaSession.ControllerInfo,
        ): MediaSession.ConnectionResult {
            val commands = MediaSession.ConnectionResult.DEFAULT_SESSION_COMMANDS
                .buildUpon()
                .add(SessionCommand(COMMAND_SET_SHUFFLE_ORDER, Bundle.EMPTY))
                .build()
            return MediaSession.ConnectionResult.AcceptedResultBuilder(session)
                .setAvailableSessionCommands(commands)
                .build()
        }

        override fun onCustomCommand(
            session: MediaSession,
            controller: MediaSession.ControllerInfo,
            customCommand: SessionCommand,
            args: Bundle,
        ): ListenableFuture<SessionResult> {
            if (customCommand.customAction != COMMAND_SET_SHUFFLE_ORDER) {
                return Futures.immediateFuture(SessionResult(SessionResult.RESULT_ERROR_NOT_SUPPORTED))
            }
            val player = session.player
            if (player !is ExoPlayer) {
                return Futures.immediateFuture(SessionResult(SessionResult.RESULT_ERROR_INVALID_STATE))
            }
            val order = args.getIntArray(EXTRA_SHUFFLE_ORDER)
            if (order == null || !ZoloShuffleOrder.isPermutation(order, order.size)) {
                Log.w(TAG, "Orden aleatorio inválido")
                return Futures.immediateFuture(SessionResult(SessionResult.RESULT_ERROR_INVALID_STATE))
            }
            val pending = PendingShuffleOrder(
                order = order,
                mediaIds = args.getStringArray(EXTRA_SHUFFLE_MEDIA_IDS)?.toList(),
                waitForPlaylist = args.getBoolean(EXTRA_SHUFFLE_WAIT_FOR_PLAYLIST, false),
            )
            pendingShuffleOrder = pending
            if (!pending.waitForPlaylist) {
                applyPendingShuffleOrder(player)
            }
            return Futures.immediateFuture(SessionResult(SessionResult.RESULT_SUCCESS))
        }
    }

    private fun applyPendingShuffleOrder(player: Player) {
        val pending = pendingShuffleOrder ?: return
        if (player !is ExoPlayer) return
        if (pending.order.size != player.mediaItemCount) return
        val mediaIds = pending.mediaIds
        if (mediaIds != null && !matchesMediaIds(player, mediaIds)) return
        pendingShuffleOrder = null
        player.setShuffleOrder(ZoloShuffleOrder.fromOrder(pending.order))
        Log.d(TAG, "Orden aleatorio aplicado a ${pending.order.size} pistas")
    }

    private fun matchesMediaIds(player: Player, mediaIds: List<String>): Boolean {
        if (mediaIds.size != player.mediaItemCount) return false
        for (index in mediaIds.indices) {
            if (player.getMediaItemAt(index).mediaId != mediaIds[index]) return false
        }
        return true
    }

    override fun onCreate() {
        super.onCreate()
        val player = ExoPlayer.Builder(this)
            .setMediaSourceFactory(
                DefaultMediaSourceFactory(playbackDataSourceFactory(playbackUrls, downloadCache)),
            )
            .setAudioAttributes(
                AudioAttributes.Builder()
                    .setContentType(C.AUDIO_CONTENT_TYPE_MUSIC)
                    .setUsage(C.USAGE_MEDIA)
                    .build(),
                true,
            )
            .setHandleAudioBecomingNoisy(true)
            .build()
        player.setWakeMode(C.WAKE_MODE_NETWORK)
        player.addListener(playerListener)
        mediaSession = MediaSession.Builder(this, player)
            .setCallback(sessionCallback)
            .build()
    }

    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo): MediaSession? =
        mediaSession

    override fun onTaskRemoved(rootIntent: Intent?) {
        val player = mediaSession?.player
        if (player == null || !player.playWhenReady || player.mediaItemCount == 0) {
            stopSelf()
        }
    }

    override fun onDestroy() {
        pendingShuffleOrder = null
        mediaSession?.run {
            player.removeListener(playerListener)
            player.release()
            release()
        }
        mediaSession = null
        super.onDestroy()
    }

    private companion object {
        const val TAG = "ZoloPlayback"
    }
}
