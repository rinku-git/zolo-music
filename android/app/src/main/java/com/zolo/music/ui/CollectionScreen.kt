package com.zolo.music.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.zolo.music.data.OfflineUiState
import com.zolo.music.data.api.ExploreCollectionDto
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.playback.PlaybackUiState
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.viewmodel.CollectionViewModel
import com.zolo.music.ui.viewmodel.DownloadsViewModel
import com.zolo.music.ui.viewmodel.PlaylistPickerViewModel
import com.zolo.music.ui.viewmodel.PlayerViewModel

@Composable
fun CollectionScreen(
    onBack: () -> Unit,
    viewModel: CollectionViewModel = hiltViewModel(),
    pickerViewModel: PlaylistPickerViewModel = hiltViewModel(),
    downloadsViewModel: DownloadsViewModel = hiltViewModel(),
    playerViewModel: PlayerViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val pickerState by pickerViewModel.state.collectAsStateWithLifecycle()
    val downloadsState by downloadsViewModel.state.collectAsStateWithLifecycle()
    val playbackState = playerViewModel.state.collectAsStateWithLifecycle()
    val currentId by remember {
        derivedStateOf {
            playbackState.value.queue.getOrNull(playbackState.value.currentIndex)?.mediaId
        }
    }
    val isPlaying by remember { derivedStateOf { playbackState.value.isPlaying } }
    val shuffleEnabled by remember { derivedStateOf { playbackState.value.shuffleEnabled } }
    val snackbarHost = remember { SnackbarHostState() }
    val listState = rememberLazyListState()
    val collection = state.collection

    val titleHidden by remember {
        derivedStateOf {
            val layout = listState.layoutInfo
            val header = layout.visibleItemsInfo.firstOrNull { it.key == "collection_header" }
            if (header != null) {
                header.offset + header.size <= layout.viewportStartOffset
            } else {
                listState.firstVisibleItemIndex > 1
            }
        }
    }
    LaunchedEffect(state.message) {
        state.message?.let {
            snackbarHost.showSnackbar(it)
            viewModel.clearMessage()
        }
    }

    Scaffold(
        topBar = {
            ZoloTopBar(
                title = if (titleHidden && collection != null) collection.title else "",
                onBack = onBack,
            )
        },
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        snackbarHost = { SnackbarHost(snackbarHost) },
    ) { padding ->
        Box(Modifier.fillMaxSize().padding(padding)) {
            when {
                state.loading && collection == null -> LoadingBox()
                state.error != null && collection == null ->
                    ErrorBox(state.error.orEmpty(), viewModel::load)
                collection == null -> EmptyState("No se encontró esta colección.")
                else -> CollectionContent(
                    listState = listState,
                    collection = collection,
                    favoriteIds = state.favoriteIds,
                    downloadsState = downloadsState,
                    currentId = currentId,
                    isPlaying = isPlaying,
                    shuffleEnabled = shuffleEnabled,
                    onPlayAll = viewModel::playAll,
                    onTogglePlayback = playerViewModel::toggle,
                    onToggleShuffle = playerViewModel::toggleShuffle,
                    onShuffle = viewModel::shuffle,
                    onPlay = viewModel::play,
                    onToggleFavorite = viewModel::toggleTrackFavorite,
                    onDownload = downloadsViewModel::download,
                    onRemoveDownload = downloadsViewModel::remove,
                    onEnqueue = viewModel::enqueueTrack,
                    onAddToPlaylist = pickerViewModel::open,
                )
            }
        }
    }

    if (pickerState.isOpen) {
        AddRecordingSheet(
            state = pickerState,
            onDismiss = pickerViewModel::dismiss,
            onToggleFavorite = pickerViewModel::toggleFavorite,
            onAddToPlaylist = pickerViewModel::addToPlaylist,
            onCreatePlaylist = pickerViewModel::createPlaylistAndAdd,
        )
    }
}

@Composable
private fun CollectionContent(
    listState: LazyListState,
    collection: ExploreCollectionDto,
    favoriteIds: Set<String>,
    downloadsState: OfflineUiState,
    currentId: String?,
    isPlaying: Boolean,
    shuffleEnabled: Boolean,
    onPlayAll: () -> Unit,
    onTogglePlayback: () -> Unit,
    onToggleShuffle: () -> Unit,
    onShuffle: () -> Unit,
    onPlay: (Int) -> Unit,
    onToggleFavorite: (String) -> Unit,
    onDownload: (RecordingSummaryDto) -> Unit,
    onRemoveDownload: (String) -> Unit,
    onEnqueue: (RecordingSummaryDto) -> Unit,
    onAddToPlaylist: (RecordingSummaryDto) -> Unit,
) {
    val recordings = collection.recordings
    val ids = remember(recordings) { recordings.map { it.id }.toSet() }
    val active = currentId != null && currentId in ids
    val playable = recordings.any { it.hasFile }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        state = listState,
        contentPadding = PaddingValues(bottom = 28.dp),
    ) {
        item(key = "collection_header") {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 20.dp)
                    .padding(top = 8.dp),
            ) {
                Text(
                    text = if (collection.kind == "mood") "ESTADO DE ÁNIMO" else "GÉNERO",
                    style = MaterialTheme.typography.labelSmall,
                    fontWeight = FontWeight.SemiBold,
                    color = ZoloGold,
                )
                Text(
                    text = collection.title,
                    style = MaterialTheme.typography.headlineMedium,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.padding(top = 6.dp),
                )
                Text(
                    text = "${collection.trackCount} ${if (collection.trackCount == 1) "canción" else "canciones"}",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(top = 4.dp),
                )
            }
        }
        item(key = "collection_actions") {
            CollectionActions(
                playable = playable,
                isPlaying = active && isPlaying,
                shuffleActive = active && shuffleEnabled,
                onPlayPause = { if (active) onTogglePlayback() else onPlayAll() },
                onShuffle = { if (active) onToggleShuffle() else onShuffle() },
            )
        }
        if (recordings.isEmpty()) {
            item { EmptyState("No hay canciones en esta colección.") }
        } else {
            itemsIndexed(
                items = recordings,
                key = { _, recording -> "collection_track_${recording.id}" },
            ) { index, recording ->
                val download = downloadsState.itemFor(recording.id)
                RecordingMenuRow(
                    recording = recording,
                    isCurrent = recording.id.isNotBlank() && recording.id == currentId,
                    isFavorite = recording.id in favoriteIds,
                    download = download,
                    onClick = { onPlay(index) },
                    onToggleFavorite = { onToggleFavorite(recording.id) },
                    onToggleDownload = {
                        if (download != null) onRemoveDownload(recording.id) else onDownload(recording)
                    },
                    onEnqueue = { onEnqueue(recording) },
                    onAddToPlaylist = { onAddToPlaylist(recording) },
                )
            }
        }
    }
}

@Composable
private fun CollectionActions(
    playable: Boolean,
    isPlaying: Boolean,
    shuffleActive: Boolean,
    onPlayPause: () -> Unit,
    onShuffle: () -> Unit,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 20.dp, vertical = 12.dp),
    ) {
        Box(
            modifier = Modifier
                .padding(start = 4.dp)
                .size(48.dp)
                .clip(CircleShape)
                .background(ZoloGold)
                .clickable(enabled = playable, onClick = onPlayPause)
                .semantics { contentDescription = if (isPlaying) "Pausar" else "Reproducir" },
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = if (isPlaying) Icons.Filled.Pause else Icons.Filled.PlayArrow,
                contentDescription = null,
                tint = Color.Black,
                modifier = Modifier.size(28.dp),
            )
        }
        Spacer(Modifier.weight(1f))
        IconButton(onClick = onShuffle, enabled = playable) {
            Icon(
                imageVector = Icons.Filled.Shuffle,
                contentDescription = if (shuffleActive) {
                    "Desactivar aleatorio"
                } else {
                    "Reproducir en orden aleatorio"
                },
                tint = if (shuffleActive) ZoloGold else MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}
