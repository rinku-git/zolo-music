package com.zolo.music.ui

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
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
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
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil3.compose.AsyncImage
import com.zolo.music.data.OfflineUiState
import com.zolo.music.data.api.ArtistDto
import com.zolo.music.data.api.GenreCardDto
import com.zolo.music.data.api.MoodDto
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.data.api.ReleaseDto
import com.zolo.music.playback.PlaybackUiState
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.theme.ZoloGraphite
import com.zolo.music.ui.viewmodel.DownloadsViewModel
import com.zolo.music.ui.viewmodel.PlayerViewModel
import com.zolo.music.ui.viewmodel.PlaylistPickerViewModel
import com.zolo.music.ui.viewmodel.SearchFilter
import com.zolo.music.ui.viewmodel.SearchUiState
import com.zolo.music.ui.viewmodel.SearchViewModel

private val GridGap = 14.dp

@Composable
fun SearchScreen(
    onArtistClick: (String) -> Unit,
    onReleaseClick: (String) -> Unit,
    onCollectionClick: (kind: String, id: String) -> Unit,
    viewModel: SearchViewModel = hiltViewModel(),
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
    val focusManager = LocalFocusManager.current
    val snackbarHost = remember { SnackbarHostState() }

    LaunchedEffect(state.message) {
        state.message?.let {
            snackbarHost.showSnackbar(it)
            viewModel.clearMessage()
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

    Scaffold(
        modifier = Modifier.fillMaxSize(),
        containerColor = ZoloGraphite,
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        snackbarHost = { SnackbarHost(snackbarHost) },
    ) { padding ->
        Column(Modifier.fillMaxSize().padding(padding)) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .statusBarsPadding(),
            ) {
                Text(
                    text = "Buscar",
                    style = MaterialTheme.typography.headlineMedium,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 10.dp, bottom = 10.dp),
                )
                OutlinedTextField(
                    value = state.query,
                    onValueChange = viewModel::onQueryChange,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 20.dp),
                    placeholder = { Text("¿Qué quieres escuchar?") },
                    leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
                    trailingIcon = {
                        if (state.query.isNotEmpty()) {
                            IconButton(onClick = { viewModel.onQueryChange("") }) {
                                Icon(Icons.Filled.Close, contentDescription = "Limpiar")
                            }
                        }
                    },
                    singleLine = true,
                    shape = RoundedCornerShape(28.dp),
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                    keyboardActions = KeyboardActions(onSearch = { focusManager.clearFocus() }),
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedContainerColor = MaterialTheme.colorScheme.surface,
                        unfocusedContainerColor = MaterialTheme.colorScheme.surface,
                        focusedBorderColor = ZoloGold,
                        unfocusedBorderColor = Color.Transparent,
                        cursorColor = ZoloGold,
                        focusedLeadingIconColor = MaterialTheme.colorScheme.onSurfaceVariant,
                        unfocusedLeadingIconColor = MaterialTheme.colorScheme.onSurfaceVariant,
                        focusedTrailingIconColor = MaterialTheme.colorScheme.onSurfaceVariant,
                        unfocusedTrailingIconColor = MaterialTheme.colorScheme.onSurfaceVariant,
                    ),
                )
                if (state.loading) {
                    LinearProgressIndicator(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 20.dp, vertical = 8.dp),
                        color = ZoloGold,
                    )
                } else {
                    Spacer(Modifier.height(14.dp))
                }
            }

            Box(Modifier.weight(1f)) {
                if (state.query.isBlank()) {
                    ExploreContent(
                        state = state,
                        onRetry = viewModel::loadExplore,
                        onGenreClick = { onCollectionClick("genre", it.id) },
                        onMoodClick = { onCollectionClick("mood", it.id) },
                    )
                } else {
                    SearchResultsContent(
                        state = state,
                        currentId = currentId,
                        downloadsState = downloadsState,
                        onFilterChange = viewModel::onFilterChange,
                        onRetry = viewModel::retry,
                        onArtistClick = onArtistClick,
                        onReleaseClick = onReleaseClick,
                        onPlayRecording = viewModel::playRecording,
                        onToggleFavorite = viewModel::toggleTrackFavorite,
                        onDownload = downloadsViewModel::download,
                        onRemoveDownload = { downloadsViewModel.remove(it) },
                        onEnqueue = viewModel::enqueueTrack,
                        onAddToPlaylist = pickerViewModel::open,
                    )
                }
            }
        }
    }
}

// ---------------------------------------------------------------------------
// Explorar: géneros y estados de ánimo
// ---------------------------------------------------------------------------

@Composable
private fun ExploreContent(
    state: SearchUiState,
    onRetry: () -> Unit,
    onGenreClick: (GenreCardDto) -> Unit,
    onMoodClick: (MoodDto) -> Unit,
) {
    when {
        state.exploreLoading && state.genres.isEmpty() && state.moods.isEmpty() -> ExploreSkeleton()

        state.exploreError != null && state.genres.isEmpty() && state.moods.isEmpty() -> Box(
            Modifier.padding(horizontal = 20.dp),
        ) {
            ErrorBox(state.exploreError.orEmpty(), onRetry)
        }

        state.genres.isEmpty() && state.moods.isEmpty() -> EmptyState(
            "Aún no hay géneros en tu catálogo. Sube música con etiqueta de género.",
        )

        else -> LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(bottom = 24.dp),
        ) {
            if (state.genres.isNotEmpty()) {
                item(key = "genres_title") { ExploreSectionTitle("Géneros") }
                items(
                    items = state.genres.chunked(2),
                    key = { row -> row.joinToString("|") { it.id } },
                ) { rowGenres ->
                    Column {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 20.dp),
                            horizontalArrangement = Arrangement.spacedBy(GridGap),
                        ) {
                            rowGenres.forEach { genre ->
                                GenreCard(
                                    genre = genre,
                                    modifier = Modifier.weight(1f),
                                    onClick = { onGenreClick(genre) },
                                )
                            }
                            if (rowGenres.size == 1) {
                                Spacer(Modifier.weight(1f))
                            }
                        }
                        Spacer(Modifier.height(GridGap))
                    }
                }
            }
            if (state.moods.isNotEmpty()) {
                item(key = "moods_title") { ExploreSectionTitle("Estados de ánimo") }
                item(key = "moods_rail") {
                    LazyRow(
                        contentPadding = PaddingValues(horizontal = 20.dp),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        itemsIndexed(items = state.moods, key = { _, mood -> mood.id }) { index, mood ->
                            MoodCard(mood = mood, index = index, onClick = { onMoodClick(mood) })
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ExploreSectionTitle(title: String) {
    Text(
        text = title,
        style = MaterialTheme.typography.titleLarge,
        fontWeight = FontWeight.Bold,
        modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 10.dp, bottom = 12.dp),
    )
}

@Composable
private fun ExploreSkeleton() {
    LazyColumn(contentPadding = PaddingValues(bottom = 24.dp)) {
        item {
            Box(
                Modifier
                    .padding(start = 20.dp, top = 10.dp)
                    .width(120.dp)
                    .height(24.dp)
                    .clip(RoundedCornerShape(8.dp))
                    .background(MaterialTheme.colorScheme.surface),
            )
        }
        items(2) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 20.dp, vertical = 7.dp),
                horizontalArrangement = Arrangement.spacedBy(GridGap),
            ) {
                repeat(2) {
                    Box(
                        Modifier
                            .weight(1f)
                            .aspectRatio(1.55f)
                            .clip(RoundedCornerShape(16.dp))
                            .background(MaterialTheme.colorScheme.surface),
                    )
                }
            }
        }
    }
}

@Composable
private fun GenreCard(
    genre: GenreCardDto,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    val shape = RoundedCornerShape(16.dp)
    val request = rememberZoloImageRequest(genre.artUrl)
    var failed by remember(request) { mutableStateOf(false) }
    Box(
        modifier = modifier
            .aspectRatio(1.55f)
            .clip(shape)
            .background(MaterialTheme.colorScheme.surfaceVariant)
            .clickable(onClick = onClick),
    ) {
        if (request == null || failed) {
            Box(
                Modifier
                    .matchParentSize()
                    .background(Brush.linearGradient(listOf(Color(0xFF2A2208), ZoloGraphite))),
            )
            ZoloWaveMark(
                modifier = Modifier
                    .align(Alignment.Center)
                    .size(width = 42.dp, height = 32.dp),
            )
        } else {
            AsyncImage(
                model = request,
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = Modifier.matchParentSize(),
                onError = { failed = true },
            )
        }
        Box(
            Modifier
                .matchParentSize()
                .background(
                    Brush.verticalGradient(
                        listOf(Color.Transparent, Color(0xCC0A0A0A), Color(0xF20A0A0A)),
                    ),
                ),
        )
        Column(
            modifier = Modifier
                .align(Alignment.BottomStart)
                .padding(12.dp),
        ) {
            Text(
                text = genre.name,
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.Bold,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = "${genre.trackCount} ${if (genre.trackCount == 1) "canción" else "canciones"}",
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

private val MoodGradients = listOf(
    listOf(Color(0xFF4A3A0B), Color(0xFF1B1606)),
    listOf(Color(0xFF4B2D12), Color(0xFF1D1208)),
    listOf(Color(0xFF3B3A16), Color(0xFF15150A)),
    listOf(Color(0xFF2F3A33), Color(0xFF101512)),
    listOf(Color(0xFF3C2A2A), Color(0xFF171010)),
    listOf(Color(0xFF2E3344), Color(0xFF11141C)),
)

@Composable
private fun MoodCard(mood: MoodDto, index: Int, onClick: () -> Unit) {
    val shape = RoundedCornerShape(16.dp)
    val gradient = MoodGradients[index % MoodGradients.size]
    Box(
        modifier = Modifier
            .width(152.dp)
            .height(86.dp)
            .clip(shape)
            .background(Brush.linearGradient(gradient))
            .border(1.dp, Color.White.copy(alpha = 0.08f), shape)
            .clickable(onClick = onClick)
            .padding(12.dp),
    ) {
        ZoloWaveMark(
            modifier = Modifier
                .align(Alignment.TopStart)
                .size(width = 22.dp, height = 16.dp),
        )
        Text(
            text = mood.label,
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.Bold,
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.align(Alignment.BottomStart),
        )
    }
}

// ---------------------------------------------------------------------------
// Resultados de búsqueda
// ---------------------------------------------------------------------------

@Composable
private fun SearchResultsContent(
    state: SearchUiState,
    currentId: String?,
    downloadsState: OfflineUiState,
    onFilterChange: (SearchFilter) -> Unit,
    onRetry: () -> Unit,
    onArtistClick: (String) -> Unit,
    onReleaseClick: (String) -> Unit,
    onPlayRecording: (Int) -> Unit,
    onToggleFavorite: (String) -> Unit,
    onDownload: (RecordingSummaryDto) -> Unit,
    onRemoveDownload: (String) -> Unit,
    onEnqueue: (RecordingSummaryDto) -> Unit,
    onAddToPlaylist: (RecordingSummaryDto) -> Unit,
) {
    val releaseRows = remember(state.releases) { state.releases.chunked(2) }
    val recordingRow: @Composable (Int, RecordingSummaryDto) -> Unit = { index, recording ->
        val download = downloadsState.itemFor(recording.id)
        RecordingMenuRow(
            recording = recording,
            isCurrent = recording.id.isNotBlank() && recording.id == currentId,
            isFavorite = recording.id in state.favoriteIds,
            download = download,
            onClick = { onPlayRecording(index) },
            onToggleFavorite = { onToggleFavorite(recording.id) },
            onToggleDownload = {
                if (download != null) onRemoveDownload(recording.id) else onDownload(recording)
            },
            onEnqueue = { onEnqueue(recording) },
            onAddToPlaylist = { onAddToPlaylist(recording) },
        )
    }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(bottom = 24.dp),
    ) {
        item(key = "filters") {
            LazyRow(
                contentPadding = PaddingValues(horizontal = 20.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                modifier = Modifier.padding(bottom = 10.dp),
            ) {
                items(items = SearchFilter.entries, key = { it.name }) { filter ->
                    FilterChipPill(
                        label = filter.label,
                        selected = filter == state.filter,
                        onClick = { onFilterChange(filter) },
                    )
                }
            }
        }

        if (state.error != null) {
            item {
                Box(Modifier.padding(horizontal = 20.dp)) {
                    ErrorBox(state.error.orEmpty(), onRetry)
                }
            }
        } else if (state.finished && state.isEmpty) {
            item { EmptyState("Sin resultados para “${state.query.trim()}”.") }
        } else if (state.loading && state.isEmpty) {
            items(6, key = { "skeleton_$it" }) { SearchRowSkeleton() }
        } else {
            when (state.filter) {
                SearchFilter.ALL -> {
                    if (state.artists.isNotEmpty()) {
                        item(key = "artists_header") { SearchSectionTitle("Artistas") }
                        item(key = "artists_rail") {
                            LazyRow(
                                contentPadding = PaddingValues(horizontal = 20.dp),
                                horizontalArrangement = Arrangement.spacedBy(16.dp),
                            ) {
                                items(items = state.artists, key = { "artist_${it.id}" }) { artist ->
                                    ArtistCircleCard(artist = artist, onClick = { onArtistClick(artist.id) })
                                }
                            }
                        }
                    }
                    if (state.releases.isNotEmpty()) {
                        item(key = "releases_header") { SearchSectionTitle("Álbumes") }
                        item(key = "releases_rail") {
                            LazyRow(
                                contentPadding = PaddingValues(horizontal = 20.dp),
                                horizontalArrangement = Arrangement.spacedBy(GridGap),
                            ) {
                                items(items = state.releases, key = { "release_${it.id}" }) { release ->
                                    SearchReleaseCard(
                                        release = release,
                                        onClick = { onReleaseClick(release.id) },
                                    )
                                }
                            }
                        }
                    }
                    if (state.recordings.isNotEmpty()) {
                        item(key = "recordings_header") { SearchSectionTitle("Pistas") }
                        itemsIndexed(
                            items = state.recordings,
                            key = { _, recording -> "recording_${recording.id}" },
                        ) { index, recording ->
                            recordingRow(index, recording)
                        }
                    }
                }

                SearchFilter.ARTISTS -> {
                    items(items = state.artists, key = { "artist_row_${it.id}" }) { artist ->
                        ArtistListRow(artist = artist, onClick = { onArtistClick(artist.id) })
                    }
                }

                SearchFilter.RELEASES -> {
                    items(
                        items = releaseRows,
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
                                    SearchReleaseGridCard(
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

                SearchFilter.RECORDINGS -> {
                    itemsIndexed(
                        items = state.recordings,
                        key = { _, recording -> "recording_${recording.id}" },
                    ) { index, recording ->
                        recordingRow(index, recording)
                    }
                }
            }
        }
    }
}

@Composable
private fun FilterChipPill(label: String, selected: Boolean, onClick: () -> Unit) {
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
private fun SearchSectionTitle(title: String) {
    Text(
        text = title,
        style = MaterialTheme.typography.titleLarge,
        fontWeight = FontWeight.Bold,
        modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 18.dp, bottom = 10.dp),
    )
}

@Composable
private fun SearchRowSkeleton() {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier
                .size(48.dp)
                .clip(RoundedCornerShape(6.dp))
                .background(MaterialTheme.colorScheme.surface),
        )
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Box(
                Modifier
                    .fillMaxWidth(0.55f)
                    .height(14.dp)
                    .clip(RoundedCornerShape(6.dp))
                    .background(MaterialTheme.colorScheme.surface),
            )
            Spacer(Modifier.height(7.dp))
            Box(
                Modifier
                    .fillMaxWidth(0.35f)
                    .height(11.dp)
                    .clip(RoundedCornerShape(6.dp))
                    .background(MaterialTheme.colorScheme.surface),
            )
        }
    }
}

@Composable
private fun ArtistCircleCard(artist: ArtistDto, onClick: () -> Unit) {
    Column(
        modifier = Modifier
            .width(96.dp)
            .clickable(onClick = onClick),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        ArtistCircleAvatar(url = artist.artUrl, name = artist.name, size = 92.dp)
        Spacer(Modifier.height(8.dp))
        Text(
            text = artist.name,
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.SemiBold,
            textAlign = TextAlign.Center,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun ArtistListRow(artist: ArtistDto, onClick: () -> Unit) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(onClick = onClick)
            .padding(horizontal = 20.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        ArtistCircleAvatar(url = artist.artUrl, name = artist.name, size = 56.dp)
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f)) {
            Text(
                text = artist.name,
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = "${artist.releaseCount} ${if (artist.releaseCount == 1) "lanzamiento" else "lanzamientos"}",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun SearchReleaseCard(release: ReleaseDto, onClick: () -> Unit) {
    Column(
        modifier = Modifier
            .width(148.dp)
            .clickable(onClick = onClick),
    ) {
        CoverArt(url = release.artUrl, name = release.title, size = 148.dp, corner = 12.dp)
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
                release.albumArtist?.name,
                release.year?.toString(),
            ).joinToString(" · "),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun SearchReleaseGridCard(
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
