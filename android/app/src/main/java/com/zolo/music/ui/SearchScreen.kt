package com.zolo.music.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.PlaylistAdd
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.zolo.music.data.DownloadItemUi
import com.zolo.music.data.OfflineUiState
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.ui.viewmodel.DownloadsViewModel
import com.zolo.music.ui.viewmodel.PlaylistPickerViewModel
import com.zolo.music.ui.viewmodel.SearchUiState
import com.zolo.music.ui.viewmodel.SearchViewModel

@Composable
fun SearchScreen(
    onBack: () -> Unit,
    onArtistClick: (String) -> Unit,
    onReleaseClick: (String) -> Unit,
    viewModel: SearchViewModel = hiltViewModel(),
    pickerViewModel: PlaylistPickerViewModel = hiltViewModel(),
    downloadsViewModel: DownloadsViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val pickerState by pickerViewModel.state.collectAsStateWithLifecycle()
    val downloadsState by downloadsViewModel.state.collectAsStateWithLifecycle()
    val focusRequester = remember { FocusRequester() }
    val focusManager = LocalFocusManager.current
    var focusRequested by rememberSaveable { mutableStateOf(false) }

    LaunchedEffect(Unit) {
        if (!focusRequested) {
            focusRequested = true
            focusRequester.requestFocus()
        }
    }

    if (pickerState.recording != null) {
        AddRecordingSheet(
            state = pickerState,
            onDismiss = pickerViewModel::dismiss,
            onToggleFavorite = pickerViewModel::toggleFavorite,
            onAddToPlaylist = pickerViewModel::addToPlaylist,
            onCreatePlaylist = pickerViewModel::createPlaylistAndAdd,
        )
    }

    Column(Modifier.fillMaxSize()) {
        ZoloTopBar(title = "Buscar", onBack = onBack)

        OutlinedTextField(
            value = state.query,
            onValueChange = viewModel::onQueryChange,
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 8.dp)
                .focusRequester(focusRequester),
            placeholder = { Text("Artistas, ediciones o pistas") },
            leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
            trailingIcon = {
                if (state.query.isNotEmpty()) {
                    IconButton(onClick = { viewModel.onQueryChange("") }) {
                        Icon(Icons.Filled.Close, contentDescription = "Limpiar")
                    }
                }
            },
            singleLine = true,
            shape = RoundedCornerShape(14.dp),
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
            keyboardActions = KeyboardActions(onSearch = { focusManager.clearFocus() }),
            colors = OutlinedTextFieldDefaults.colors(
                focusedBorderColor = MaterialTheme.colorScheme.primary,
                cursorColor = MaterialTheme.colorScheme.primary,
            ),
        )

        if (state.loading) {
            LinearProgressIndicator(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp),
                color = MaterialTheme.colorScheme.primary,
            )
        }

        SearchResults(
            state = state,
            downloadState = downloadsState,
            onRetry = viewModel::retry,
            onArtistClick = onArtistClick,
            onReleaseClick = onReleaseClick,
            onRecordingClick = viewModel::playRecording,
            onAddToPlaylist = pickerViewModel::open,
            onDownload = downloadsViewModel::download,
            onRemoveDownload = { downloadsViewModel.remove(it.recordingId) },
        )
    }
}

@Composable
private fun SearchResults(
    state: SearchUiState,
    downloadState: OfflineUiState,
    onRetry: () -> Unit,
    onArtistClick: (String) -> Unit,
    onReleaseClick: (String) -> Unit,
    onRecordingClick: (Int) -> Unit,
    onAddToPlaylist: (RecordingSummaryDto) -> Unit,
    onDownload: (RecordingSummaryDto) -> Unit,
    onRemoveDownload: (DownloadItemUi) -> Unit,
) {
    when {
        state.query.isBlank() ->
            EmptyState("Busca por artista, edición o canción.")

        state.error != null ->
            ErrorBox(state.error.orEmpty(), onRetry)

        state.finished && state.isEmpty ->
            EmptyState("Sin resultados para “${state.query.trim()}”.")

        else -> LazyColumn(Modifier.fillMaxSize()) {
            if (state.artists.isNotEmpty()) {
                item { SearchSectionHeader("Artistas", state.artists.size) }
                items(items = state.artists, key = { "artist-${it.id}" }) { artist ->
                    ArtistRow(artist = artist, onClick = { onArtistClick(artist.id) })
                }
            }
            if (state.releases.isNotEmpty()) {
                item { SearchSectionHeader("Ediciones", state.releases.size) }
                items(items = state.releases, key = { "release-${it.id}" }) { release ->
                    ReleaseRow(release = release, onClick = { onReleaseClick(release.id) })
                }
            }
            if (state.recordings.isNotEmpty()) {
                item { SearchSectionHeader("Pistas", state.recordings.size) }
                itemsIndexed(
                    items = state.recordings,
                    key = { _, recording -> "recording-${recording.id}" },
                ) { index, recording ->
                    val download = downloadState.itemFor(recording.id)
                    RecordingRow(
                        recording = recording,
                        onClick = { onRecordingClick(index) },
                        trailing = {
                            Row {
                                if (recording.hasFile) {
                                    DownloadButton(
                                        item = download,
                                        onDownload = { onDownload(recording) },
                                        onRemove = { download?.let(onRemoveDownload) },
                                    )
                                }
                                IconButton(onClick = { onAddToPlaylist(recording) }) {
                                    Icon(
                                        imageVector = Icons.AutoMirrored.Filled.PlaylistAdd,
                                        contentDescription = "Agregar a lista",
                                        tint = MaterialTheme.colorScheme.primary,
                                    )
                                }
                            }
                        },
                    )
                }
            }
        }
    }
}
