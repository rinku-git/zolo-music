package com.zolo.music.ui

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
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.DeleteOutline
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.RemoveCircleOutline
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.zolo.music.data.DownloadItemUi
import com.zolo.music.data.OfflineUiState
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.ui.viewmodel.DownloadsViewModel
import com.zolo.music.ui.viewmodel.PlaylistItemUi
import com.zolo.music.ui.viewmodel.PlaylistUiState
import com.zolo.music.ui.viewmodel.PlaylistViewModel

@Composable
fun PlaylistScreen(
    onBack: () -> Unit,
    viewModel: PlaylistViewModel = hiltViewModel(),
    downloadsViewModel: DownloadsViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val downloadsState by downloadsViewModel.state.collectAsStateWithLifecycle()
    var showRename by rememberSaveable { mutableStateOf(false) }
    var showDelete by rememberSaveable { mutableStateOf(false) }

    LaunchedEffect(state.deleted) {
        if (state.deleted) onBack()
    }

    Column(Modifier.fillMaxSize()) {
        ZoloTopBar(
            title = state.title.ifBlank { "Lista" },
            subtitle = if (state.items.isEmpty()) null else "${state.items.size} pistas",
            onBack = onBack,
            actions = {
                TextButton(
                    onClick = { showRename = true },
                    enabled = state.title.isNotBlank(),
                ) { Text("Renombrar") }
                IconButton(onClick = { showDelete = true }) {
                    Icon(Icons.Filled.DeleteOutline, contentDescription = "Borrar lista")
                }
            },
        )

        when {
            state.loading && state.title.isBlank() -> LoadingBox()
            state.error != null && state.title.isBlank() ->
                ErrorBox(state.error.orEmpty(), viewModel::load)
            else -> PlaylistContent(
                state = state,
                downloadState = downloadsState,
                onPlay = viewModel::play,
                onPlayAll = viewModel::playAll,
                onRemove = viewModel::removeItem,
                onDownload = downloadsViewModel::download,
                onRemoveDownload = { downloadsViewModel.remove(it.recordingId) },
            )
        }
    }

    if (showRename) {
        RenameDialog(
            current = state.title,
            renaming = state.renaming,
            onDismiss = { showRename = false },
            onRename = { title ->
                viewModel.rename(title)
                showRename = false
            },
        )
    }

    if (showDelete) {
        AlertDialog(
            onDismissRequest = { showDelete = false },
            title = { Text("Borrar lista") },
            text = {
                Text(
                    "Se eliminará “${state.title}”. Esta acción no se puede deshacer.",
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        viewModel.delete()
                        showDelete = false
                    },
                ) { Text("Borrar") }
            },
            dismissButton = {
                TextButton(onClick = { showDelete = false }) { Text("Cancelar") }
            },
        )
    }
}

@Composable
private fun PlaylistContent(
    state: PlaylistUiState,
    downloadState: OfflineUiState,
    onPlay: (Int) -> Unit,
    onPlayAll: () -> Unit,
    onRemove: (PlaylistItemUi) -> Unit,
    onDownload: (RecordingSummaryDto) -> Unit,
    onRemoveDownload: (DownloadItemUi) -> Unit,
) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(bottom = 24.dp),
    ) {
        item {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(16.dp),
            ) {
                if (state.description.isNotBlank()) {
                    Text(
                        text = state.description,
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 3,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(Modifier.height(10.dp))
                }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Button(
                        onClick = onPlayAll,
                        enabled = state.items.any { it.recording.hasFile },
                    ) {
                        Icon(
                            imageVector = Icons.Filled.PlayArrow,
                            contentDescription = null,
                            modifier = Modifier.size(18.dp),
                        )
                        Spacer(Modifier.width(6.dp))
                        Text("Reproducir")
                    }
                }
            }
            HorizontalDivider(color = MaterialTheme.colorScheme.outline)
        }

        if (state.items.isEmpty()) {
            item {
                EmptyState("Esta lista está vacía. Añade pistas desde la búsqueda.")
            }
        }

        itemsIndexed(
            items = state.items,
            key = { _, item -> item.id },
        ) { index, item ->
            val download = downloadState.itemFor(item.recording.id)
            RecordingRow(
                recording = item.recording,
                onClick = { onPlay(index) },
                trailing = {
                    if (item.recording.hasFile) {
                        DownloadButton(
                            item = download,
                            onDownload = { onDownload(item.recording) },
                            onRemove = { download?.let(onRemoveDownload) },
                        )
                    }
                    IconButton(onClick = { onRemove(item) }) {
                        Icon(
                            imageVector = Icons.Filled.RemoveCircleOutline,
                            contentDescription = "Quitar de la lista",
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                },
            )
        }

        if (state.error != null) {
            item {
                Text(
                    text = state.error,
                    color = MaterialTheme.colorScheme.error,
                    style = MaterialTheme.typography.bodySmall,
                    modifier = Modifier.padding(16.dp),
                )
            }
        }
    }
}

@Composable
private fun RenameDialog(
    current: String,
    renaming: Boolean,
    onDismiss: () -> Unit,
    onRename: (String) -> Unit,
) {
    var text by remember(current) { mutableStateOf(current) }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Renombrar lista") },
        text = {
            OutlinedTextField(
                value = text,
                onValueChange = { text = it },
                label = { Text("Nombre") },
                singleLine = true,
                enabled = !renaming,
                modifier = Modifier.fillMaxWidth(),
            )
        },
        confirmButton = {
            TextButton(
                onClick = { onRename(text) },
                enabled = text.isNotBlank() && !renaming,
            ) { Text("Guardar") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss, enabled = !renaming) { Text("Cancelar") }
        },
    )
}
