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
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.GraphicEq
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.PlaylistAdd
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.zolo.music.data.DownloadItemUi
import com.zolo.music.data.DownloadTrack
import com.zolo.music.data.OfflineUiState
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.data.api.ReleaseDetailDto
import com.zolo.music.data.api.ReleaseTrackDto
import com.zolo.music.playback.PlaybackUiState
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.viewmodel.DownloadsViewModel
import com.zolo.music.ui.viewmodel.PlayerViewModel
import com.zolo.music.ui.viewmodel.PlaylistPickerViewModel
import com.zolo.music.ui.viewmodel.ReleaseViewModel

/** Nombre visible del tipo de lanzamiento (álbum, sencillo, EP…). */
fun releaseTypeLabel(type: String): String = when (type) {
    "album" -> "Álbum"
    "single" -> "Sencillo"
    "ep" -> "EP"
    "compilation" -> "Recopilatorio"
    "soundtrack" -> "Banda sonora"
    "live" -> "En vivo"
    else -> "Lanzamiento"
}

@Composable
fun ReleaseScreen(
    onBack: () -> Unit,
    onArtistClick: (String) -> Unit,
    viewModel: ReleaseViewModel = hiltViewModel(),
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
    val snackbarHost = remember { SnackbarHostState() }
    val release = state.release
    var confirmRemoveDownloads by remember { mutableStateOf(false) }
    val removeAlbumDownloads: () -> Unit = {
        release?.playableTracks()?.forEach { track ->
            if (downloadsState.itemFor(track.recordingId) != null) {
                downloadsViewModel.remove(track.recordingId)
            }
        }
    }
    val listState = rememberLazyListState()
    val titleHidden by remember {
        derivedStateOf {
            val layout = listState.layoutInfo
            val title = layout.visibleItemsInfo.firstOrNull { it.key == "title" }
            if (title != null) {
                title.offset + title.size <= layout.viewportStartOffset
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
                title = if (titleHidden && release != null) release.title else "",
                onBack = onBack,
                actions = {
                    if (release != null) {
                        AlbumMenu(
                            playable = release.playableTracks().isNotEmpty(),
                            hasArtist = release.albumArtist != null,
                            hasDownloads = downloadsState.items.any { item ->
                                release.playableTracks().any { it.recordingId == item.recordingId }
                            },
                            onEnqueue = viewModel::enqueue,
                            onAddToPlaylist = {
                                pickerViewModel.openBulk(
                                    title = release.title,
                                    subtitle = release.albumArtist?.name.orEmpty(),
                                    recordingIds = release.playableTracks().map { it.recordingId },
                                )
                            },
                            onArtistClick = {
                                release.albumArtist?.let { onArtistClick(it.id) }
                            },
                            onRemoveDownloads = { confirmRemoveDownloads = true },
                        )
                    }
                },
            )
        },
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        snackbarHost = { SnackbarHost(snackbarHost) },
    ) { padding ->
        Box(Modifier.fillMaxSize().padding(padding)) {
            when {
                state.loading && release == null -> LoadingBox()
                state.error != null && release == null ->
                    ErrorBox(state.error.orEmpty(), viewModel::load)
                release == null -> EmptyState("No se encontró este lanzamiento.")
                else -> ReleaseContent(
                    listState = listState,
                    release = release,
                    favorited = state.favorited,
                    favoriteIds = state.favoriteIds,
                    currentId = currentId,
                    isPlaying = isPlaying,
                    shuffleEnabled = shuffleEnabled,
                    downloadState = downloadsState,
                    onPlayAll = viewModel::playAll,
                    onTogglePlayback = playerViewModel::toggle,
                    onToggleShuffle = playerViewModel::toggleShuffle,
                    onRequestRemoveDownloads = { confirmRemoveDownloads = true },
                    onShuffle = viewModel::shuffle,
                    onToggleLibrary = viewModel::toggleLibrary,
                    onArtistClick = onArtistClick,
                    onPlay = viewModel::play,
                    onToggleTrackFavorite = viewModel::toggleTrackFavorite,
                    onDownloadTrack = { downloadsViewModel.download(it) },
                    onRemoveDownload = { downloadsViewModel.remove(it) },
                    onEnqueueTrack = viewModel::enqueueTrack,
                    onAddTrackToPlaylist = { track ->
                        pickerViewModel.open(track.toRecordingSummary(release))
                    },
                )
            }
        }
    }

    if (confirmRemoveDownloads) {
        AlertDialog(
            onDismissRequest = { confirmRemoveDownloads = false },
            title = { Text("Quitar descargas") },
            text = {
                Text(
                    "Este álbum dejará de estar disponible sin conexión. " +
                        "Las descargas en curso también se cancelarán.",
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        confirmRemoveDownloads = false
                        removeAlbumDownloads()
                    },
                ) {
                    Text("Quitar")
                }
            },
            dismissButton = {
                TextButton(onClick = { confirmRemoveDownloads = false }) {
                    Text("Cancelar")
                }
            },
        )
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
private fun ReleaseContent(
    listState: LazyListState,
    release: ReleaseDetailDto,
    favorited: Boolean,
    favoriteIds: Set<String>,
    currentId: String?,
    isPlaying: Boolean,
    shuffleEnabled: Boolean,
    downloadState: OfflineUiState,
    onPlayAll: () -> Unit,
    onTogglePlayback: () -> Unit,
    onToggleShuffle: () -> Unit,
    onRequestRemoveDownloads: () -> Unit,    onShuffle: () -> Unit,
    onToggleLibrary: () -> Unit,
    onArtistClick: (String) -> Unit,
    onPlay: (Int) -> Unit,
    onToggleTrackFavorite: (String) -> Unit,
    onDownloadTrack: (DownloadTrack) -> Unit,
    onRemoveDownload: (String) -> Unit,
    onEnqueueTrack: (ReleaseTrackDto) -> Unit,
    onAddTrackToPlaylist: (ReleaseTrackDto) -> Unit,
) {
    val playable = release.playableTracks()
    val completed = playable.filter { downloadState.itemFor(it.recordingId)?.isCompleted == true }
    val active = playable.count { downloadState.itemFor(it.recordingId)?.isActive == true }
    val allDownloaded = playable.isNotEmpty() && completed.size == playable.size
    val artist = release.albumArtist
    val albumActive = currentId != null && playable.any { it.recordingId == currentId }
    // Multi-disco si el servidor lo detectó o si las pistas traen más de un disco.
    // Las pistas sin disc_no se agrupan como disco 1.
    val multiDisc = release.discCount > 1 ||
        release.tracks.mapNotNull { it.discNo }.distinct().size > 1

    val onToggleDownload: () -> Unit = {
        if (allDownloaded || active > 0) {
            onRequestRemoveDownloads()
        } else {
            playable
                .filter { downloadState.itemFor(it.recordingId)?.isCompleted != true }
                .forEach { onDownloadTrack(it.toDownloadTrack(release)) }
        }
    }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        state = listState,
        contentPadding = PaddingValues(bottom = 24.dp),
    ) {
        item(key = "cover") {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 12.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                CoverArt(
                    url = release.artUrl,
                    name = release.title,
                    size = 232.dp,
                    corner = 20.dp,
                )
            }
        }
        item(key = "title") {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 20.dp, vertical = 16.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Text(
                    text = release.title,
                    style = MaterialTheme.typography.headlineSmall,
                    fontWeight = FontWeight.Bold,
                    textAlign = TextAlign.Center,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                if (artist != null) {
                    Text(
                        text = artist.name,
                        style = MaterialTheme.typography.bodyLarge,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.primary,
                        textAlign = TextAlign.Center,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier
                            .padding(top = 4.dp)
                            .clickable { onArtistClick(artist.id) },
                    )
                }
                Text(
                    text = listOfNotNull(
                        releaseTypeLabel(release.type),
                        release.year?.toString(),
                        if (multiDisc) "${release.discCount} discos" else null,
                        "${release.tracks.size} pistas",
                    ).joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.padding(top = 4.dp),
                )

            }
        }
        item(key = "actions") {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 20.dp, vertical = 12.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                ReleaseActions(
                    playable = playable.isNotEmpty(),
                    favorited = favorited,
                    allDownloaded = allDownloaded,
                    downloading = active > 0,
                    onPlayPause = { if (albumActive) onTogglePlayback() else onPlayAll() },
                    isPlaying = albumActive && isPlaying,
                    onShuffle = { if (albumActive) onToggleShuffle() else onShuffle() },
                    shuffleActive = albumActive && shuffleEnabled,
                    onToggleLibrary = onToggleLibrary,
                    onToggleDownload = onToggleDownload,
                )
                if (active > 0) {
                    Text(
                        text = "Descargando ${completed.size} de ${playable.size}",
                        style = MaterialTheme.typography.labelSmall,
                        color = ZoloGold,
                        modifier = Modifier.padding(top = 8.dp),
                    )
                }
            }
        }

        if (release.tracks.isEmpty()) {
            item { EmptyState("Este lanzamiento no tiene pistas.") }
        }

        itemsIndexed(
            items = release.tracks,
            key = { _, track -> track.id },
        ) { index, track ->
            val download = downloadState.itemFor(track.recordingId)
            val discNo = track.discNo ?: 1
            val showDiscHeader = multiDisc &&
                (index == 0 || (release.tracks[index - 1].discNo ?: 1) != discNo)
            Column {
                if (showDiscHeader) {
                    Text(
                        text = "Disco $discNo",
                        style = MaterialTheme.typography.titleSmall,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 16.dp, bottom = 4.dp),
                    )
                }
                TrackRow(
                    track = track,
                    index = index,
                    isCurrent = track.recordingId.isNotBlank() && track.recordingId == currentId,
                    isFavorite = track.recordingId in favoriteIds,
                    download = download,
                    onClick = { onPlay(index) },
                    onToggleFavorite = { onToggleTrackFavorite(track.recordingId) },
                    onToggleDownload = {
                        if (download != null) {
                            onRemoveDownload(track.recordingId)
                        } else {
                            onDownloadTrack(track.toDownloadTrack(release))
                        }
                    },
                    onEnqueue = { onEnqueueTrack(track) },
                    onAddToPlaylist = { onAddTrackToPlaylist(track) },
                )
            }
        }
    }
}

@Composable
private fun ReleaseActions(
    playable: Boolean,
    favorited: Boolean,
    allDownloaded: Boolean,
    downloading: Boolean,
    isPlaying: Boolean,
    onPlayPause: () -> Unit,
    onShuffle: () -> Unit,
    shuffleActive: Boolean,
    onToggleLibrary: () -> Unit,
    onToggleDownload: () -> Unit,
) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 4.dp),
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
        IconButton(onClick = onToggleLibrary) {
            Icon(
                imageVector = if (favorited) Icons.Filled.Favorite else Icons.Filled.FavoriteBorder,
                contentDescription = if (favorited) {
                    "Quitar de la biblioteca"
                } else {
                    "Guardar en la biblioteca"
                },
                tint = if (favorited) ZoloGold else MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        IconButton(onClick = onToggleDownload, enabled = playable) {
            when {
                downloading -> CircularProgressIndicator(
                    modifier = Modifier.size(22.dp),
                    strokeWidth = 2.dp,
                    color = ZoloGold,
                )
                else -> Icon(
                    imageVector = Icons.Filled.Download,
                    contentDescription = if (allDownloaded) "Quitar descargas" else "Descargar",
                    tint = if (allDownloaded) ZoloGold else MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}

@Composable
private fun AlbumMenu(
    playable: Boolean,
    hasArtist: Boolean,
    hasDownloads: Boolean,
    onEnqueue: () -> Unit,
    onAddToPlaylist: () -> Unit,
    onArtistClick: () -> Unit,
    onRemoveDownloads: () -> Unit,
) {
    var menuOpen by remember { mutableStateOf(false) }

    Box {
        IconButton(onClick = { menuOpen = true }) {
            Icon(
                imageVector = Icons.Filled.MoreVert,
                contentDescription = "Más opciones",
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
            DropdownMenuItem(
                text = { Text("Agregar a la fila") },
                leadingIcon = { Icon(Icons.AutoMirrored.Filled.QueueMusic, contentDescription = null) },
                enabled = playable,
                onClick = {
                    menuOpen = false
                    onEnqueue()
                },
            )
            DropdownMenuItem(
                text = { Text("Agregar a una lista") },
                leadingIcon = { Icon(Icons.Filled.PlaylistAdd, contentDescription = null) },
                enabled = playable,
                onClick = {
                    menuOpen = false
                    onAddToPlaylist()
                },
            )
            if (hasArtist) {
                DropdownMenuItem(
                    text = { Text("Ir al artista") },
                    onClick = {
                        menuOpen = false
                        onArtistClick()
                    },
                )
            }
            if (hasDownloads) {
                DropdownMenuItem(
                    text = { Text("Quitar descargas") },
                    leadingIcon = { Icon(Icons.Filled.Download, contentDescription = null) },
                    onClick = {
                        menuOpen = false
                        onRemoveDownloads()
                    },
                )
            }
        }
    }
}

@Composable
private fun TrackRow(

    track: ReleaseTrackDto,
    index: Int,
    isCurrent: Boolean,
    isFavorite: Boolean,
    download: DownloadItemUi?,
    onClick: () -> Unit,
    onToggleFavorite: () -> Unit,
    onToggleDownload: () -> Unit,
    onEnqueue: () -> Unit,
    onAddToPlaylist: () -> Unit,
) {
    val enabled = track.hasFile
    var menuOpen by remember { mutableStateOf(false) }
    val titleColor = when {
        isCurrent -> ZoloGold
        enabled -> MaterialTheme.colorScheme.onSurface
        else -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f)
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(enabled = enabled, onClick = onClick)
            .padding(start = 16.dp, end = 4.dp, top = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.width(32.dp), contentAlignment = Alignment.Center) {
            if (isCurrent) {
                Icon(
                    imageVector = Icons.Filled.GraphicEq,
                    contentDescription = "Reproduciendo",
                    tint = ZoloGold,
                    modifier = Modifier.size(20.dp),
                )
            } else {
                Text(
                    text = (track.trackNo ?: (index + 1)).toString(),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        Column(Modifier.weight(1f)) {
            Text(
                text = track.title,
                style = MaterialTheme.typography.bodyLarge,
                fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Normal,
                color = titleColor,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            val artists = track.artists.joinToString(", ")
            if (artists.isNotBlank()) {
                Text(
                    text = artists,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        if (isFavorite) {
            Icon(
                imageVector = Icons.Filled.Favorite,
                contentDescription = "Favorita",
                tint = ZoloGold,
                modifier = Modifier.size(16.dp),
            )
            Spacer(Modifier.width(6.dp))
        }
        Text(
            text = formatDuration((track.durationMs ?: 0).toLong()),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Box {
            IconButton(onClick = { menuOpen = true }, enabled = enabled) {
                Icon(
                    imageVector = Icons.Filled.MoreVert,
                    contentDescription = "Opciones de la pista",
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                DropdownMenuItem(
                    text = { Text("Reproducir") },
                    leadingIcon = { Icon(Icons.Filled.PlayArrow, contentDescription = null) },
                    onClick = {
                        menuOpen = false
                        onClick()
                    },
                )
                DropdownMenuItem(
                    text = {
                        Text(if (isFavorite) "Quitar de favoritos" else "Agregar a favoritos")
                    },
                    leadingIcon = {
                        Icon(
                            imageVector = if (isFavorite) Icons.Filled.Favorite else Icons.Filled.FavoriteBorder,
                            contentDescription = null,
                        )
                    },
                    onClick = {
                        menuOpen = false
                        onToggleFavorite()
                    },
                )
                DropdownMenuItem(
                    text = {
                        Text(
                            when {
                                download == null -> "Descargar"
                                download.isActive -> "Cancelar descarga"
                                else -> "Quitar descarga"
                            },
                        )
                    },
                    leadingIcon = { Icon(Icons.Filled.Download, contentDescription = null) },
                    onClick = {
                        menuOpen = false
                        onToggleDownload()
                    },
                )
                DropdownMenuItem(
                    text = { Text("Agregar a la fila") },
                    leadingIcon = { Icon(Icons.AutoMirrored.Filled.QueueMusic, contentDescription = null) },
                    onClick = {
                        menuOpen = false
                        onEnqueue()
                    },
                )
                DropdownMenuItem(
                    text = { Text("Agregar a una lista") },
                    leadingIcon = { Icon(Icons.Filled.PlaylistAdd, contentDescription = null) },
                    onClick = {
                        menuOpen = false
                        onAddToPlaylist()
                    },
                )
            }
        }
    }
}

private fun ReleaseDetailDto.playableTracks(): List<ReleaseTrackDto> =
    tracks.filter { it.hasFile && it.recordingId.isNotBlank() }

private fun ReleaseTrackDto.toRecordingSummary(release: ReleaseDetailDto): RecordingSummaryDto =
    RecordingSummaryDto(
        id = recordingId,
        title = title,
        artists = artists.ifEmpty { listOfNotNull(release.albumArtist?.name) },
        durationMs = durationMs,
        hasFile = hasFile,
        artUrl = release.artUrl,
    )

private fun ReleaseTrackDto.toDownloadTrack(release: ReleaseDetailDto): DownloadTrack =
    DownloadTrack(
        recordingId = recordingId,
        title = title,
        artist = artists.joinToString(", ").ifBlank {
            release.albumArtist?.name.orEmpty()
        }.takeIf { it.isNotBlank() },
        artUrl = release.artUrl,
        durationMs = durationMs?.toLong(),
    )
