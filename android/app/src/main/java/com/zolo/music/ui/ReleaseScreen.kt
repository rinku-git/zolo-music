package com.zolo.music.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.zolo.music.data.DownloadItemUi
import com.zolo.music.data.DownloadTrack
import com.zolo.music.data.OfflineUiState
import com.zolo.music.data.api.ReleaseDetailDto
import com.zolo.music.data.api.ReleaseTrackDto
import com.zolo.music.ui.viewmodel.DownloadsViewModel
import com.zolo.music.ui.viewmodel.ReleaseViewModel

@Composable
fun ReleaseScreen(
    onBack: () -> Unit,
    onArtistClick: (String) -> Unit,
    viewModel: ReleaseViewModel = hiltViewModel(),
    downloadsViewModel: DownloadsViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val downloadsState by downloadsViewModel.state.collectAsStateWithLifecycle()

    Column(Modifier.fillMaxSize()) {
        ZoloTopBar(
            title = state.release?.title ?: "Edición",
            onBack = onBack,
        )
        when {
            state.loading && state.release == null -> LoadingBox()
            state.error != null && state.release == null ->
                ErrorBox(state.error.orEmpty(), viewModel::load)
            state.release == null -> EmptyState("No se encontró la edición.")
            else -> ReleaseContent(
                release = state.release!!,
                downloadState = downloadsState,
                onPlay = viewModel::play,
                onPlayAll = viewModel::playAll,
                onArtistClick = onArtistClick,
                onDownload = downloadsViewModel::download,
                onRemoveDownload = { downloadsViewModel.remove(it.recordingId) },
            )
        }
    }
}

@Composable
private fun ReleaseContent(
    release: ReleaseDetailDto,
    downloadState: OfflineUiState,
    onPlay: (Int) -> Unit,
    onPlayAll: () -> Unit,
    onArtistClick: (String) -> Unit,
    onDownload: (DownloadTrack) -> Unit,
    onRemoveDownload: (DownloadItemUi) -> Unit,
) {
    val downloadable = release.tracks
        .filter { it.hasFile && it.recordingId.isNotBlank() }
        .map { it.toDownloadTrack(release) }
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(bottom = 24.dp),
    ) {
        item {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(16.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CoverArt(
                    url = release.artUrl,
                    name = release.title,
                    size = 132.dp,
                    corner = 12.dp,
                )
                Spacer(Modifier.width(16.dp))
                Column(Modifier.weight(1f)) {
                    Text(
                        text = release.title,
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.Bold,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                    val artist = release.albumArtist
                    val meta = listOfNotNull(
                        artist?.name,
                        release.year?.toString(),
                    ).joinToString(" · ")
                    if (meta.isNotBlank()) {
                        Text(
                            text = meta,
                            style = MaterialTheme.typography.bodyMedium,
                            color = if (artist != null) {
                                MaterialTheme.colorScheme.primary
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            },
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = if (artist != null) {
                                Modifier.clickable { onArtistClick(artist.id) }
                            } else {
                                Modifier
                            },
                        )
                    }
                    Text(
                        text = "${release.tracks.size} pistas",
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.size(8.dp))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Button(
                            onClick = onPlayAll,
                            enabled = release.tracks.any { it.hasFile },
                        ) {
                            Icon(
                                imageVector = Icons.Filled.PlayArrow,
                                contentDescription = null,
                                modifier = Modifier.size(18.dp),
                            )
                            Spacer(Modifier.width(6.dp))
                            Text("Reproducir")
                        }
                        Spacer(Modifier.width(8.dp))
                        OutlinedButton(
                            onClick = { downloadable.forEach(onDownload) },
                            enabled = downloadable.any {
                                downloadState.itemFor(it.recordingId)?.isCompleted != true
                            },
                        ) {
                            Icon(
                                imageVector = Icons.Filled.Download,
                                contentDescription = null,
                                modifier = Modifier.size(18.dp),
                            )
                            Spacer(Modifier.width(6.dp))
                            Text("Descargar")
                        }
                    }
                }
            }
            HorizontalDivider(color = MaterialTheme.colorScheme.outline)
        }

        if (release.tracks.isEmpty()) {
            item { EmptyState("Esta edición no tiene pistas.") }
        }

        itemsIndexed(
            items = release.tracks,
            key = { _, track -> track.id },
        ) { index, track ->
            val download = downloadState.itemFor(track.recordingId)
            TrackRow(
                track = track,
                index = index,
                download = download,
                onClick = { onPlay(index) },
                onDownload = {
                    onDownload(
                        DownloadTrack(
                            recordingId = track.recordingId,
                            title = track.title,
                            artist = track.artists.joinToString(", ").ifBlank {
                                release.albumArtist?.name.orEmpty()
                            }.takeIf { it.isNotBlank() },
                            artUrl = release.artUrl,
                            durationMs = track.durationMs?.toLong(),
                        ),
                    )
                },
                onRemoveDownload = { download?.let(onRemoveDownload) },
            )
        }
    }
}

@Composable
private fun TrackRow(
    track: ReleaseTrackDto,
    index: Int,
    download: DownloadItemUi?,
    onClick: () -> Unit,
    onDownload: () -> Unit,
    onRemoveDownload: () -> Unit,
) {
    val enabled = track.hasFile
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(enabled = enabled, onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = track.trackNo?.toString() ?: (index + 1).toString(),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.width(30.dp),
        )
        Column(Modifier.weight(1f)) {
            Text(
                text = track.title,
                style = MaterialTheme.typography.bodyLarge,
                color = if (enabled) {
                    MaterialTheme.colorScheme.onSurface
                } else {
                    MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f)
                },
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
        Text(
            text = formatDuration((track.durationMs ?: 0).toLong()),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Spacer(Modifier.width(10.dp))
        if (enabled) {
            DownloadButton(
                item = download,
                onDownload = onDownload,
                onRemove = onRemoveDownload,
            )
        }
        Icon(
            imageVector = Icons.Filled.PlayArrow,
            contentDescription = null,
            tint = if (enabled) {
                MaterialTheme.colorScheme.primary
            } else {
                MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.4f)
            },
        )
    }
}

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
