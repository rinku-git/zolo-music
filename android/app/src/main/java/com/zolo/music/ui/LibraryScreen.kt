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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.DownloadDone
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil3.compose.AsyncImage
import com.zolo.music.data.api.ArtistDto
import com.zolo.music.data.api.PlaylistDto
import com.zolo.music.data.api.ReleaseDto
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.viewmodel.DownloadsViewModel
import com.zolo.music.ui.viewmodel.LibraryFilter
import com.zolo.music.ui.viewmodel.LibraryViewModel
import kotlinx.coroutines.delay

private val GridGap = 14.dp

@Composable
fun LibraryScreen(
    onArtistClick: (String) -> Unit,
    onReleaseClick: (String) -> Unit,
    onPlaylistClick: (String) -> Unit,
    onFavoritesClick: () -> Unit,
    onDownloadsClick: () -> Unit,
    viewModel: LibraryViewModel = hiltViewModel(),
    downloadsViewModel: DownloadsViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val downloads by downloadsViewModel.state.collectAsStateWithLifecycle()
    var showCreate by rememberSaveable { mutableStateOf(false) }
    var newTitle by rememberSaveable { mutableStateOf("") }

    val lifecycleOwner = LocalLifecycleOwner.current
    DisposableEffect(lifecycleOwner) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_RESUME) {
                viewModel.refreshActive()
                downloadsViewModel.refresh()
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }

    LaunchedEffect(state.createdPlaylistId) {
        if (state.createdPlaylistId != null) {
            showCreate = false
            newTitle = ""
            viewModel.consumeCreatedPlaylist()
        }
    }

    val playlistRows = remember(state.playlists) { state.playlists.chunked(2) }
    val releaseRows = remember(state.releases) { state.releases.chunked(2) }
    val playlistsInitialLoading = state.playlistsLoading && !state.playlistsLoaded
    val releasesInitialLoading = state.releasesLoading && !state.releasesLoaded
    val artistsInitialLoading = state.artistsLoading && !state.artistsLoaded
    val playlistsSkeleton = rememberDelayedLoading(playlistsInitialLoading)
    val releasesSkeleton = rememberDelayedLoading(releasesInitialLoading)
    val artistsSkeleton = rememberDelayedLoading(artistsInitialLoading)

    Column(
        modifier = Modifier
            .fillMaxSize()
            .statusBarsPadding(),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 20.dp, end = 8.dp, top = 10.dp, bottom = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = "Tu biblioteca",
                style = MaterialTheme.typography.headlineMedium,
                fontWeight = FontWeight.Bold,
                modifier = Modifier.weight(1f),
            )
            IconButton(onClick = { showCreate = true }) {
                Icon(
                    imageVector = Icons.Filled.Add,
                    contentDescription = "Crear lista",
                    tint = MaterialTheme.colorScheme.onSurface,
                )
            }
        }

        LazyRow(
            contentPadding = PaddingValues(horizontal = 20.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
            modifier = Modifier.padding(bottom = 10.dp),
        ) {
            items(items = LibraryFilter.entries, key = { it.name }) { filter ->
                LibraryChip(
                    label = filter.label,
                    selected = state.filter == filter,
                    onClick = { viewModel.selectFilter(filter) },
                )
            }
        }

        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(bottom = 28.dp),
        ) {
            if (state.filter == LibraryFilter.PLAYLISTS) {
                item(key = "pinned") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 20.dp)
                            .padding(top = 4.dp, bottom = 6.dp),
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        LikedSongsCard(
                            count = state.favorites.size,
                            modifier = Modifier.weight(1f),
                            onClick = onFavoritesClick,
                        )
                        DownloadsCard(
                            count = downloads.completed.size,
                            bytes = downloads.totalBytes,
                            modifier = Modifier.weight(1f),
                            onClick = onDownloadsClick,
                        )
                    }
                }
            }

            when (state.filter) {
                LibraryFilter.PLAYLISTS -> {
                    when {
                        playlistsInitialLoading && playlistsSkeleton -> items(2, key = { "pl_sk_$it" }) {
                            GridSkeletonRow()
                        }

                        playlistsInitialLoading -> item(key = "pl_loading_space") {
                            Spacer(Modifier.height(120.dp))
                        }

                        state.playlistsError != null && state.playlists.isEmpty() -> item(key = "pl_err") {
                            Box(Modifier.padding(horizontal = 20.dp)) {
                                ErrorBox(state.playlistsError.orEmpty()) {
                                    viewModel.loadPlaylists(force = true)
                                }
                            }
                        }

                        state.playlists.isEmpty() -> item(key = "pl_empty") {
                            LibraryEmptyState(
                                title = "Aún no tienes listas",
                                body = "Crea una lista y agrega pistas desde el menú de cualquier canción.",
                                actionLabel = "Crear lista",
                                onAction = { showCreate = true },
                            )
                        }

                        else -> {
                            items(
                                items = playlistRows,
                                key = { row -> row.joinToString("|") { it.id } },
                            ) { rowPlaylists ->
                                Column {
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .padding(horizontal = 20.dp),
                                        horizontalArrangement = Arrangement.spacedBy(GridGap),
                                    ) {
                                        rowPlaylists.forEach { playlist ->
                                            PlaylistCard(
                                                playlist = playlist,
                                                modifier = Modifier.weight(1f),
                                                onClick = { onPlaylistClick(playlist.id) },
                                            )
                                        }
                                        if (rowPlaylists.size == 1) {
                                            Spacer(Modifier.weight(1f))
                                        }
                                    }
                                    Spacer(Modifier.height(18.dp))
                                }
                            }
                            if (state.playlistsError != null) {
                                item(key = "pl_inline_err") {
                                    Box(Modifier.padding(horizontal = 20.dp)) {
                                        ErrorBox(state.playlistsError.orEmpty()) {
                                            viewModel.loadPlaylists(force = true)
                                        }
                                    }
                                }
                            }
                        }
                    }
                }

                LibraryFilter.ALBUMS -> {
                    when {
                        releasesInitialLoading && releasesSkeleton -> items(2, key = { "rel_sk_$it" }) {
                            GridSkeletonRow()
                        }

                        releasesInitialLoading -> item(key = "rel_loading_space") {
                            Spacer(Modifier.height(120.dp))
                        }

                        state.releasesError != null && state.releases.isEmpty() -> item(key = "rel_err") {
                            Box(Modifier.padding(horizontal = 20.dp)) {
                                ErrorBox(state.releasesError.orEmpty()) {
                                    viewModel.loadReleases(force = true)
                                }
                            }
                        }

                        state.releases.isEmpty() -> item(key = "rel_empty") {
                            LibraryEmptyState(
                                title = "Aún no has guardado álbumes",
                                body = "Toca el corazón en un álbum para verlo aquí.",
                            )
                        }

                        else -> items(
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
                                        SavedReleaseCard(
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

                LibraryFilter.ARTISTS -> {
                    when {
                        artistsInitialLoading && artistsSkeleton -> items(4, key = { "art_sk_$it" }) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 20.dp, vertical = 8.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Box(
                                    Modifier
                                        .size(56.dp)
                                        .clip(RoundedCornerShape(28.dp))
                                        .background(MaterialTheme.colorScheme.surface),
                                )
                                Spacer(Modifier.width(14.dp))
                                Box(
                                    Modifier
                                        .fillMaxWidth(0.5f)
                                        .height(16.dp)
                                        .clip(RoundedCornerShape(6.dp))
                                        .background(MaterialTheme.colorScheme.surface),
                                )
                            }
                        }

                        artistsInitialLoading -> item(key = "art_loading_space") {
                            Spacer(Modifier.height(160.dp))
                        }

                        state.artistsError != null && state.artists.isEmpty() -> item(key = "art_err") {
                            Box(Modifier.padding(horizontal = 20.dp)) {
                                ErrorBox(state.artistsError.orEmpty()) {
                                    viewModel.loadArtists(force = true)
                                }
                            }
                        }

                        state.artists.isEmpty() -> item(key = "art_empty") {
                            LibraryEmptyState(
                                title = "Aún no sigues a ningún artista",
                                body = "Entra al perfil de un artista y toca el corazón para seguirlo.",
                            )
                        }

                        else -> items(items = state.artists, key = { "artist_${it.id}" }) { artist ->
                            FollowedArtistRow(artist = artist, onClick = { onArtistClick(artist.id) })
                        }
                    }
                }
            }
        }
    }

    if (showCreate) {
        CreatePlaylistDialog(
            title = newTitle,
            onTitleChange = { newTitle = it },
            creating = state.creatingPlaylist,
            error = state.playlistsError,
            onDismiss = {
                showCreate = false
                newTitle = ""
            },
            onCreate = { viewModel.createPlaylist(newTitle) },
        )
    }
}

/**
 * Los skeletons solo aparecen si la primera carga tarda más que un pequeño
 * margen. Así una respuesta rápida (o una sección vacía) no provoca un
 * parpadeo de placeholders.
 */
@Composable
private fun rememberDelayedLoading(loading: Boolean): Boolean {
    var visible by remember { mutableStateOf(false) }
    LaunchedEffect(loading) {
        if (loading) {
            visible = false
            delay(300)
            visible = true
        } else {
            visible = false
        }
    }
    return loading && visible
}

@Composable
private fun LibraryChip(label: String, selected: Boolean, onClick: () -> Unit) {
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
private fun LikedSongsCard(count: Int, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val shape = RoundedCornerShape(16.dp)
    Column(
        modifier = modifier
            .aspectRatio(1.5f)
            .clip(shape)
            .background(
                Brush.linearGradient(listOf(Color(0xFFFFE873), ZoloGold, Color(0xFFE6C200))),
            )
            .clickable(onClick = onClick)
            .padding(12.dp),
    ) {
        Icon(
            imageVector = Icons.Filled.Favorite,
            contentDescription = null,
            tint = Color.Black,
            modifier = Modifier.size(24.dp),
        )
        Spacer(Modifier.weight(1f))
        Text(
            text = "Canciones que te gustan",
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.Bold,
            color = Color.Black,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )
        Spacer(Modifier.height(2.dp))
        Text(
            text = "$count ${if (count == 1) "canción" else "canciones"}",
            style = MaterialTheme.typography.labelSmall,
            color = Color.Black.copy(alpha = 0.72f),
            maxLines = 1,
        )
    }
}

@Composable
private fun DownloadsCard(count: Int, bytes: Long, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val shape = RoundedCornerShape(16.dp)
    Column(
        modifier = modifier
            .aspectRatio(1.5f)
            .clip(shape)
            .background(Brush.linearGradient(listOf(Color(0xFF2B2410), Color(0xFF181510))))
            .border(1.dp, ZoloGold.copy(alpha = 0.25f), shape)
            .clickable(onClick = onClick)
            .padding(12.dp),
    ) {
        Icon(
            imageVector = if (count > 0) Icons.Filled.DownloadDone else Icons.Filled.Download,
            contentDescription = null,
            tint = ZoloGold,
            modifier = Modifier.size(24.dp),
        )
        Spacer(Modifier.weight(1f))
        Text(
            text = "Descargas",
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.Bold,
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
        )
        Spacer(Modifier.height(2.dp))
        Text(
            text = if (count == 0) {
                "Sin descargas"
            } else {
                "$count ${if (count == 1) "pista" else "pistas"} · ${formatBytes(bytes)}"
            },
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun GridSkeletonRow() {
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
                    .aspectRatio(1f)
                    .clip(RoundedCornerShape(12.dp))
                    .background(MaterialTheme.colorScheme.surface),
            )
        }
    }
}

@Composable
private fun PlaylistCard(playlist: PlaylistDto, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val request = rememberZoloImageRequest(playlist.artUrl)
    var failed by remember(request) { mutableStateOf(false) }
    Column(modifier = modifier.clickable(onClick = onClick)) {
        BoxWithConstraints(Modifier.fillMaxWidth()) {
            val cardSize = maxWidth
            val shape = RoundedCornerShape(12.dp)
            Box(
                modifier = Modifier
                    .size(cardSize)
                    .clip(shape)
                    .background(MaterialTheme.colorScheme.surfaceVariant),
                contentAlignment = Alignment.Center,
            ) {
                if (request == null || failed) {
                    Box(
                        Modifier
                            .matchParentSize()
                            .background(
                                Brush.linearGradient(
                                    listOf(Color(0xFF2A2208), Color(0xFF151515)),
                                ),
                            ),
                    )
                    ZoloWaveMark(Modifier.size(width = 44.dp, height = 34.dp))
                } else {
                    AsyncImage(
                        model = request,
                        contentDescription = playlist.title,
                        contentScale = ContentScale.Crop,
                        modifier = Modifier.fillMaxSize(),
                        onError = { failed = true },
                    )
                }
            }
        }
        Spacer(Modifier.height(8.dp))
        Text(
            text = playlist.title,
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Text(
            text = "${playlist.itemCount} ${if (playlist.itemCount == 1) "pista" else "pistas"}",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun SavedReleaseCard(release: ReleaseDto, modifier: Modifier = Modifier, onClick: () -> Unit) {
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
                release.albumArtist?.name,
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
private fun FollowedArtistRow(artist: ArtistDto, onClick: () -> Unit) {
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
        Icon(
            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun LibraryEmptyState(
    title: String,
    body: String,
    actionLabel: String? = null,
    onAction: (() -> Unit)? = null,
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 32.dp, vertical = 40.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        ZoloWaveMark(Modifier.size(width = 56.dp, height = 42.dp))
        Spacer(Modifier.height(16.dp))
        Text(
            text = title,
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.Bold,
            textAlign = TextAlign.Center,
        )
        Spacer(Modifier.height(6.dp))
        Text(
            text = body,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
        )
        if (actionLabel != null && onAction != null) {
            Spacer(Modifier.height(12.dp))
            TextButton(onClick = onAction) {
                Text(actionLabel, color = ZoloGold)
            }
        }
    }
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
                    singleLine = true,
                    placeholder = { Text("Nombre de la lista") },
                    modifier = Modifier.fillMaxWidth(),
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedBorderColor = ZoloGold,
                        cursorColor = ZoloGold,
                    ),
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
                Text(if (creating) "Creando…" else "Crear", color = ZoloGold)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss, enabled = !creating) { Text("Cancelar") }
        },
    )
}
