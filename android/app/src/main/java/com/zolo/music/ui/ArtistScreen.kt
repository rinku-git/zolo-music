package com.zolo.music.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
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
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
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
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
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
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil3.compose.SubcomposeAsyncImage
import com.zolo.music.data.DownloadItemUi
import com.zolo.music.data.DownloadTrack
import com.zolo.music.data.OfflineUiState
import com.zolo.music.data.api.ArtistDetailDto
import com.zolo.music.data.api.ArtistPopularTrackDto
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.data.api.ReleaseDto
import com.zolo.music.playback.PlaybackUiState
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.viewmodel.ArtistViewModel
import com.zolo.music.ui.viewmodel.DownloadsViewModel
import com.zolo.music.ui.viewmodel.PlayerViewModel
import com.zolo.music.ui.viewmodel.PlaylistPickerViewModel

private val GridGap = 14.dp
private val ReleaseTypeOrder = listOf("album", "single", "ep", "compilation", "soundtrack", "live", "other")

@Composable
fun ArtistScreen(
    onBack: () -> Unit,
    onReleaseClick: (String) -> Unit,
    viewModel: ArtistViewModel = hiltViewModel(),
    downloadsViewModel: DownloadsViewModel = hiltViewModel(),
    pickerViewModel: PlaylistPickerViewModel = hiltViewModel(),
    playerViewModel: PlayerViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val downloadsState by downloadsViewModel.state.collectAsStateWithLifecycle()
    val pickerState by pickerViewModel.state.collectAsStateWithLifecycle()
    val playback by playerViewModel.state.collectAsStateWithLifecycle()
    val snackbarHost = remember { SnackbarHostState() }
    val listState = rememberLazyListState()
    val artist = state.artist

    val titleHidden by remember {
        derivedStateOf {
            val layout = listState.layoutInfo
            val hero = layout.visibleItemsInfo.firstOrNull { it.key == "hero" }
            if (hero != null) {
                hero.offset + hero.size <= layout.viewportStartOffset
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
                title = if (titleHidden && artist != null) artist.name else "",
                onBack = onBack,
                actions = {
                    if (artist != null) {
                        ArtistMenu(
                            playable = state.popular.any { it.hasFile },
                            onEnqueueAll = viewModel::enqueueAll,
                            onShuffle = viewModel::shuffle,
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
                state.loading && artist == null -> LoadingBox()
                state.error != null && artist == null ->
                    ErrorBox(state.error.orEmpty(), viewModel::load)
                artist == null -> EmptyState("No se encontró el artista.")
                else -> ArtistContent(
                    listState = listState,
                    artist = artist,
                    popular = state.popular,
                    selectedType = state.selectedType,
                    following = state.following,
                    onToggleFollow = viewModel::toggleFollow,
                    favoriteIds = state.favoriteIds,
                    downloadsState = downloadsState,
                    playback = playback,
                    onSelectType = viewModel::selectType,
                    onPlayAll = viewModel::playAll,
                    onTogglePlayback = playerViewModel::toggle,
                    onToggleShuffle = playerViewModel::toggleShuffle,
                    onShuffle = viewModel::shuffle,
                    onPlayPopular = viewModel::play,
                    onToggleTrackFavorite = viewModel::toggleTrackFavorite,
                    onDownloadTrack = { downloadsViewModel.download(it.toDownloadTrack(artist)) },
                    onRemoveDownload = downloadsViewModel::remove,
                    onEnqueueTrack = viewModel::enqueueTrack,
                    onAddTrackToPlaylist = { track ->
                        pickerViewModel.open(track.toRecordingSummary(artist))
                    },
                    onReleaseClick = onReleaseClick,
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
private fun ArtistContent(
    listState: LazyListState,
    artist: ArtistDetailDto,
    popular: List<ArtistPopularTrackDto>,
    selectedType: String?,
    following: Boolean,
    onToggleFollow: () -> Unit,
    favoriteIds: Set<String>,
    downloadsState: OfflineUiState,
    playback: PlaybackUiState,
    onSelectType: (String?) -> Unit,
    onPlayAll: () -> Unit,
    onTogglePlayback: () -> Unit,
    onToggleShuffle: () -> Unit,
    onShuffle: () -> Unit,
    onPlayPopular: (Int) -> Unit,
    onToggleTrackFavorite: (String) -> Unit,
    onDownloadTrack: (ArtistPopularTrackDto) -> Unit,
    onRemoveDownload: (String) -> Unit,
    onEnqueueTrack: (ArtistPopularTrackDto) -> Unit,
    onAddTrackToPlaylist: (ArtistPopularTrackDto) -> Unit,
    onReleaseClick: (String) -> Unit,
) {
    val popularIds = remember(popular) { popular.map { it.recordingId }.toSet() }
    val currentId = playback.queue.getOrNull(playback.currentIndex)?.mediaId
    val artistActive = currentId != null && currentId in popularIds
    val playable = popular.any { it.hasFile }

    val sortedReleases = remember(artist.releases) {
        artist.releases.sortedWith(
            compareBy<ReleaseDto> { it.year == null }
                .thenByDescending { it.year ?: Int.MIN_VALUE }
                .thenBy { it.title.lowercase() },
        )
    }
    val presentTypes = remember(sortedReleases) {
        ReleaseTypeOrder.filter { type -> sortedReleases.any { it.type == type } }
    }
    val filteredReleases = remember(sortedReleases, selectedType) {
        if (selectedType == null) sortedReleases else sortedReleases.filter { it.type == selectedType }
    }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        state = listState,
        contentPadding = PaddingValues(bottom = 28.dp),
    ) {
        item(key = "hero") {
            Column(
                modifier = Modifier.fillMaxWidth(),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Box(
                    modifier = Modifier.size(280.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Canvas(Modifier.fillMaxSize()) {
                        drawCircle(
                            brush = Brush.radialGradient(
                                colors = listOf(
                                    ZoloGold.copy(alpha = 0.22f),
                                    ZoloGold.copy(alpha = 0.07f),
                                    Color.Transparent,
                                ),
                                radius = size.minDimension * 0.5f,
                            ),
                            radius = size.minDimension * 0.5f,
                        )
                    }
                    ArtistAvatar(
                        url = artist.artUrlFull ?: artist.artUrl,
                        name = artist.name,
                        size = 204.dp,
                    )
                }
                Text(
                    text = artist.name,
                    style = MaterialTheme.typography.headlineSmall,
                    fontWeight = FontWeight.Bold,
                    textAlign = TextAlign.Center,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier
                        .padding(horizontal = 24.dp)
                        .padding(top = 2.dp),
                )
                val trackCount = artist.trackCount ?: artist.releases.sumOf { it.trackCount }
                val releaseCount = artist.releases.size
                val meta = listOf(
                    "$trackCount ${if (trackCount == 1) "canción" else "canciones"}",
                    "$releaseCount ${if (releaseCount == 1) "lanzamiento" else "lanzamientos"}",
                ).joinToString(" · ")
                Text(
                    text = meta,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.padding(top = 6.dp, start = 20.dp, end = 20.dp),
                )
            }
        }

        item(key = "actions") {
            ArtistActions(
                playable = playable,
                isPlaying = artistActive && playback.isPlaying,
                shuffleActive = artistActive && playback.shuffleEnabled,
                following = following,
                onPlayPause = { if (artistActive) onTogglePlayback() else onPlayAll() },
                onShuffle = { if (artistActive) onToggleShuffle() else onShuffle() },
                onToggleFollow = onToggleFollow,
            )
        }

        if (popular.isNotEmpty()) {
            item(key = "popular_title") { ArtistSectionTitle("Populares") }
            itemsIndexed(
                items = popular,
                key = { _, track -> "popular_${track.recordingId}" },
            ) { index, track ->
                val download = downloadsState.itemFor(track.recordingId)
                PopularTrackRow(
                    artist = artist,
                    track = track,
                    index = index,
                    isCurrent = track.recordingId.isNotBlank() && track.recordingId == currentId,
                    isFavorite = track.recordingId in favoriteIds,
                    download = download,
                    onClick = { onPlayPopular(index) },
                    onToggleFavorite = { onToggleTrackFavorite(track.recordingId) },
                    onToggleDownload = {
                        if (download != null) onRemoveDownload(track.recordingId) else onDownloadTrack(track)
                    },
                    onEnqueue = { onEnqueueTrack(track) },
                    onAddToPlaylist = { onAddTrackToPlaylist(track) },
                )
            }
        }

        item(key = "discography_title") { ArtistSectionTitle("Discografía") }

        if (presentTypes.size > 1) {
            item(key = "discography_chips") {
                LazyRow(
                    contentPadding = PaddingValues(horizontal = 20.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    modifier = Modifier.padding(bottom = 14.dp),
                ) {
                    item(key = "chip_all") {
                        TypeChip(
                            label = "Todo",
                            selected = selectedType == null,
                            onClick = { onSelectType(null) },
                        )
                    }
                    items(items = presentTypes, key = { it }) { type ->
                        TypeChip(
                            label = releaseTypeLabel(type),
                            selected = selectedType == type,
                            onClick = { onSelectType(type) },
                        )
                    }
                }
            }
        }

        if (filteredReleases.isEmpty()) {
            item { EmptyState("Este artista no tiene lanzamientos publicados.") }
        } else {
            items(
                items = filteredReleases.chunked(2),
                key = { row -> row.joinToString("|") { it.id } },
            ) { rowReleases ->
                Column {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 20.dp),
                        horizontalArrangement = Arrangement.spacedBy(GridGap),
                    ) {
                        rowReleases.forEach { release ->
                            ReleaseGridCard(
                                release = release,
                                modifier = Modifier.weight(1f),
                                onClick = { onReleaseClick(release.id) },
                            )
                        }
                        if (rowReleases.size == 1) {
                            Spacer(Modifier.weight(1f))
                        }
                    }
                    Spacer(Modifier.height(18.dp))
                }
            }
        }
    }
}

@Composable
private fun ArtistAvatar(url: String?, name: String, size: Dp) {
    val shape = CircleShape
    Box(
        modifier = Modifier
            .size(size)
            .clip(shape)
            .background(MaterialTheme.colorScheme.surfaceVariant)
            .border(2.dp, ZoloGold.copy(alpha = 0.9f), shape),
        contentAlignment = Alignment.Center,
    ) {
        val fallback = initialsOf(name)
        if (url.isNullOrBlank()) {
            AvatarInitials(text = fallback, size = size)
        } else {
            SubcomposeAsyncImage(
                model = url,
                contentDescription = name,
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize(),
                loading = { AvatarInitials(text = fallback, size = size) },
                error = { AvatarInitials(text = fallback, size = size) },
            )
        }
    }
}

@Composable
private fun AvatarInitials(text: String, size: Dp) {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Text(
            text = text,
            color = ZoloGold,
            fontWeight = FontWeight.Bold,
            fontSize = (size.value / 3f).sp,
        )
    }
}

private fun initialsOf(name: String): String {
    val parts = name.trim().split(Regex("\\s+")).filter { it.isNotBlank() }
    if (parts.isEmpty()) return "♪"
    return parts.take(2)
        .mapNotNull { it.firstOrNull()?.uppercaseChar() }
        .joinToString("")
        .ifBlank { "♪" }
}

@Composable
private fun ArtistSectionTitle(title: String) {
    Text(
        text = title,
        style = MaterialTheme.typography.titleLarge,
        fontWeight = FontWeight.Bold,
        modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 22.dp, bottom = 10.dp),
    )
}

@Composable
private fun ArtistActions(
    playable: Boolean,
    isPlaying: Boolean,
    shuffleActive: Boolean,
    following: Boolean,
    onPlayPause: () -> Unit,
    onShuffle: () -> Unit,
    onToggleFollow: () -> Unit,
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
        IconButton(onClick = onToggleFollow) {
            Icon(
                imageVector = if (following) Icons.Filled.Favorite else Icons.Filled.FavoriteBorder,
                contentDescription = if (following) "Dejar de seguir" else "Seguir artista",
                tint = if (following) ZoloGold else MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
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

@Composable
private fun ArtistMenu(
    playable: Boolean,
    onEnqueueAll: () -> Unit,
    onShuffle: () -> Unit,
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
                text = { Text("Agregar todo a la fila") },
                leadingIcon = { Icon(Icons.AutoMirrored.Filled.QueueMusic, contentDescription = null) },
                enabled = playable,
                onClick = {
                    menuOpen = false
                    onEnqueueAll()
                },
            )
            DropdownMenuItem(
                text = { Text("Aleatorio") },
                leadingIcon = { Icon(Icons.Filled.Shuffle, contentDescription = null) },
                enabled = playable,
                onClick = {
                    menuOpen = false
                    onShuffle()
                },
            )
        }
    }
}

@Composable
private fun TypeChip(label: String, selected: Boolean, onClick: () -> Unit) {
    val shape = RoundedCornerShape(50)
    Box(
        modifier = Modifier
            .clip(shape)
            .background(if (selected) ZoloGold else MaterialTheme.colorScheme.surfaceVariant)
            .border(
                width = 1.dp,
                color = if (selected) ZoloGold else MaterialTheme.colorScheme.outline.copy(alpha = 0.6f),
                shape = shape,
            )
            .clickable(onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 7.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelLarge,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
            color = if (selected) Color.Black else MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun ReleaseGridCard(
    release: ReleaseDto,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    Column(modifier = modifier.clickable(onClick = onClick)) {
        BoxWithConstraints(Modifier.fillMaxWidth()) {
            CoverArt(
                url = release.artUrl,
                name = release.title,
                size = maxWidth,
                corner = 12.dp,
            )
        }
        Spacer(Modifier.height(8.dp))
        Text(
            text = release.title,
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Text(
            text = listOfNotNull(
                release.year?.toString(),
                releaseTypeLabel(release.type),
            ).joinToString(" · "),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun PopularTrackRow(
    artist: ArtistDetailDto,
    track: ArtistPopularTrackDto,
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
            .padding(start = 14.dp, end = 4.dp, top = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.width(34.dp), contentAlignment = Alignment.Center) {
            if (isCurrent) {
                Icon(
                    imageVector = Icons.Filled.GraphicEq,
                    contentDescription = "Reproduciendo",
                    tint = ZoloGold,
                    modifier = Modifier.size(20.dp),
                )
            } else {
                Text(
                    text = (index + 1).toString(),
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
            Text(
                text = track.artists.joinToString(", ").ifBlank { artist.name },
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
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

private fun ArtistPopularTrackDto.toRecordingSummary(artist: ArtistDetailDto): RecordingSummaryDto =
    RecordingSummaryDto(
        id = recordingId,
        title = title,
        artists = artists.ifEmpty { listOf(artist.name) },
        durationMs = durationMs,
        hasFile = hasFile,
        artUrl = artUrl ?: artist.artUrl,
    )

private fun ArtistPopularTrackDto.toDownloadTrack(artist: ArtistDetailDto): DownloadTrack =
    DownloadTrack(
        recordingId = recordingId,
        title = title,
        artist = artists.joinToString(", ").ifBlank { artist.name }.takeIf { it.isNotBlank() },
        artUrl = artUrl ?: artist.artUrl,
        durationMs = durationMs?.toLong(),
    )
