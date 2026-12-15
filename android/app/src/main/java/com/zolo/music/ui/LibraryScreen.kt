package com.zolo.music.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ScrollableTabRow
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.zolo.music.data.SessionUser
import com.zolo.music.ui.viewmodel.ArtistsViewModel
import com.zolo.music.ui.viewmodel.DownloadsViewModel
import com.zolo.music.ui.viewmodel.LibraryViewModel
import com.zolo.music.ui.viewmodel.ReleasesViewModel

@Composable
fun LibraryScreen(
    user: SessionUser,
    onLogout: () -> Unit,
    onSearch: () -> Unit,
    onArtistClick: (String) -> Unit,
    onReleaseClick: (String) -> Unit,
    onPlaylistClick: (String) -> Unit,
    libraryViewModel: LibraryViewModel = hiltViewModel(),
    downloadsViewModel: DownloadsViewModel = hiltViewModel(),
) {
    var tab by rememberSaveable { mutableIntStateOf(0) }
    val libraryState by libraryViewModel.state.collectAsStateWithLifecycle()
    val downloadsState by downloadsViewModel.state.collectAsStateWithLifecycle()

    LaunchedEffect(tab) {
        when (tab) {
            2 -> libraryViewModel.loadFavorites(force = true)
            3 -> libraryViewModel.loadPlaylists(force = true)
            4 -> downloadsViewModel.refresh()
        }
    }

    Column(Modifier.fillMaxSize()) {
        ZoloTopBar(
            title = "Zolo",
            subtitle = "Hola, ${user.username}",
            actions = {
                IconButton(onClick = onSearch) {
                    Icon(Icons.Filled.Search, contentDescription = "Buscar")
                }
                TextButton(onClick = onLogout) { Text("Salir") }
            },
        )
        ScrollableTabRow(
            selectedTabIndex = tab,
            containerColor = MaterialTheme.colorScheme.background,
            contentColor = MaterialTheme.colorScheme.primary,
            edgePadding = 0.dp,
        ) {
            Tab(
                selected = tab == 0,
                onClick = { tab = 0 },
                text = { Text("Artistas") },
            )
            Tab(
                selected = tab == 1,
                onClick = { tab = 1 },
                text = { Text("Ediciones") },
            )
            Tab(
                selected = tab == 2,
                onClick = { tab = 2 },
                text = { Text("Favoritos") },
            )
            Tab(
                selected = tab == 3,
                onClick = { tab = 3 },
                text = { Text("Listas") },
            )
            Tab(
                selected = tab == 4,
                onClick = { tab = 4 },
                text = { Text("Descargas") },
            )
        }

        when (tab) {
            0 -> ArtistsTab(
                onArtistClick = onArtistClick,
                modifier = Modifier.weight(1f),
            )
            1 -> ReleasesTab(
                onReleaseClick = onReleaseClick,
                modifier = Modifier.weight(1f),
            )
            2 -> FavoritesTab(
                state = libraryState,
                downloadState = downloadsState,
                onRefresh = { libraryViewModel.loadFavorites(force = true) },
                onPlay = libraryViewModel::playFavorite,
                onRemove = libraryViewModel::removeFavorite,
                onDownload = downloadsViewModel::download,
                onRemoveDownload = { downloadsViewModel.remove(it.recordingId) },
                modifier = Modifier.weight(1f),
            )
            3 -> PlaylistsTab(
                state = libraryState,
                onRefresh = { libraryViewModel.loadPlaylists(force = true) },
                onCreate = libraryViewModel::createPlaylist,
                onCreatedHandled = libraryViewModel::consumeCreatedPlaylist,
                onOpen = onPlaylistClick,
                modifier = Modifier.weight(1f),
            )
            else -> DownloadsTab(
                state = downloadsState,
                onPlay = downloadsViewModel::play,
                onPlayAll = downloadsViewModel::playAll,
                onRemove = { downloadsViewModel.remove(it.recordingId) },
                onRetry = downloadsViewModel::retry,
                onPause = downloadsViewModel::pause,
                onResume = downloadsViewModel::resume,
                onRemoveAll = downloadsViewModel::removeAll,
                modifier = Modifier.weight(1f),
            )
        }
    }
}

@Composable
private fun ArtistsTab(
    onArtistClick: (String) -> Unit,
    modifier: Modifier = Modifier,
    viewModel: ArtistsViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val listState = rememberLazyListState()
    val nearEnd by remember {
        derivedStateOf {
            val info = listState.layoutInfo
            val last = info.visibleItemsInfo.lastOrNull()?.index ?: -1
            info.totalItemsCount > 0 && last >= info.totalItemsCount - 4
        }
    }

    LaunchedEffect(nearEnd, state.items.size) {
        if (nearEnd) viewModel.loadMore()
    }

    LazyColumn(
        state = listState,
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(vertical = 8.dp),
    ) {
        item {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = "${state.items.size} artistas",
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.weight(1f),
                )
                IconButton(onClick = viewModel::refresh) {
                    Icon(Icons.Filled.Refresh, contentDescription = "Actualizar")
                }
            }
        }

        if (state.items.isEmpty() && !state.loading && state.error == null) {
            item { EmptyState("Todavía no hay artistas en la biblioteca.") }
        }

        items(items = state.items, key = { it.id }) { artist ->
            ArtistRow(artist = artist, onClick = { onArtistClick(artist.id) })
        }

        item {
            PagedFooter(
                loading = state.loading,
                error = state.error,
                endReached = state.endReached,
                isEmpty = state.items.isEmpty(),
                onRetry = {
                    if (state.items.isEmpty()) viewModel.refresh() else viewModel.loadMore()
                },
            )
        }
    }
}

@Composable
private fun ReleasesTab(
    onReleaseClick: (String) -> Unit,
    modifier: Modifier = Modifier,
    viewModel: ReleasesViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val listState = rememberLazyListState()
    val nearEnd by remember {
        derivedStateOf {
            val info = listState.layoutInfo
            val last = info.visibleItemsInfo.lastOrNull()?.index ?: -1
            info.totalItemsCount > 0 && last >= info.totalItemsCount - 4
        }
    }

    LaunchedEffect(nearEnd, state.items.size) {
        if (nearEnd) viewModel.loadMore()
    }

    LazyColumn(
        state = listState,
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(vertical = 8.dp),
    ) {
        item {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = "${state.items.size} ediciones",
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.weight(1f),
                )
                IconButton(onClick = viewModel::refresh) {
                    Icon(Icons.Filled.Refresh, contentDescription = "Actualizar")
                }
            }
        }

        if (state.items.isEmpty() && !state.loading && state.error == null) {
            item { EmptyState("Todavía no hay ediciones en la biblioteca.") }
        }

        items(items = state.items, key = { it.id }) { release ->
            ReleaseRow(release = release, onClick = { onReleaseClick(release.id) })
        }

        item {
            PagedFooter(
                loading = state.loading,
                error = state.error,
                endReached = state.endReached,
                isEmpty = state.items.isEmpty(),
                onRetry = {
                    if (state.items.isEmpty()) viewModel.refresh() else viewModel.loadMore()
                },
            )
        }
    }
}
