package com.zolo.music.ui

import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.DeleteOutline
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.zolo.music.data.DownloadItemUi
import com.zolo.music.data.DownloadStatus
import com.zolo.music.data.OfflineUiState
import com.zolo.music.data.api.PlaylistDto
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.ui.viewmodel.LibraryUiState

@Composable
fun FavoritesTab(
    state: LibraryUiState,
    downloadState: OfflineUiState,
    onRefresh: () -> Unit,
    onPlay: (Int) -> Unit,
    onRemove: (RecordingSummaryDto) -> Unit,
    onDownload: (RecordingSummaryDto) -> Unit,
    onRemoveDownload: (DownloadItemUi) -> Unit,
    modifier: Modifier = Modifier,
) {
    when {
        state.favoritesLoading && state.favorites.isEmpty() -> LoadingBox()
        state.favoritesError != null && state.favorites.isEmpty() ->
            ErrorBox(state.favoritesError.orEmpty(), onRefresh)
        else -> LazyColumn(
            modifier = modifier.fillMaxSize(),
            contentPadding = PaddingValues(vertical = 8.dp),
        ) {
            item {
                CollectionHeader(
                    label = "${state.favorites.size} favoritos",
                    loading = state.favoritesLoading,
                    onRefresh = onRefresh,
                )
            }
            if (state.favorites.isEmpty()) {
                item {
                    EmptyState(
                        "Aún no tienes favoritos. Toca el corazón en una pista de la búsqueda.",
                    )
                }
            }
            itemsIndexed(
                items = state.favorites,
                key = { _, favorite -> favorite.id },
            ) { index, favorite ->
                val download = downloadState.itemFor(favorite.id)
                RecordingRow(
                    recording = favorite,
                    onClick = { onPlay(index) },
                    trailing = {
                        if (favorite.hasFile) {
                            DownloadButton(
                                item = download,
                                onDownload = { onDownload(favorite) },
                                onRemove = { download?.let(onRemoveDownload) },
                            )
                        }
                        IconButton(onClick = { onRemove(favorite) }) {
                            Icon(
                                imageVector = Icons.Filled.Favorite,
                                contentDescription = "Quitar de favoritos",
                                tint = MaterialTheme.colorScheme.primary,
                            )
                        }
                    },
                )
            }
            if (state.favoritesError != null) {
                item { InlineError(state.favoritesError, onRefresh) }
            }
        }
    }
}

@Composable
fun PlaylistsTab(
    state: LibraryUiState,
    onRefresh: () -> Unit,
    onCreate: (String) -> Unit,
    onCreatedHandled: () -> Unit,
    onOpen: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    var showCreate by rememberSaveable { mutableStateOf(false) }
    var title by rememberSaveable { mutableStateOf("") }

    LaunchedEffect(state.createdPlaylistId) {
        if (state.createdPlaylistId != null) {
            showCreate = false
            title = ""
            onCreatedHandled()
        }
    }

    when {
        state.playlistsLoading && state.playlists.isEmpty() -> LoadingBox()
        state.playlistsError != null && state.playlists.isEmpty() && !showCreate ->
            ErrorBox(state.playlistsError.orEmpty(), onRefresh)
        else -> LazyColumn(
            modifier = modifier.fillMaxSize(),
            contentPadding = PaddingValues(vertical = 8.dp),
        ) {
            item {
                CollectionHeader(
                    label = "${state.playlists.size} listas",
                    loading = state.playlistsLoading,
                    onRefresh = onRefresh,
                    onNew = { showCreate = true },
                )
            }
            if (state.playlists.isEmpty()) {
                item {
                    EmptyState(
                        "Crea una lista y añade pistas desde la búsqueda o desde tus favoritos.",
                    )
                }
            }
            items(items = state.playlists, key = { it.id }) { playlist ->
                PlaylistRow(playlist = playlist, onClick = { onOpen(playlist.id) })
            }
            if (state.playlistsError != null) {
                item { InlineError(state.playlistsError, onRefresh) }
            }
        }
    }

    if (showCreate) {
        CreatePlaylistDialog(
            title = title,
            onTitleChange = { title = it },
            creating = state.creatingPlaylist,
            error = state.playlistsError,
            onDismiss = {
                showCreate = false
                title = ""
            },
            onCreate = { onCreate(title) },
        )
    }
}

@Composable
private fun CollectionHeader(
    label: String,
    loading: Boolean,
    onRefresh: () -> Unit,
    onNew: (() -> Unit)? = null,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.weight(1f),
        )
        if (onNew != null) {
            TextButton(onClick = onNew) {
                Icon(Icons.Filled.Add, contentDescription = null)
                Spacer(Modifier.width(4.dp))
                Text("Nueva")
            }
        }
        IconButton(onClick = onRefresh) {
            if (loading) {
                CircularProgressIndicator(
                    modifier = Modifier.width(20.dp),
                    strokeWidth = 2.dp,
                )
            } else {
                Icon(Icons.Filled.Refresh, contentDescription = "Actualizar")
            }
        }
    }
}

@Composable
private fun PlaylistRow(playlist: PlaylistDto, onClick: () -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(
                text = playlist.title,
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            val meta = buildString {
                append(playlist.itemCount)
                append(if (playlist.itemCount == 1) " pista" else " pistas")
                if (playlist.description.isNotBlank()) {
                    append(" · ")
                    append(playlist.description)
                }
            }
            Text(
                text = meta,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Text(
            text = "›",
            style = MaterialTheme.typography.headlineSmall,
            color = MaterialTheme.colorScheme.primary,
        )
    }
    HorizontalDivider(
        modifier = Modifier.padding(horizontal = 16.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
    )
}

@Composable
private fun CreatePlaylistDialog(
    title: String,
    onTitleChange: (String) -> Unit,
    creating: Boolean,
    error: String?,
    onDismiss: () -> Unit,
    onCreate: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = { if (!creating) onDismiss() },
        title = { Text("Nueva lista") },
        text = {
            Column {
                OutlinedTextField(
                    value = title,
                    onValueChange = onTitleChange,
                    label = { Text("Nombre") },
                    singleLine = true,
                    enabled = !creating,
                    modifier = Modifier.fillMaxWidth(),
                )
                if (error != null) {
                    Spacer(Modifier.height(8.dp))
                    Text(
                        text = error,
                        color = MaterialTheme.colorScheme.error,
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
            }
        },
        confirmButton = {
            TextButton(
                onClick = onCreate,
                enabled = title.isNotBlank() && !creating,
            ) {
                if (creating) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(16.dp),
                        strokeWidth = 2.dp,
                    )
                } else {
                    Text("Crear")
                }
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss, enabled = !creating) { Text("Cancelar") }
        },
    )
}

@Composable
fun DownloadsTab(
    state: OfflineUiState,
    onPlay: (DownloadItemUi) -> Unit,
    onPlayAll: () -> Unit,
    onRemove: (DownloadItemUi) -> Unit,
    onRetry: (DownloadItemUi) -> Unit,
    onPause: () -> Unit,
    onResume: () -> Unit,
    onRemoveAll: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var showClear by rememberSaveable { mutableStateOf(false) }
    val pending = state.items.filterNot { it.isCompleted }
    val completed = state.completed

    Column(modifier.fillMaxSize()) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = "${completed.size} descargas · ${formatBytes(state.totalBytes)}",
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.weight(1f),
            )
            if (completed.isNotEmpty()) {
                IconButton(onClick = onPlayAll) {
                    Icon(
                        imageVector = Icons.Filled.PlayArrow,
                        contentDescription = "Reproducir descargas",
                        tint = MaterialTheme.colorScheme.primary,
                    )
                }
            }
            if (state.hasPending) {
                TextButton(onClick = if (state.paused) onResume else onPause) {
                    Icon(
                        imageVector = if (state.paused) Icons.Filled.PlayArrow else Icons.Filled.Pause,
                        contentDescription = null,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(Modifier.width(4.dp))
                    Text(if (state.paused) "Reanudar" else "Pausar")
                }
            }
            if (state.items.isNotEmpty()) {
                IconButton(onClick = { showClear = true }) {
                    Icon(Icons.Filled.DeleteOutline, contentDescription = "Borrar todas")
                }
            }
        }

        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(vertical = 8.dp),
        ) {
            if (state.items.isEmpty()) {
                item {
                    EmptyState(
                        "Aún no hay descargas. Usa el icono de descarga en una pista de " +
                            "favoritos, listas o una edición.",
                    )
                }
            }
            if (pending.isNotEmpty()) {
                item { DownloadSectionHeader("En curso") }
                items(items = pending, key = { "pending-${it.recordingId}" }) { item ->
                    DownloadRow(
                        item = item,
                        onPlay = onPlay,
                        onRemove = onRemove,
                        onRetry = onRetry,
                    )
                }
            }
            if (completed.isNotEmpty()) {
                item { DownloadSectionHeader("Disponibles sin conexión") }
                items(items = completed, key = { "done-${it.recordingId}" }) { item ->
                    DownloadRow(
                        item = item,
                        onPlay = onPlay,
                        onRemove = onRemove,
                        onRetry = onRetry,
                    )
                }
            }
        }
    }

    if (showClear) {
        AlertDialog(
            onDismissRequest = { showClear = false },
            title = { Text("Borrar descargas") },
            text = {
                Text(
                    "Se eliminarán ${state.items.size} pistas de este dispositivo. " +
                        "La biblioteca y tus listas no cambian.",
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        onRemoveAll()
                        showClear = false
                    },
                ) { Text("Borrar todo") }
            },
            dismissButton = {
                TextButton(onClick = { showClear = false }) { Text("Cancelar") }
            },
        )
    }
}

@Composable
private fun DownloadSectionHeader(title: String) {
    Text(
        text = title,
        style = MaterialTheme.typography.labelLarge,
        color = MaterialTheme.colorScheme.primary,
        modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 14.dp, bottom = 4.dp),
    )
}

@Composable
private fun DownloadRow(
    item: DownloadItemUi,
    onPlay: (DownloadItemUi) -> Unit,
    onRemove: (DownloadItemUi) -> Unit,
    onRetry: (DownloadItemUi) -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(enabled = item.isCompleted) { onPlay(item) }
            .padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        CoverArt(url = item.artUrl, name = item.title, size = 48.dp, corner = 6.dp)
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f)) {
            Text(
                text = item.title,
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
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
                        formatBytes(item.sizeBytes()),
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
                        color = MaterialTheme.colorScheme.primary,
                    )
                } else {
                    LinearProgressIndicator(
                        modifier = Modifier.fillMaxWidth(),
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
                Text(
                    text = downloadStatusLabel(item),
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        when {
            item.isCompleted -> {
                IconButton(onClick = { onPlay(item) }) {
                    Icon(
                        imageVector = Icons.Filled.PlayArrow,
                        contentDescription = "Reproducir",
                        tint = MaterialTheme.colorScheme.primary,
                    )
                }
                IconButton(onClick = { onRemove(item) }) {
                    Icon(
                        imageVector = Icons.Filled.DeleteOutline,
                        contentDescription = "Quitar descarga",
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }

            item.isFailed || item.isStopped -> {
                IconButton(onClick = { onRetry(item) }) {
                    Icon(
                        imageVector = Icons.Filled.Refresh,
                        contentDescription = "Reintentar",
                        tint = MaterialTheme.colorScheme.primary,
                    )
                }
                IconButton(onClick = { onRemove(item) }) {
                    Icon(
                        imageVector = Icons.Filled.DeleteOutline,
                        contentDescription = "Quitar descarga",
                        tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }

            else -> IconButton(onClick = { onRemove(item) }) {
                Icon(
                    imageVector = Icons.Filled.DeleteOutline,
                    contentDescription = "Cancelar descarga",
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}

private fun DownloadItemUi.sizeBytes(): Long =
    if (contentLength > 0) contentLength else bytesDownloaded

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

@Composable
private fun InlineError(message: String, onRetry: () -> Unit) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(16.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(
            text = message,
            color = MaterialTheme.colorScheme.error,
            style = MaterialTheme.typography.bodySmall,
        )
        TextButton(onClick = onRetry) { Text("Reintentar") }
    }
}
