package com.zolo.music.ui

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
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.DeleteOutline
import androidx.compose.material.icons.filled.GraphicEq
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.media3.common.Player
import com.zolo.music.playback.QueueItemUi
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.theme.ZoloGraphite
import com.zolo.music.ui.viewmodel.PlayerViewModel

private data class QueueSnapshot(
    val queue: List<QueueItemUi>,
    val currentIndex: Int,
    val shuffleEnabled: Boolean,
    val repeatMode: Int,
)

@Composable
fun QueueScreen(
    onBack: () -> Unit,
    viewModel: PlayerViewModel = hiltViewModel(),
) {
    val playbackState = viewModel.state.collectAsStateWithLifecycle()
    val snapshot by remember {
        derivedStateOf {
            val p = playbackState.value
            QueueSnapshot(
                queue = p.queue,
                currentIndex = p.currentIndex,
                shuffleEnabled = p.shuffleEnabled,
                repeatMode = p.repeatMode,
            )
        }
    }
    var confirmClear by remember { mutableStateOf(false) }

    val subtitle = if (snapshot.queue.isEmpty()) {
        null
    } else {
        listOfNotNull(
            "${snapshot.queue.size} pistas",
            "Aleatorio".takeIf { snapshot.shuffleEnabled },
            when (snapshot.repeatMode) {
                Player.REPEAT_MODE_ALL -> "Repetir todo"
                Player.REPEAT_MODE_ONE -> "Repetir una"
                else -> null
            },
        ).joinToString(" · ")
    }

    Column(
        Modifier
            .fillMaxSize()
            .background(ZoloGraphite)
            .navigationBarsPadding(),
    ) {
        ZoloTopBar(
            title = "Cola",
            subtitle = subtitle,
            onBack = onBack,
            actions = {
                if (snapshot.queue.isNotEmpty()) {
                    TextButton(onClick = { confirmClear = true }) {
                        Text("Vaciar", color = MaterialTheme.colorScheme.error)
                    }
                }
            },
        )

        if (snapshot.queue.isEmpty()) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(horizontal = 32.dp)
                    .padding(bottom = 48.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center,
            ) {
                ZoloWaveMark(Modifier.size(width = 64.dp, height = 48.dp))
                Spacer(Modifier.height(24.dp))
                Text(
                    text = "La cola está vacía",
                    style = MaterialTheme.typography.titleLarge,
                    fontWeight = FontWeight.Bold,
                )
                Spacer(Modifier.height(8.dp))
                Text(
                    text = "Reproduce un álbum, artista o pista para llenarla.",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        } else {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 8.dp),
            ) {
                itemsIndexed(
                    items = snapshot.queue,
                    key = { _, item -> "${item.mediaId}-${item.windowIndex}" },
                ) { index, item ->
                    QueueRow(
                        item = item,
                        current = index == snapshot.currentIndex,
                        played = index < snapshot.currentIndex,
                        onClick = { viewModel.playQueueItem(item.windowIndex) },
                        onRemove = { viewModel.removeQueueItem(item.windowIndex) },
                    )
                }
            }
        }
    }

    if (confirmClear) {
        AlertDialog(
            onDismissRequest = { confirmClear = false },
            title = { Text("Vaciar la cola") },
            text = {
                Text(
                    "Se quitarán ${snapshot.queue.size} pistas de la cola y se detendrá la reproducción.",
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        confirmClear = false
                        viewModel.clearQueue()
                    },
                ) {
                    Text("Vaciar", color = MaterialTheme.colorScheme.error)
                }
            },
            dismissButton = {
                TextButton(onClick = { confirmClear = false }) { Text("Cancelar") }
            },
        )
    }
}

@Composable
private fun QueueRow(
    item: QueueItemUi,
    current: Boolean,
    played: Boolean,
    onClick: () -> Unit,
    onRemove: () -> Unit,
) {
    val shape = RoundedCornerShape(14.dp)
    val rowModifier = if (current) {
        Modifier
            .fillMaxWidth()
            .padding(vertical = 3.dp)
            .clip(shape)
            .background(MaterialTheme.colorScheme.surface)
            .border(1.dp, ZoloGold.copy(alpha = 0.45f), shape)
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 8.dp)
    } else {
        Modifier
            .fillMaxWidth()
            .alpha(if (played) 0.55f else 1f)
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 8.dp)
    }

    Row(
        modifier = rowModifier,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        CoverArt(url = item.artUrl, name = item.title, size = 48.dp, corner = 8.dp)
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(
                text = item.title,
                style = MaterialTheme.typography.bodyLarge,
                fontWeight = if (current) FontWeight.SemiBold else FontWeight.Normal,
                color = if (current) ZoloGold else MaterialTheme.colorScheme.onSurface,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            item.artist?.takeIf { it.isNotBlank() }?.let { artist ->
                Text(
                    text = artist,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        val durationMs = item.durationMs
        if (durationMs != null && durationMs > 0) {
            Text(
                text = formatDuration(durationMs),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.width(4.dp))
        }
        if (current) {
            Icon(
                imageVector = Icons.Filled.GraphicEq,
                contentDescription = "Reproduciendo",
                tint = ZoloGold,
                modifier = Modifier
                    .padding(horizontal = 8.dp)
                    .size(20.dp),
            )
        } else {
            var menuOpen by remember { mutableStateOf(false) }
            Box {
                IconButton(onClick = { menuOpen = true }) {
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
                        text = { Text("Quitar de la cola") },
                        leadingIcon = { Icon(Icons.Filled.DeleteOutline, contentDescription = null) },
                        onClick = {
                            menuOpen = false
                            onRemove()
                        },
                    )
                }
            }
        }
    }
}
