package com.zolo.music.ui

import androidx.compose.animation.Crossfade
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.drag
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.DownloadDone
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.PlaylistAdd
import androidx.compose.material.icons.filled.Repeat
import androidx.compose.material.icons.filled.RepeatOne
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material.icons.filled.SkipPrevious
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.media3.common.Player
import coil3.compose.SubcomposeAsyncImage
import com.zolo.music.data.DownloadItemUi
import com.zolo.music.data.DownloadTrack
import com.zolo.music.data.api.RecordingSummaryDto
import com.zolo.music.playback.PlaybackUiState
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.theme.ZoloGraphite
import com.zolo.music.ui.viewmodel.DownloadsViewModel
import com.zolo.music.ui.viewmodel.PlayerViewModel
import com.zolo.music.ui.viewmodel.PlaylistPickerViewModel

@Composable
fun PlayerScreen(
    onBack: () -> Unit,
    onOpenQueue: () -> Unit,
    viewModel: PlayerViewModel = hiltViewModel(),
    downloadsViewModel: DownloadsViewModel = hiltViewModel(),
    pickerViewModel: PlaylistPickerViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val favoriteIds by viewModel.favoriteIds.collectAsStateWithLifecycle()
    val downloadsState by downloadsViewModel.state.collectAsStateWithLifecycle()
    val pickerState by pickerViewModel.state.collectAsStateWithLifecycle()

    val recordingId = state.queue.getOrNull(state.currentIndex)?.mediaId.orEmpty()
    val currentDownload = downloadsState.itemFor(recordingId).takeIf { recordingId.isNotBlank() }
    val isFavorite = recordingId.isNotBlank() && recordingId in favoriteIds

    val context = LocalContext.current
    val backdropArt = state.artUrl.takeIf { state.title != null }
    var dominantColor by remember { mutableStateOf<Color?>(CoverPalette.cached(backdropArt)) }
    LaunchedEffect(backdropArt) {
        CoverPalette.cached(backdropArt)?.let { dominantColor = it }
        val computed = CoverPalette.dominantColor(context, backdropArt)
        if (computed != null) dominantColor = computed
    }
    val animatedDominant by animateColorAsState(
        targetValue = dominantColor ?: ZoloGraphite,
        animationSpec = tween(durationMillis = 500),
        label = "dominant-color",
    )

    val onToggleDownload: () -> Unit = {
        if (recordingId.isNotBlank()) {
            if (currentDownload != null) {
                downloadsViewModel.remove(recordingId)
            } else {
                downloadsViewModel.download(
                    DownloadTrack(
                        recordingId = recordingId,
                        title = state.title.orEmpty(),
                        artist = state.artist,
                        artUrl = state.artUrl,
                        durationMs = state.durationMs.takeIf { it > 0 },
                    ),
                )
            }
        }
    }
    val onAddToPlaylist: () -> Unit = {
        if (recordingId.isNotBlank()) {
            pickerViewModel.open(
                RecordingSummaryDto(
                    id = recordingId,
                    title = state.title.orEmpty(),
                    artists = listOfNotNull(state.artist?.takeIf { it.isNotBlank() }),
                    durationMs = state.durationMs.takeIf { it > 0 }?.toInt(),
                    hasFile = true,
                    artUrl = state.artUrl,
                ),
            )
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

    Box(Modifier.fillMaxSize()) {
        PlayerBackdrop(
            artUrl = backdropArt,
            dominant = if (backdropArt != null && dominantColor != null) animatedDominant else null,
        )

        if (state.title == null) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .statusBarsPadding()
                    .navigationBarsPadding()
                    .padding(horizontal = 24.dp),
            ) {
                PlayerEmptyTopBar(onBack = onBack)
                Column(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(bottom = 48.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.Center,
                ) {
                    ZoloWaveMark(Modifier.size(width = 72.dp, height = 54.dp))
                    Spacer(Modifier.height(24.dp))
                    Text(
                        text = "Nada sonando",
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.Bold,
                    )
                    Spacer(Modifier.height(8.dp))
                    Text(
                        text = "Elige una canción de un álbum, artista o de Buscar.",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                    )
                }
            }
        } else {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .statusBarsPadding()
                    .navigationBarsPadding()
                    .padding(horizontal = 24.dp),
            ) {
                PlayerTopBar(
                    onBack = onBack,
                    source = state.source ?: "Tu música",
                    download = currentDownload,
                    onDownloadToggle = onToggleDownload,
                    onAddToPlaylist = onAddToPlaylist,
                )
                PlayerContent(
                    modifier = Modifier.weight(1f),
                    state = state,
                    recordingId = recordingId,
                    isFavorite = isFavorite,
                    onToggleFavorite = { viewModel.toggleFavorite(recordingId) },
                    onToggle = viewModel::toggle,
                    onNext = viewModel::next,
                    onPrevious = viewModel::previous,
                    onToggleShuffle = viewModel::toggleShuffle,
                    onToggleRepeat = viewModel::toggleRepeat,
                    onOpenQueue = onOpenQueue,
                    onSeek = viewModel::seekTo,
                    onClearError = viewModel::clearError,
                )
            }
        }
    }
}

@Composable
private fun PlayerBackdrop(artUrl: String?, dominant: Color?) {
    Box(Modifier.fillMaxSize().background(ZoloGraphite)) {
        if (dominant != null) {
            Box(
                Modifier
                    .fillMaxSize()
                    .background(
                        Brush.verticalGradient(
                            0f to dominant,
                            0.42f to dominant.copy(alpha = 0.92f),
                            0.78f to dominant.copy(alpha = 0.55f),
                            1f to ZoloGraphite,
                        ),
                    ),
            )
        }
        if (!artUrl.isNullOrBlank()) {
            SubcomposeAsyncImage(
                model = artUrl,
                contentDescription = null,
                contentScale = ContentScale.Crop,
                modifier = Modifier
                    .fillMaxSize()
                    .alpha(if (dominant != null) 0.16f else 0.5f),
                loading = {},
                error = {},
            )
            Box(
                Modifier
                    .fillMaxSize()
                    .background(
                        if (dominant != null) {
                            Brush.verticalGradient(
                                0f to Color.Transparent,
                                0.38f to Color(0x330A0A0A),
                                0.72f to Color(0xB30A0A0A),
                                1f to ZoloGraphite,
                            )
                        } else {
                            Brush.verticalGradient(
                                listOf(
                                    Color(0xA60A0A0A),
                                    Color(0xDB0A0A0A),
                                    ZoloGraphite,
                                ),
                            )
                        },
                    ),
            )
        }
        Canvas(
            Modifier
                .fillMaxWidth()
                .height(420.dp)
                .align(Alignment.TopCenter),
        ) {
            drawRect(
                brush = Brush.radialGradient(
                    colors = listOf(
                        ZoloGold.copy(alpha = if (dominant != null) 0.07f else 0.16f),
                        ZoloGold.copy(alpha = if (dominant != null) 0.02f else 0.04f),
                        Color.Transparent,
                    ),
                    center = Offset(size.width * 0.5f, size.height * 0.32f),
                    radius = size.width * 0.9f,
                ),
            )
        }
    }
}

@Composable
private fun PlayerEmptyTopBar(onBack: () -> Unit) {
    Box(Modifier.fillMaxWidth().height(48.dp)) {
        IconButton(onClick = onBack, modifier = Modifier.align(Alignment.CenterStart)) {
            Icon(
                imageVector = Icons.Filled.KeyboardArrowDown,
                contentDescription = "Cerrar reproductor",
                tint = MaterialTheme.colorScheme.onSurface,
                modifier = Modifier.size(30.dp),
            )
        }
    }
}

@Composable
private fun PlayerTopBar(
    onBack: () -> Unit,
    source: String,
    download: DownloadItemUi?,
    onDownloadToggle: () -> Unit,
    onAddToPlaylist: () -> Unit,
) {
    Box(Modifier.fillMaxWidth().height(54.dp)) {
        IconButton(onClick = onBack, modifier = Modifier.align(Alignment.CenterStart)) {
            Icon(
                imageVector = Icons.Filled.KeyboardArrowDown,
                contentDescription = "Cerrar reproductor",
                tint = MaterialTheme.colorScheme.onSurface,
                modifier = Modifier.size(30.dp),
            )
        }
        Column(
            modifier = Modifier
                .align(Alignment.Center)
                .padding(horizontal = 46.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(
                text = "REPRODUCIENDO DESDE",
                style = MaterialTheme.typography.labelSmall,
                fontWeight = FontWeight.SemiBold,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                letterSpacing = 1.2.sp,
                maxLines = 1,
            )
            Text(
                text = source,
                style = MaterialTheme.typography.bodySmall,
                fontWeight = FontWeight.SemiBold,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                textAlign = TextAlign.Center,
            )
        }
        Row(
            modifier = Modifier.align(Alignment.CenterEnd),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            var menuOpen by remember { mutableStateOf(false) }
            Box {
                IconButton(onClick = { menuOpen = true }) {
                    Icon(
                        imageVector = Icons.Filled.MoreVert,
                        contentDescription = "Más opciones",
                        tint = MaterialTheme.colorScheme.onSurface,
                    )
                }
                DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                    DropdownMenuItem(
                        text = { Text("Agregar a una lista") },
                        leadingIcon = { Icon(Icons.Filled.PlaylistAdd, contentDescription = null) },
                        onClick = {
                            menuOpen = false
                            onAddToPlaylist()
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
                        leadingIcon = {
                            Icon(
                                imageVector = if (download != null && !download.isActive) {
                                    Icons.Filled.DownloadDone
                                } else {
                                    Icons.Filled.Download
                                },
                                contentDescription = null,
                            )
                        },
                        onClick = {
                            menuOpen = false
                            onDownloadToggle()
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun PlayerContent(
    modifier: Modifier = Modifier,
    state: PlaybackUiState,
    recordingId: String,
    isFavorite: Boolean,
    onToggleFavorite: () -> Unit,
    onToggle: () -> Unit,
    onNext: () -> Unit,
    onPrevious: () -> Unit,
    onToggleShuffle: () -> Unit,
    onToggleRepeat: () -> Unit,
    onOpenQueue: () -> Unit,
    onSeek: (Long) -> Unit,
    onClearError: () -> Unit,
) {
    BoxWithConstraints(modifier.fillMaxWidth()) {
        val artSize = minOf(
            maxWidth - 8.dp,
            (maxHeight - 330.dp).coerceAtLeast(128.dp),
            330.dp,
        )
        Column(
            modifier = Modifier.fillMaxSize(),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Spacer(Modifier.height(2.dp))
            Box(contentAlignment = Alignment.Center) {
                Canvas(Modifier.size(artSize + 32.dp)) {
                    drawCircle(
                        brush = Brush.radialGradient(
                            colors = listOf(
                                ZoloGold.copy(alpha = 0.24f),
                                ZoloGold.copy(alpha = 0.06f),
                                Color.Transparent,
                            ),
                            radius = size.minDimension * 0.5f,
                        ),
                        radius = size.minDimension * 0.5f,
                    )
                }
                Crossfade(
                    targetState = state.artUrl,
                    animationSpec = tween(durationMillis = 350),
                    label = "cover",
                ) { artUrl ->
                    val shape = RoundedCornerShape(24.dp)
                    Box(
                        modifier = Modifier
                            .size(artSize)
                            .shadow(
                                elevation = 22.dp,
                                shape = shape,
                                ambientColor = Color.Black,
                                spotColor = Color.Black,
                            )
                            .clip(shape)
                            .border(1.dp, Color.White.copy(alpha = 0.08f), shape),
                    ) {
                        CoverArt(
                            url = artUrl,
                            name = state.title.orEmpty(),
                            size = artSize,
                            corner = 24.dp,
                        )
                    }
                }
            }
            Spacer(Modifier.height(12.dp))
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(Modifier.weight(1f)) {
                    Text(
                        text = state.title.orEmpty(),
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.Bold,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = state.artist.orEmpty(),
                        style = MaterialTheme.typography.bodyLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                IconButton(onClick = onToggleFavorite, enabled = recordingId.isNotBlank()) {
                    Icon(
                        imageVector = if (isFavorite) Icons.Filled.Favorite else Icons.Filled.FavoriteBorder,
                        contentDescription = if (isFavorite) "Quitar de favoritos" else "Agregar a favoritos",
                        tint = if (isFavorite) ZoloGold else MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.size(26.dp),
                    )
                }
            }

            val duration = state.durationMs.coerceAtLeast(0L)
            var dragging by remember { mutableStateOf(false) }
            var dragValue by remember { mutableFloatStateOf(0f) }
            val progress = if (duration > 0L) {
                (state.positionMs.toFloat() / duration.toFloat()).coerceIn(0f, 1f)
            } else {
                0f
            }
            val sliderValue = if (dragging) dragValue else progress
            val displayedPosition = if (dragging) (dragValue * duration).toLong() else state.positionMs
            val remaining = (duration - displayedPosition).coerceAtLeast(0L)

            Column(Modifier.fillMaxWidth().padding(top = 10.dp)) {
                ZoloSeekBar(
                    progress = sliderValue,
                    enabled = duration > 0L,
                    onDragStart = { dragging = true },
                    onDrag = { dragValue = it },
                    onDragEnd = {
                        if (duration > 0L) onSeek((dragValue * duration).toLong())
                        dragging = false
                    },
                )
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 2.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(
                        text = formatDuration(displayedPosition),
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Text(
                        text = "-${formatDuration(remaining)}",
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }

            Spacer(Modifier.height(14.dp))
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                ToggleControl(
                    icon = Icons.Filled.Shuffle,
                    contentDescription = if (state.shuffleEnabled) {
                        "Desactivar aleatorio"
                    } else {
                        "Activar aleatorio"
                    },
                    active = state.shuffleEnabled,
                    enabled = state.queue.size > 1,
                    onClick = onToggleShuffle,
                )
                IconButton(onClick = onPrevious, enabled = state.hasPrevious) {
                    Icon(
                        imageVector = Icons.Filled.SkipPrevious,
                        contentDescription = "Anterior",
                        tint = if (state.hasPrevious) {
                            MaterialTheme.colorScheme.onSurface
                        } else {
                            MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.4f)
                        },
                        modifier = Modifier.size(34.dp),
                    )
                }
                PlayPauseButton(
                    isPlaying = state.isPlaying,
                    isBuffering = state.isBuffering,
                    onClick = onToggle,
                )
                IconButton(onClick = onNext, enabled = state.hasNext) {
                    Icon(
                        imageVector = Icons.Filled.SkipNext,
                        contentDescription = "Siguiente",
                        tint = if (state.hasNext) {
                            MaterialTheme.colorScheme.onSurface
                        } else {
                            MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.4f)
                        },
                        modifier = Modifier.size(34.dp),
                    )
                }
                ToggleControl(
                    icon = if (state.repeatMode == Player.REPEAT_MODE_ONE) {
                        Icons.Filled.RepeatOne
                    } else {
                        Icons.Filled.Repeat
                    },
                    contentDescription = when (state.repeatMode) {
                        Player.REPEAT_MODE_ONE -> "Repetir una"
                        Player.REPEAT_MODE_ALL -> "Repetir todo"
                        else -> "Repetir"
                    },
                    active = state.repeatMode != Player.REPEAT_MODE_OFF,
                    enabled = state.queue.isNotEmpty(),
                    onClick = onToggleRepeat,
                )
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.End,
            ) {
                IconButton(onClick = onOpenQueue) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.QueueMusic,
                        contentDescription = "Mostrar cola",
                        tint = MaterialTheme.colorScheme.onSurface,
                    )
                }
            }

            if (state.error != null) {
                Spacer(Modifier.height(8.dp))
                Text(
                    text = state.error.orEmpty(),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.error,
                    textAlign = TextAlign.Center,
                )
                TextButton(onClick = onClearError) { Text("Cerrar aviso") }
            }
        }
    }
}

@Composable
private fun ToggleControl(
    icon: ImageVector,
    contentDescription: String,
    active: Boolean,
    enabled: Boolean,
    onClick: () -> Unit,
) {
    Box {
        IconButton(onClick = onClick, enabled = enabled) {
            Icon(
                imageVector = icon,
                contentDescription = contentDescription,
                tint = when {
                    !enabled -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.4f)
                    active -> ZoloGold
                    else -> MaterialTheme.colorScheme.onSurfaceVariant
                },
                modifier = Modifier.size(24.dp),
            )
        }
        if (active && enabled) {
            Box(
                Modifier
                    .align(Alignment.BottomCenter)
                    .padding(bottom = 5.dp)
                    .size(4.dp)
                    .clip(CircleShape)
                    .background(ZoloGold),
            )
        }
    }
}

@Composable
private fun PlayPauseButton(
    isPlaying: Boolean,
    isBuffering: Boolean,
    onClick: () -> Unit,
) {
    val shape = CircleShape
    Box(
        modifier = Modifier
            .size(72.dp)
            .shadow(
                elevation = 16.dp,
                shape = shape,
                ambientColor = ZoloGold.copy(alpha = 0.35f),
                spotColor = ZoloGold.copy(alpha = 0.35f),
            )
            .clip(shape)
            .background(ZoloGold)
            .clickable(onClick = onClick)
            .semantics { contentDescription = if (isPlaying) "Pausar" else "Reproducir" },
        contentAlignment = Alignment.Center,
    ) {
        if (isBuffering) {
            CircularProgressIndicator(
                modifier = Modifier.size(26.dp),
                color = Color.Black,
                strokeWidth = 2.5.dp,
            )
        } else {
            Icon(
                imageVector = if (isPlaying) Icons.Filled.Pause else Icons.Filled.PlayArrow,
                contentDescription = null,
                tint = Color.Black,
                modifier = Modifier.size(38.dp),
            )
        }
    }
}

@Composable
private fun ZoloSeekBar(
    progress: Float,
    enabled: Boolean,
    onDragStart: () -> Unit,
    onDrag: (Float) -> Unit,
    onDragEnd: () -> Unit,
) {
    val clamped = progress.coerceIn(0f, 1f)
    Canvas(
        modifier = Modifier
            .fillMaxWidth()
            .height(28.dp)
            .pointerInput(enabled) {
                if (!enabled) return@pointerInput
                awaitEachGesture {
                    val down = awaitFirstDown(requireUnconsumed = false)
                    val width = size.width.coerceAtLeast(1).toFloat()
                    onDragStart()
                    onDrag((down.position.x / width).coerceIn(0f, 1f))
                    drag(down.id) { change ->
                        change.consume()
                        onDrag((change.position.x / width).coerceIn(0f, 1f))
                    }
                    onDragEnd()
                }
            },
    ) {
        val centerY = size.height / 2f
        val trackHeight = 4.dp.toPx()
        val corner = CornerRadius(trackHeight / 2f, trackHeight / 2f)
        drawRoundRect(
            color = Color.White.copy(alpha = 0.18f),
            topLeft = Offset(0f, centerY - trackHeight / 2f),
            size = Size(size.width, trackHeight),
            cornerRadius = corner,
        )
        val activeWidth = size.width * clamped
        if (activeWidth > 0f) {
            drawRoundRect(
                color = ZoloGold,
                topLeft = Offset(0f, centerY - trackHeight / 2f),
                size = Size(activeWidth, trackHeight),
                cornerRadius = corner,
            )
        }
        val thumbRadius = 6.dp.toPx()
        val thumbX = activeWidth.coerceIn(thumbRadius, size.width - thumbRadius)
        drawCircle(
            color = ZoloGold,
            radius = thumbRadius,
            center = Offset(thumbX, centerY),
        )
    }
}
