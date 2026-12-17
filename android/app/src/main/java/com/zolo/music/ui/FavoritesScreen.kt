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
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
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
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.zolo.music.data.OfflineUiState
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.playback.PlaybackUiState
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.viewmodel.DownloadsViewModel
import com.zolo.music.ui.viewmodel.LibraryViewModel
import com.zolo.music.ui.viewmodel.PlayerViewModel
import com.zolo.music.ui.viewmodel.PlaylistPickerViewModel

@Composable
fun FavoritesScreen(
    onBack: () -> Unit,
    viewModel: LibraryViewModel = hiltViewModel(),
    downloadsViewModel: DownloadsViewModel = hiltViewModel(),
    pickerViewModel: PlaylistPickerViewModel = hiltViewModel(),
    playerViewModel: PlayerViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val downloadsState by downloadsViewModel.state.collectAsStateWithLifecycle()
    val pickerState by pickerViewModel.state.collectAsStateWithLifecycle()
    val playbackState = playerViewModel.state.collectAsStateWithLifecycle()
    val currentId by remember {
        derivedStateOf {
            playbackState.value.queue.getOrNull(playbackState.value.currentIndex)?.mediaId
        }
    }
    val isPlaying by remember { derivedStateOf { playbackState.value.isPlaying } }
    val shuffleEnabled by remember { derivedStateOf { playbackState.value.shuffleEnabled } }
    val listState = rememberLazyListState()

    val titleHidden by remember {
        derivedStateOf {
            val layout = listState.layoutInfo
            val header = layout.visibleItemsInfo.firstOrNull { it.key == "favorites_header" }
            if (header != null) {
                header.offset + header.size <= layout.viewportStartOffset
            } else {
                listState.firstVisibleItemIndex > 1
            }
        }
    }

    Scaffold(
        topBar = {
            ZoloTopBar(
                title = if (titleHidden) "Canciones que te gustan" else "",
                onBack = onBack,
            )
        },
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
    ) { padding ->
        Box(Modifier.fillMaxSize().padding(padding)) {
            when {
                state.favoritesLoading && state.favorites.isEmpty() -> LoadingBox()
                state.favoritesError != null && state.favorites.isEmpty() ->
                    ErrorBox(state.favoritesError.orEmpty()) {
                        viewModel.loadFavorites(force = true)
                    }
                else -> FavoritesContent(
                    listState = listState,
                    favorites = state.favorites,
                    downloadsState = downloadsState,
                    currentId = currentId,
                    isPlaying = isPlaying,
                    shuffleEnabled = shuffleEnabled,
                    onPlay = viewModel::playFavorite,
                    onPlayAll = viewModel::playFavoritesAll,
                    onShuffle = viewModel::shuffleFavorites,
                    onTogglePlayback = playerViewModel::toggle,
                    onToggleShuffle = playerViewModel::toggleShuffle,
                    onToggleFavorite = viewModel::removeFavorite,
                    onDownload = downloadsViewModel::download,
                    onRemoveDownload = downloadsViewModel::remove,
                    onEnqueue = viewModel::enqueueFavorite,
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
private fun FavoritesContent(
    listState: androidx.compose.foundation.lazy.LazyListState,
    favorites: List<RecordingSummaryDto>,
    downloadsState: OfflineUiState,
    currentId: String?,
    isPlaying: Boolean,
    shuffleEnabled: Boolean,
    onPlay: (Int) -> Unit,
    onPlayAll: () -> Unit,
    onShuffle: () -> Unit,
    onTogglePlayback: () -> Unit,
    onToggleShuffle: () -> Unit,
    onToggleFavorite: (RecordingSummaryDto) -> Unit,
    onDownload: (RecordingSummaryDto) -> Unit,
    onRemoveDownload: (String) -> Unit,
    onEnqueue: (RecordingSummaryDto) -> Unit,
    onAddToPlaylist: (RecordingSummaryDto) -> Unit,
) {
    val ids = remember(favorites) { favorites.map { it.id }.toSet() }
    val active = currentId != null && currentId in ids
    val playable = favorites.any { it.hasFile }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        state = listState,
        contentPadding = PaddingValues(bottom = 28.dp),
    ) {
        item(key = "favorites_header") {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 20.dp)
                    .padding(top = 8.dp),
            ) {
                Text(
                    text = "TUS FAVORITOS",
                    style = MaterialTheme.typography.labelSmall,
                    fontWeight = FontWeight.SemiBold,
                    color = ZoloGold,
                )
                Text(
                    text = "Canciones que te gustan",
                    style = MaterialTheme.typography.headlineMedium,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.padding(top = 6.dp),
                )
                Text(
                    text = "${favorites.size} ${if (favorites.size == 1) "canción" else "canciones"}",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(top = 4.dp),
                )
                FavoritesActions(
                    playable = playable,
                    isPlaying = active && isPlaying,
                    shuffleActive = active && shuffleEnabled,
                    onPlayPause = { if (active) onTogglePlayback() else onPlayAll() },
                    onShuffle = { if (active) onToggleShuffle() else onShuffle() },
                )
            }
        }
        if (favorites.isEmpty()) {
            item { EmptyState("Aún no tienes favoritos. Toca el corazón en una pista para guardarla aquí.") }
        } else {
            itemsIndexed(
                items = favorites,
                key = { _, recording -> recording.id },
            ) { index, recording ->
                val download = downloadsState.itemFor(recording.id)
                RecordingMenuRow(
                    recording = recording,
                    isCurrent = recording.id == currentId,
                    isFavorite = true,
                    download = download,
                    onClick = { onPlay(index) },
                    onToggleFavorite = { onToggleFavorite(recording) },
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
private fun FavoritesActions(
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
            .padding(vertical = 12.dp),
    ) {
        Box(
            modifier = Modifier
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
