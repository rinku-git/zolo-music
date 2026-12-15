package com.zolo.music.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.MaterialTheme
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
import com.zolo.music.data.api.ArtistDetailDto
import com.zolo.music.ui.viewmodel.ArtistViewModel

@Composable
fun ArtistScreen(
    onBack: () -> Unit,
    onReleaseClick: (String) -> Unit,
    viewModel: ArtistViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()

    Column(Modifier.fillMaxSize()) {
        ZoloTopBar(
            title = state.artist?.name ?: "Artista",
            onBack = onBack,
        )
        when {
            state.loading && state.artist == null -> LoadingBox()
            state.error != null && state.artist == null ->
                ErrorBox(state.error.orEmpty(), viewModel::load)
            state.artist == null -> EmptyState("No se encontró el artista.")
            else -> ArtistContent(
                artist = state.artist!!,
                onReleaseClick = onReleaseClick,
            )
        }
    }
}

@Composable
private fun ArtistContent(
    artist: ArtistDetailDto,
    onReleaseClick: (String) -> Unit,
) {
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
                    url = artist.artUrl,
                    name = artist.name,
                    size = 112.dp,
                    corner = 12.dp,
                )
                Spacer(Modifier.width(16.dp))
                Column(Modifier.weight(1f)) {
                    Text(
                        text = artist.name,
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.Bold,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = "${artist.releases.size} ediciones",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }

        if (artist.releases.isEmpty()) {
            item { EmptyState("Este artista no tiene ediciones con pistas.") }
        }

        items(items = artist.releases, key = { it.id }) { release ->
            ReleaseRow(release = release, onClick = { onReleaseClick(release.id) })
        }
    }
}
