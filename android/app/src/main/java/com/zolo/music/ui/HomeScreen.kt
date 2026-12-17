package com.zolo.music.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.outlined.Headphones
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil3.compose.AsyncImage
import com.zolo.music.data.RecentTrack
import com.zolo.music.data.SessionUser
import com.zolo.music.data.api.ArtistRefDto
import com.zolo.music.data.api.ReleaseDto
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.theme.ZoloGraphite
import com.zolo.music.ui.theme.ZoloMuted
import com.zolo.music.ui.theme.ZoloSurface
import com.zolo.music.ui.theme.ZoloTheme
import com.zolo.music.ui.viewmodel.HomeUiState
import com.zolo.music.ui.viewmodel.HomeViewModel

private val CardShape = RoundedCornerShape(12.dp)
private const val CARD_WIDTH = 148

@Composable
fun HomeScreen(
    user: SessionUser,
    onLogout: () -> Unit,
    onReleaseClick: (String) -> Unit,
    viewModel: HomeViewModel = hiltViewModel(),
) {
    val ui by viewModel.state.collectAsStateWithLifecycle()
    val recents by viewModel.recentTracks.collectAsStateWithLifecycle()

    HomeContent(
        user = user,
        ui = ui,
        recents = recents,
        onLogout = onLogout,
        onReleaseClick = onReleaseClick,
        onPlayRecent = viewModel::playRecent,
        onRetry = viewModel::refresh,
    )
}

@Composable
private fun HomeContent(
    user: SessionUser,
    ui: HomeUiState,
    recents: List<RecentTrack>?,
    onLogout: () -> Unit,
    onReleaseClick: (String) -> Unit,
    onPlayRecent: (RecentTrack) -> Unit,
    onRetry: () -> Unit,
) {
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(ZoloGraphite),
    ) {
        HomeGlow(
            modifier = Modifier
                .fillMaxWidth()
                .height(320.dp),
        )
        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .verticalScroll(rememberScrollState())
                .padding(bottom = 20.dp),
        ) {
            HomeHeader(user = user, onLogout = onLogout)

            SectionTitle("Escuchado recientemente")
            RecentRail(tracks = recents, onPlay = onPlayRecent)

            SectionTitle("Recién agregados")
            NewestRail(
                state = ui,
                onReleaseClick = onReleaseClick,
                onRetry = onRetry,
            )
        }
    }
}

@Composable
private fun HomeHeader(user: SessionUser, onLogout: () -> Unit) {
    var notificationsOpen by remember { mutableStateOf(false) }
    var profileOpen by remember { mutableStateOf(false) }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 20.dp, end = 10.dp, top = 10.dp, bottom = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        ZoloWaveMark(Modifier.size(width = 24.dp, height = 18.dp))
        Spacer(Modifier.width(10.dp))
        Text(
            text = "Hola, ${greetingName(user.username)}",
            modifier = Modifier.weight(1f),
            style = MaterialTheme.typography.headlineSmall,
            fontWeight = FontWeight.Bold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Box {
            IconButton(onClick = { notificationsOpen = true }) {
                Icon(
                    imageVector = Icons.Outlined.Notifications,
                    contentDescription = "Notificaciones",
                    tint = MaterialTheme.colorScheme.onBackground,
                )
            }
            DropdownMenu(
                expanded = notificationsOpen,
                onDismissRequest = { notificationsOpen = false },
            ) {
                Text(
                    text = "Sin notificaciones nuevas.",
                    modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp),
                    style = MaterialTheme.typography.bodySmall,
                    color = ZoloMuted,
                )
            }
        }
        Box {
            HeaderAvatar(
                name = user.username,
                avatarUrl = user.avatarUrl,
                onClick = { profileOpen = true },
            )
            DropdownMenu(
                expanded = profileOpen,
                onDismissRequest = { profileOpen = false },
            ) {
                Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) {
                    Text(
                        text = user.username,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = if (user.role == "admin") "Administrador" else "Escucha",
                        style = MaterialTheme.typography.bodySmall,
                        color = ZoloMuted,
                    )
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outline.copy(alpha = 0.4f))
                DropdownMenuItem(
                    text = { Text("Cerrar sesión") },
                    onClick = {
                        profileOpen = false
                        onLogout()
                    },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.Logout,
                            contentDescription = null,
                            tint = ZoloGold,
                        )
                    },
                )
            }
        }
    }
}

@Composable
private fun HeaderAvatar(name: String, avatarUrl: String?, onClick: () -> Unit) {
    val initial = name.trim().firstOrNull()?.uppercaseChar()?.toString().orEmpty()
        .ifBlank { "Z" }
    Box(
        modifier = Modifier
            .size(38.dp)
            .clip(CircleShape)
            .background(
                Brush.radialGradient(
                    colors = listOf(Color(0xFF2B2408), Color(0xFF151515)),
                ),
            )
            .border(1.5.dp, ZoloGold.copy(alpha = 0.85f), CircleShape)
            .clickable(onClick = onClick)
            .semantics { contentDescription = "Perfil" },
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = initial,
            color = ZoloGold,
            fontWeight = FontWeight.Bold,
            fontSize = 16.sp,
        )
        val avatarRequest = rememberZoloImageRequest(avatarUrl)
        if (avatarRequest != null) {
            AsyncImage(
                model = avatarRequest,
                contentDescription = "Foto de perfil",
                contentScale = ContentScale.Crop,
                modifier = Modifier.matchParentSize().clip(CircleShape),
            )
        }
    }
}

@Composable
private fun SectionTitle(title: String) {
    Text(
        text = title,
        style = MaterialTheme.typography.titleLarge,
        fontWeight = FontWeight.Bold,
        modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 20.dp, bottom = 12.dp),
    )
}

@Composable
private fun RecentRail(tracks: List<RecentTrack>?, onPlay: (RecentTrack) -> Unit) {
    if (tracks == null) {
        LazyRow(
            contentPadding = PaddingValues(horizontal = 20.dp),
            horizontalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            items(3) { SkeletonCard() }
        }
        return
    }
    if (tracks.isEmpty()) {
        Row(
            modifier = Modifier
                .padding(horizontal = 20.dp)
                .fillMaxWidth()
                .clip(RoundedCornerShape(18.dp))
                .background(ZoloSurface)
                .border(1.dp, Color(0xFF242424), RoundedCornerShape(18.dp))
                .padding(18.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Icon(
                imageVector = Icons.Outlined.Headphones,
                contentDescription = null,
                tint = ZoloGold,
            )
            Spacer(Modifier.width(14.dp))
            Text(
                text = "Todavía no has escuchado nada. Dale play a algo y aparecerá aquí.",
                style = MaterialTheme.typography.bodySmall,
                color = ZoloMuted,
            )
        }
        return
    }

    LazyRow(
        contentPadding = PaddingValues(horizontal = 20.dp),
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        items(items = tracks, key = { it.id }) { track ->
            RecentCard(track = track, onClick = { onPlay(track) })
        }
    }
}

@Composable
private fun RecentCard(track: RecentTrack, onClick: () -> Unit) {
    Column(
        modifier = Modifier
            .width(CARD_WIDTH.dp)
            .clickable(onClick = onClick),
    ) {
        Box {
            CoverArt(
                url = track.artUrl,
                name = track.title,
                size = CARD_WIDTH.dp,
                corner = 12.dp,
            )
            Box(
                modifier = Modifier
                    .align(Alignment.BottomEnd)
                    .padding(8.dp)
                    .size(30.dp)
                    .clip(CircleShape)
                    .background(Color.Black.copy(alpha = 0.55f)),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    imageVector = Icons.Filled.PlayArrow,
                    contentDescription = null,
                    tint = ZoloGold,
                    modifier = Modifier.size(18.dp),
                )
            }
        }
        Spacer(Modifier.height(8.dp))
        Text(
            text = track.title,
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Text(
            text = track.artist.orEmpty(),
            style = MaterialTheme.typography.bodySmall,
            color = ZoloMuted,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun NewestRail(
    state: HomeUiState,
    onReleaseClick: (String) -> Unit,
    onRetry: () -> Unit,
) {
    when {
        state.loading && state.newest.isEmpty() -> LazyRow(
            contentPadding = PaddingValues(horizontal = 20.dp),
            horizontalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            items(3) { SkeletonCard() }
        }

        state.error != null && state.newest.isEmpty() -> Column(
            modifier = Modifier.padding(horizontal = 20.dp),
        ) {
            Text(
                text = state.error,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
            )
            TextButton(onClick = onRetry) { Text("Reintentar") }
        }

        state.newest.isEmpty() -> Text(
            text = "Aún no hay ediciones publicadas.",
            modifier = Modifier.padding(horizontal = 20.dp),
            style = MaterialTheme.typography.bodySmall,
            color = ZoloMuted,
        )

        else -> LazyRow(
            contentPadding = PaddingValues(horizontal = 20.dp),
            horizontalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            items(items = state.newest, key = { it.id }) { release ->
                ReleaseTile(
                    release = release,
                    onClick = { onReleaseClick(release.id) },
                )
            }
        }
    }
}

@Composable
private fun ReleaseTile(release: ReleaseDto, onClick: () -> Unit) {
    Column(
        modifier = Modifier
            .width(CARD_WIDTH.dp)
            .clickable(onClick = onClick),
    ) {
        CoverArt(
            url = release.artUrl,
            name = release.title,
            size = CARD_WIDTH.dp,
            corner = 12.dp,
        )
        Spacer(Modifier.height(8.dp))
        Text(
            text = release.title,
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Text(
            text = release.albumArtist?.name ?: "Varios artistas",
            style = MaterialTheme.typography.bodySmall,
            color = ZoloMuted,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun SkeletonCard() {
    Box(
        modifier = Modifier
            .size(CARD_WIDTH.dp)
            .clip(CardShape)
            .background(ZoloSurface),
    )
}

@Composable
private fun HomeGlow(modifier: Modifier = Modifier) {
    Canvas(modifier) {
        drawRect(
            brush = Brush.radialGradient(
                colors = listOf(
                    ZoloGold.copy(alpha = 0.13f),
                    ZoloGold.copy(alpha = 0.04f),
                    Color.Transparent,
                ),
                center = Offset(size.width * 0.32f, -size.height * 0.12f),
                radius = size.width * 1.15f,
            ),
        )
    }
}

private fun greetingName(username: String): String {
    val clean = username.substringBefore('@').trim()
    val token = clean.split('_', '.', '-', ' ').firstOrNull { it.isNotBlank() } ?: clean
    return token.replaceFirstChar { it.titlecase() }
}

@Preview(
    name = "Inicio",
    showBackground = true,
    backgroundColor = 0xFF0A0A0A,
    widthDp = 393,
    heightDp = 852,
)
@Composable
private fun HomePreview() {
    ZoloTheme {
        HomeContent(
            user = SessionUser(
                id = "1",
                username = "marcos_audio",
                role = "listener",
                totpEnabled = false,
            ),
            ui = HomeUiState(
                newest = listOf(
                    ReleaseDto(
                        id = "1",
                        title = "Gold Hits",
                        albumArtist = ArtistRefDto("1", "Varios artistas"),
                    ),
                    ReleaseDto(
                        id = "2",
                        title = "Midnight Beats",
                        albumArtist = ArtistRefDto("2", "Lofi Gold"),
                    ),
                    ReleaseDto(
                        id = "3",
                        title = "Acoustic Sessions",
                        albumArtist = ArtistRefDto("3", "Kygo"),
                    ),
                ),
            ),
            recents = listOf(
                RecentTrack(id = "r1", title = "Golden Hour", artist = "Kygo"),
                RecentTrack(id = "r2", title = "Midnight City", artist = "M83"),
                RecentTrack(id = "r3", title = "Sunset Lover", artist = "Petit Biscuit"),
            ),
            onLogout = {},
            onReleaseClick = {},
            onPlayRecent = {},
            onRetry = {},
        )
    }
}
