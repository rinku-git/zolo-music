package com.zolo.music.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.DeleteOutline
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.zolo.music.data.DownloadItemUi
import com.zolo.music.data.DownloadStatus
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.theme.ZoloGraphite
import com.zolo.music.ui.viewmodel.DownloadsViewModel

@Composable
fun DownloadsScreen(
    onBack: () -> Unit,
    viewModel: DownloadsViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    var confirmClear by rememberSaveable { mutableStateOf(false) }
    val pending = state.items.filterNot { it.isCompleted }
    val completed = state.completed

    Column(Modifier.fillMaxSize().background(ZoloGraphite)) {
        ZoloTopBar(
            title = "Descargas",
            subtitle = if (state.items.isEmpty()) {
                null
            } else {
                "${completed.size} ${if (completed.size == 1) "pista" else "pistas"} · ${formatBytes(state.totalBytes)}"
            },
            onBack = onBack,
        )

        if (state.items.isEmpty()) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(horizontal = 32.dp)
                    .padding(bottom = 48.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = androidx.compose.foundation.layout.Arrangement.Center,
            ) {
                ZoloWaveMark(Modifier.size(width = 64.dp, height = 48.dp))
                Spacer(Modifier.height(24.dp))
                Text(
                    text = "Aún no hay descargas",
                    style = MaterialTheme.typography.titleLarge,
                    fontWeight = FontWeight.Bold,
                )
                Spacer(Modifier.height(8.dp))
                Text(
                    text = "Usa el icono de descarga en cualquier pista para escucharla sin conexión.",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        } else {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(bottom = 28.dp),
            ) {
                item(key = "downloads_actions") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 20.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Box(
                            modifier = Modifier
                                .size(48.dp)
                                .clip(CircleShape)
                                .background(
                                    if (completed.isNotEmpty()) {
                                        ZoloGold
                                    } else {
                                        MaterialTheme.colorScheme.surfaceVariant
                                    },
                                )
                                .clickable(enabled = completed.isNotEmpty()) { viewModel.playAll() }
                                .semantics { contentDescription = "Reproducir descargas" },
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(
                                imageVector = Icons.Filled.PlayArrow,
                                contentDescription = null,
                                tint = if (completed.isNotEmpty()) Color.Black else MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(28.dp),
                            )
                        }
                        Spacer(Modifier.weight(1f))
                        if (state.hasPending) {
                            TextButton(onClick = if (state.paused) viewModel::resume else viewModel::pause) {
                                Icon(
                                    imageVector = if (state.paused) Icons.Filled.PlayArrow else Icons.Filled.Pause,
                                    contentDescription = null,
                                    modifier = Modifier.size(18.dp),
                                    tint = ZoloGold,
                                )
                                Spacer(Modifier.width(4.dp))
                                Text(if (state.paused) "Reanudar" else "Pausar", color = ZoloGold)
                            }
                        }
                        if (state.items.isNotEmpty()) {
                            IconButton(onClick = { confirmClear = true }) {
                                Icon(
                                    imageVector = Icons.Filled.DeleteOutline,
                                    contentDescription = "Borrar todas las descargas",
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                }
                if (pending.isNotEmpty()) {
                    item(key = "pending_header") { DownloadSectionTitle("En curso") }
                    items(items = pending, key = { "pending_${it.recordingId}" }) { item ->
                        DownloadRow(
                            item = item,
                            onPlay = { viewModel.play(item) },
                            onRemove = { viewModel.remove(item.recordingId) },
                            onRetry = { viewModel.retry(item) },
                        )
                    }
                }
                if (completed.isNotEmpty()) {
                    item(key = "completed_header") { DownloadSectionTitle("Disponibles sin conexión") }
                    items(items = completed, key = { "done_${it.recordingId}" }) { item ->
                        DownloadRow(
                            item = item,
                            onPlay = { viewModel.play(item) },
                            onRemove = { viewModel.remove(item.recordingId) },
                            onRetry = { viewModel.retry(item) },
                        )
                    }
                }
            }
        }
    }

    if (confirmClear) {
        AlertDialog(
            onDismissRequest = { confirmClear = false },
            title = { Text("Borrar descargas") },
            text = {
                Text(
                    "Se eliminarán ${state.items.size} pistas de este dispositivo. La biblioteca y tus listas no cambian.",
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        confirmClear = false
                        viewModel.removeAll()
                    },
                ) {
                    Text("Borrar todo", color = MaterialTheme.colorScheme.error)
                }
            },
            dismissButton = {
                TextButton(onClick = { confirmClear = false }) { Text("Cancelar") }
            },
        )
    }
}

@Composable
private fun DownloadSectionTitle(title: String) {
    Text(
        text = title,
        style = MaterialTheme.typography.titleMedium,
        fontWeight = FontWeight.Bold,
        modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 12.dp, bottom = 6.dp),
    )
}

@Composable
private fun DownloadRow(
    item: DownloadItemUi,
    onPlay: () -> Unit,
    onRemove: () -> Unit,
    onRetry: () -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(enabled = item.isCompleted, onClick = onPlay)
            .padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        CoverArt(url = item.artUrl, name = item.title, size = 52.dp, corner = 8.dp)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(
                text = item.title,
                style = MaterialTheme.typography.bodyLarge,
                fontWeight = if (item.isCompleted) FontWeight.SemiBold else FontWeight.Normal,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (!item.artist.isNullOrBlank()) {
                Text(
                    text = item.artist,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (item.isCompleted) {
                Text(
                    text = listOfNotNull(
                        formatBytes(if (item.contentLength > 0) item.contentLength else item.bytesDownloaded),
                        item.durationMs?.takeIf { it > 0 }?.let(::formatDuration),
                    ).joinToString(" · "),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            } else {
                Spacer(Modifier.height(4.dp))
                if (item.isDownloading && item.percent > 0f) {
                    LinearProgressIndicator(
                        progress = { (item.percent / 100f).coerceIn(0f, 1f) },
                        modifier = Modifier.fillMaxWidth(),
                        color = ZoloGold,
                        trackColor = Color.White.copy(alpha = 0.12f),
                    )
                } else {
                    LinearProgressIndicator(
                        modifier = Modifier.fillMaxWidth(),
                        color = ZoloGold,
                        trackColor = Color.White.copy(alpha = 0.12f),
                    )
                }
                Spacer(Modifier.height(2.dp))
                Text(
                    text = downloadStatusLabel(item),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        when {
            item.isCompleted -> {
                IconButton(onClick = onPlay) {
                    Icon(
                        imageVector = Icons.Filled.PlayArrow,
                        contentDescription = "Reproducir",
                        tint = ZoloGold,
                    )
                }
                IconButton(onClick = onRemove) {
                    Icon(
                        imageVector = Icons.Filled.DeleteOutline,
                        contentDescription = "Quitar descarga",
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }

            item.isFailed || item.isStopped -> {
                IconButton(onClick = onRetry) {
                    Icon(
                        imageVector = Icons.Filled.Refresh,
                        contentDescription = "Reintentar",
                        tint = ZoloGold,
                    )
                }
                IconButton(onClick = onRemove) {
                    Icon(
                        imageVector = Icons.Filled.DeleteOutline,
                        contentDescription = "Quitar descarga",
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }

            else -> IconButton(onClick = onRemove) {
                Icon(
                    imageVector = Icons.Filled.DeleteOutline,
                    contentDescription = "Cancelar descarga",
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}

private fun downloadStatusLabel(item: DownloadItemUi): String = when (item.status) {
    DownloadStatus.QUEUED -> "En cola"
    DownloadStatus.STOPPED -> "Pausada"
    DownloadStatus.DOWNLOADING -> "Descargando ${item.percent.toInt()}%"
    DownloadStatus.COMPLETED -> "Descargada"
    DownloadStatus.FAILED -> "Error de descarga"
    DownloadStatus.REMOVING -> "Quitando…"
    DownloadStatus.RESTARTING -> "Reintentando…"
    DownloadStatus.UNKNOWN -> "Pendiente"
}
