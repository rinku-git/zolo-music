package com.zolo.music.data

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.Handler
import android.os.Looper
import android.widget.Toast
import androidx.annotation.OptIn
import androidx.media3.common.MimeTypes
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.offline.Download
import androidx.media3.exoplayer.offline.DownloadManager
import androidx.media3.exoplayer.offline.DownloadRequest
import androidx.media3.exoplayer.offline.DownloadService
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.playback.ZoloDownloadService
import com.zolo.music.playback.recordingUri
import dagger.hilt.android.qualifiers.ApplicationContext
import java.io.IOException
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

/** Datos que se guardan dentro de `DownloadRequest.data` para pintar la descarga sin red. */
@Serializable
data class DownloadTrack(
    val recordingId: String,
    val title: String,
    val artist: String? = null,
    val artUrl: String? = null,
    val durationMs: Long? = null,
)

enum class DownloadStatus {
    QUEUED,
    STOPPED,
    DOWNLOADING,
    COMPLETED,
    FAILED,
    REMOVING,
    RESTARTING,
    UNKNOWN,
}

data class DownloadItemUi(
    val recordingId: String,
    val title: String,
    val artist: String?,
    val artUrl: String?,
    val durationMs: Long?,
    val status: DownloadStatus,
    val percent: Float,
    val bytesDownloaded: Long,
    val contentLength: Long,
) {
    val isCompleted: Boolean get() = status == DownloadStatus.COMPLETED
    val isQueued: Boolean get() = status == DownloadStatus.QUEUED
    val isDownloading: Boolean get() = status == DownloadStatus.DOWNLOADING
    val isRestarting: Boolean get() = status == DownloadStatus.RESTARTING
    val isActive: Boolean get() = isQueued || isDownloading || isRestarting
    val isStopped: Boolean get() = status == DownloadStatus.STOPPED
    val isFailed: Boolean get() = status == DownloadStatus.FAILED
    val isRemoving: Boolean get() = status == DownloadStatus.REMOVING
    val canPlay: Boolean get() = isCompleted
}

data class OfflineUiState(
    val items: List<DownloadItemUi> = emptyList(),
    val paused: Boolean = true,
    val initialized: Boolean = false,
) {
    val completed: List<DownloadItemUi> get() = items.filter { it.isCompleted }
    val hasPending: Boolean get() = items.any { it.isActive || it.isStopped }
    val totalBytes: Long
        get() = completed.sumOf { item ->
            if (item.contentLength > 0) item.contentLength else item.bytesDownloaded
        }

    fun itemFor(recordingId: String): DownloadItemUi? =
        items.firstOrNull { it.recordingId == recordingId }
}

/**
 * Estado y acciones de las descargas offline. Media3 guarda el índice en SQLite y los bytes en
 * un [androidx.media3.datasource.cache.SimpleCache] propio; la reproducción lee de ese caché
 * antes de pedir una URL firmada nueva.
 */
@OptIn(UnstableApi::class)
@Singleton
class OfflineRepository @Inject constructor(
    @ApplicationContext private val context: Context,
    val manager: DownloadManager,
    private val json: Json,
    private val settings: SettingsRepository,
) {
    private val _state = MutableStateFlow(OfflineUiState())
    val state = _state.asStateFlow()

    private var managerInitialized = false
    private var pendingResume = false
    private var userPaused = false

    /**
     * Descargas completadas o fallidas. `DownloadManager.currentDownloads` las excluye porque
     * solo mantiene las que aún pueden progresar; el índice SQLite sí las conserva.
     */
    private val terminalDownloads = LinkedHashMap<String, Download>()

    private val mainHandler = Handler(Looper.getMainLooper())
    private val progressTicker = Runnable { refresh() }

    private val listener = object : DownloadManager.Listener {
        override fun onInitialized(downloadManager: DownloadManager) {
            managerInitialized = true
            loadTerminalDownloads()
            refresh()
        }

        override fun onDownloadChanged(
            downloadManager: DownloadManager,
            download: Download,
            finalException: Exception?,
        ) {
            if (download.state == Download.STATE_COMPLETED || download.state == Download.STATE_FAILED) {
                terminalDownloads[download.request.id] = download
            } else {
                terminalDownloads.remove(download.request.id)
            }
            refresh()
        }

        override fun onDownloadRemoved(downloadManager: DownloadManager, download: Download) {
            terminalDownloads.remove(download.request.id)
            refresh()
        }

        override fun onDownloadsPausedChanged(
            downloadManager: DownloadManager,
            downloadsPaused: Boolean,
        ) {
            refresh()
        }

        override fun onIdle(downloadManager: DownloadManager) {
            refresh()
        }
    }

    init {
        manager.addListener(listener)
        refresh()
    }

    fun refresh() {
        val active = manager.currentDownloads
        val items = ArrayList<DownloadItemUi>(active.size + terminalDownloads.size)
        active.forEach { items += it.toUi() }
        terminalDownloads.values.forEach { items += it.toUi() }
        _state.value = OfflineUiState(
            items = items,
            paused = manager.downloadsPaused,
            initialized = managerInitialized,
        )
        scheduleProgressUpdates()
        maybeResumePending()
    }

    /** Al abrir la pestaña Descargas, retoma lo que quedó pendiente tras cerrar la app. */
    fun resumePending() {
        pendingResume = true
        maybeResumePending()
    }

    fun enqueue(track: DownloadTrack) {
        val existing = itemFor(track.recordingId)
        if (existing != null && (existing.isCompleted || existing.isActive || existing.isRemoving)) {
            return
        }
        if (settings.wifiOnlyDownloads.value && !hasUnmeteredNetwork()) {
            mainHandler.post {
                Toast.makeText(
                    context,
                    "Conéctate a Wi-Fi para descargar",
                    Toast.LENGTH_SHORT,
                ).show()
            }
            return
        }
        val uri = recordingUri(track.recordingId)
        val request = DownloadRequest.Builder(track.recordingId, uri)
            .setMimeType(MimeTypes.AUDIO_MPEG)
            // La reproducción en streaming usa esta misma clave de caché.
            .setCustomCacheKey(uri.toString())
            .setData(json.encodeToString(DownloadTrack.serializer(), track).toByteArray())
            .build()
        DownloadService.sendAddDownload(
            context,
            ZoloDownloadService::class.java,
            request,
            /* foreground= */ true,
        )
        if (userPaused) {
            // DownloadService.onCreate reanuda siempre; se vuelve a pausar si el usuario lo pidió.
            DownloadService.sendPauseDownloads(
                context,
                ZoloDownloadService::class.java,
                /* foreground= */ false,
            )
        }
    }

    private fun hasUnmeteredNetwork(): Boolean {
        val cm = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
            ?: return true
        val network = cm.activeNetwork ?: return false
        val caps = cm.getNetworkCapabilities(network) ?: return false
        return caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED)
    }

    fun remove(recordingId: String) {
        DownloadService.sendRemoveDownload(
            context,
            ZoloDownloadService::class.java,
            recordingId,
            /* foreground= */ false,
        )
    }

    fun removeAll() {
        DownloadService.sendRemoveAllDownloads(
            context,
            ZoloDownloadService::class.java,
            /* foreground= */ false,
        )
    }

    fun pause() {
        userPaused = true
        DownloadService.sendPauseDownloads(
            context,
            ZoloDownloadService::class.java,
            /* foreground= */ false,
        )
    }

    fun resume() {
        userPaused = false
        pendingResume = false
        DownloadService.sendResumeDownloads(
            context,
            ZoloDownloadService::class.java,
            /* foreground= */ true,
        )
    }

    fun itemFor(recordingId: String): DownloadItemUi? = _state.value.itemFor(recordingId)

    private fun maybeResumePending() {
        if (!pendingResume || !_state.value.initialized) return
        pendingResume = false
        // El DownloadManager nace en pausa; hay que arrancar el servicio para continuar.
        // Si el usuario pausó en esta sesión, se respeta.
        if (userPaused || !_state.value.hasPending) return
        DownloadService.sendResumeDownloads(
            context,
            ZoloDownloadService::class.java,
            /* foreground= */ true,
        )
    }

    /** Mientras haya descargas activas, refresca el progreso cada 500 ms para la UI. */
    private fun scheduleProgressUpdates() {
        mainHandler.removeCallbacks(progressTicker)
        if (_state.value.items.any { it.isDownloading }) {
            mainHandler.postDelayed(progressTicker, PROGRESS_INTERVAL_MS)
        }
    }

    private fun loadTerminalDownloads() {
        val loaded = LinkedHashMap<String, Download>()
        try {
            manager.downloadIndex
                .getDownloads(Download.STATE_COMPLETED, Download.STATE_FAILED)
                .use { cursor ->
                    while (cursor.moveToNext()) {
                        val download = cursor.download
                        loaded[download.request.id] = download
                    }
                }
        } catch (_: IOException) {
            return
        }
        terminalDownloads.clear()
        terminalDownloads.putAll(loaded)
    }

    private fun Download.toUi(): DownloadItemUi {
        val meta = decodeMeta(request.data)
        return DownloadItemUi(
            recordingId = request.id,
            title = meta?.title ?: request.id,
            artist = meta?.artist,
            artUrl = meta?.artUrl,
            durationMs = meta?.durationMs,
            status = statusFor(state),
            percent = percentDownloaded.takeIf { it >= 0f } ?: 0f,
            bytesDownloaded = bytesDownloaded,
            contentLength = contentLength,
        )
    }

    private fun decodeMeta(bytes: ByteArray): DownloadTrack? =
        if (bytes.isEmpty()) {
            null
        } else {
            runCatching {
                json.decodeFromString(DownloadTrack.serializer(), bytes.decodeToString())
            }.getOrNull()
        }

    private companion object {
        const val PROGRESS_INTERVAL_MS = 500L

        fun statusFor(state: Int): DownloadStatus = when (state) {
            Download.STATE_QUEUED -> DownloadStatus.QUEUED
            Download.STATE_STOPPED -> DownloadStatus.STOPPED
            Download.STATE_DOWNLOADING -> DownloadStatus.DOWNLOADING
            Download.STATE_COMPLETED -> DownloadStatus.COMPLETED
            Download.STATE_FAILED -> DownloadStatus.FAILED
            Download.STATE_REMOVING -> DownloadStatus.REMOVING
            Download.STATE_RESTARTING -> DownloadStatus.RESTARTING
            else -> DownloadStatus.UNKNOWN
        }
    }
}

fun RecordingSummaryDto.toDownloadTrack(): DownloadTrack = DownloadTrack(
    recordingId = id,
    title = title,
    artist = artists.joinToString(", ").takeIf { it.isNotBlank() },
    artUrl = artUrl,
    durationMs = durationMs?.toLong(),
)
