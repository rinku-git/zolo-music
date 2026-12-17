package com.zolo.music.ui

import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.DeleteOutline
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.filled.Image
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.MusicNote
import androidx.compose.material.icons.filled.PhoneAndroid
import androidx.compose.material.icons.filled.PhotoCamera
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Wifi
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil3.compose.AsyncImage
import com.zolo.music.BuildConfig
import com.zolo.music.data.SessionUser
import com.zolo.music.data.api.UserSessionDto
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.theme.ZoloGraphite
import com.zolo.music.ui.theme.ZoloMuted
import com.zolo.music.ui.theme.ZoloSurface
import com.zolo.music.ui.theme.ZoloSurfaceVariant
import com.zolo.music.ui.viewmodel.ServerStatus
import com.zolo.music.ui.viewmodel.SettingsViewModel
import com.zolo.music.ui.viewmodel.platformLabel
import com.zolo.music.ui.viewmodel.sessionLabel
import java.time.Duration
import java.time.Instant

@Composable
fun SettingsScreen(
    user: SessionUser,
    onLogout: () -> Unit,
    onDownloadsClick: () -> Unit,
    onPrivacyClick: () -> Unit,
    viewModel: SettingsViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val wifiOnly by viewModel.wifiOnlyDownloads.collectAsStateWithLifecycle()
    val downloads by viewModel.downloads.collectAsStateWithLifecycle()
    val pendingPlays by viewModel.pendingPlays.collectAsStateWithLifecycle()
    val context = LocalContext.current

    var confirmLogout by rememberSaveable { mutableStateOf(false) }
    var confirmClearDownloads by rememberSaveable { mutableStateOf(false) }
    var confirmClearCache by rememberSaveable { mutableStateOf(false) }
    var confirmClearHistory by rememberSaveable { mutableStateOf(false) }
    var confirmRevokeOthers by rememberSaveable { mutableStateOf(false) }
    var confirmRemoveAvatar by rememberSaveable { mutableStateOf(false) }
    var revokeTarget by rememberSaveable { mutableStateOf<String?>(null) }

    val pickAvatar = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) viewModel.uploadAvatar(uri)
    }

    LaunchedEffect(state.notice) {
        val message = state.notice ?: return@LaunchedEffect
        Toast.makeText(context, message, Toast.LENGTH_SHORT).show()
        viewModel.consumeNotice()
    }

    val otherSessions = state.sessions.count { !it.current }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(ZoloGraphite)
            .statusBarsPadding(),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 20.dp, end = 20.dp, top = 10.dp, bottom = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            ZoloWaveMark(Modifier.size(width = 30.dp, height = 22.dp))
            Spacer(Modifier.width(10.dp))
            Text(
                text = "Ajustes",
                style = MaterialTheme.typography.headlineMedium,
                fontWeight = FontWeight.Bold,
            )
        }

        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(bottom = 28.dp),
        ) {
            item(key = "account") {
                SettingsSectionTitle("Cuenta")
                SettingsCard {
                    AccountHeader(user)
                    SettingsDivider()
                    SettingsRow(
                        icon = Icons.Filled.PhotoCamera,
                        title = "Cambiar foto",
                        subtitle = if (state.avatarBusy) "Subiendo imagen…" else "Elige una imagen de tu galería",
                        enabled = !state.avatarBusy,
                        onClick = {
                            pickAvatar.launch(
                                PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly),
                            )
                        },
                        trailing = {
                            if (state.avatarBusy) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(20.dp),
                                    strokeWidth = 2.dp,
                                    color = ZoloGold,
                                )
                            } else {
                                Icon(
                                    imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                    contentDescription = null,
                                    tint = ZoloMuted,
                                )
                            }
                        },
                    )
                    if (!user.avatarUrl.isNullOrBlank()) {
                        SettingsDivider()
                        SettingsRow(
                            icon = Icons.Filled.DeleteOutline,
                            title = "Quitar foto",
                            subtitle = "Volver a mostrar las iniciales",
                            enabled = !state.avatarBusy,
                            destructive = true,
                            onClick = { confirmRemoveAvatar = true },
                        )
                    }
                    SettingsDivider()
                    SettingsRow(
                        icon = Icons.AutoMirrored.Filled.Logout,
                        title = "Cerrar sesión",
                        subtitle = "Salir de esta cuenta en este dispositivo",
                        destructive = true,
                        onClick = { confirmLogout = true },
                        trailing = {
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.error,
                            )
                        },
                    )
                }
            }

            item(key = "playback") {
                SettingsSectionTitle("Reproducción")
                SettingsCard {
                    SettingsRow(
                        icon = Icons.Filled.Wifi,
                        title = "Descargar solo por Wi-Fi",
                        subtitle = if (wifiOnly) "Las descargas esperan a una red Wi-Fi" else "Permitir descargas con datos móviles",
                        trailing = {
                            Switch(
                                checked = wifiOnly,
                                onCheckedChange = viewModel::setWifiOnlyDownloads,
                                colors = SwitchDefaults.colors(
                                    checkedThumbColor = Color.Black,
                                    checkedTrackColor = ZoloGold,
                                    uncheckedThumbColor = ZoloMuted,
                                    uncheckedTrackColor = ZoloSurfaceVariant,
                                    uncheckedBorderColor = MaterialTheme.colorScheme.outline,
                                ),
                            )
                        },
                    )
                    SettingsDivider()
                    SettingsRow(
                        icon = Icons.Filled.MusicNote,
                        title = "Calidad de audio",
                        subtitle = "Original (MP3)",
                    )
                    SettingsDivider()
                    SettingsRow(
                        icon = Icons.Filled.CheckCircle,
                        title = "Escuchas pendientes",
                        subtitle = when {
                            pendingPlays == 0 -> "Todo enviado al servidor"
                            pendingPlays == 1 -> "1 escucha esperando conexión"
                            else -> "$pendingPlays escuchas esperando conexión"
                        },
                        trailing = if (pendingPlays > 0) {
                            {
                                TextButton(onClick = viewModel::retryPendingPlays) {
                                    Text("Reintentar", color = ZoloGold)
                                }
                            }
                        } else {
                            null
                        },
                    )
                }
            }

            item(key = "storage") {
                SettingsSectionTitle("Almacenamiento")
                SettingsCard {
                    SettingsRow(
                        icon = Icons.Filled.Download,
                        title = "Descargas",
                        subtitle = "${downloads.completed.size} ${if (downloads.completed.size == 1) "pista" else "pistas"} · ${formatBytes(downloads.totalBytes)}",
                        onClick = onDownloadsClick,
                        trailing = {
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                contentDescription = null,
                                tint = ZoloMuted,
                            )
                        },
                    )
                    SettingsDivider()
                    SettingsRow(
                        icon = Icons.Filled.DeleteOutline,
                        title = "Borrar todas las descargas",
                        subtitle = if (downloads.items.isEmpty()) "No hay descargas" else "Se eliminan del dispositivo",
                        enabled = downloads.items.isNotEmpty(),
                        destructive = true,
                        onClick = { confirmClearDownloads = true },
                    )
                    SettingsDivider()
                    SettingsRow(
                        icon = Icons.Filled.Image,
                        title = "Caché de imágenes",
                        subtitle = formatBytes(state.cacheBytes),
                        trailing = {
                            TextButton(
                                onClick = { confirmClearCache = true },
                                enabled = state.cacheBytes > 0L,
                            ) {
                                Text(
                                    "Borrar",
                                    color = if (state.cacheBytes > 0L) ZoloGold else ZoloMuted,
                                )
                            }
                        },
                    )
                    SettingsDivider()
                    SettingsRow(
                        icon = Icons.Filled.History,
                        title = "Historial local",
                        subtitle = "Escuchado recientemente en este dispositivo",
                        trailing = {
                            TextButton(onClick = { confirmClearHistory = true }) {
                                Text("Borrar", color = ZoloGold)
                            }
                        },
                    )
                }
            }

            item(key = "devices") {
                SettingsSectionTitle("Dispositivos conectados")
                SettingsCard {
                    when {
                        state.sessionsLoading && state.sessions.isEmpty() -> {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 16.dp, vertical = 18.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                CircularProgressIndicator(
                                    modifier = Modifier.size(18.dp),
                                    strokeWidth = 2.dp,
                                    color = ZoloGold,
                                )
                                Spacer(Modifier.width(12.dp))
                                Text(
                                    text = "Cargando sesiones…",
                                    style = MaterialTheme.typography.bodyMedium,
                                    color = ZoloMuted,
                                )
                            }
                        }
                        state.sessionsError != null && state.sessions.isEmpty() -> {
                            SettingsRow(
                                icon = Icons.Filled.Refresh,
                                title = "No se pudieron cargar las sesiones",
                                subtitle = state.sessionsError,
                                onClick = viewModel::refreshSessions,
                                trailing = {
                                    Text("Reintentar", color = ZoloGold, fontWeight = FontWeight.SemiBold)
                                },
                            )
                        }
                        else -> {
                            state.sessions.forEachIndexed { index, session ->
                                if (index > 0) SettingsDivider()
                                SessionRow(
                                    session = session,
                                    busy = state.sessionsBusy,
                                    onRevoke = { revokeTarget = session.id },
                                )
                            }
                            if (state.sessionsError != null) {
                                SettingsDivider()
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 16.dp, vertical = 10.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Text(
                                        text = state.sessionsError.orEmpty(),
                                        modifier = Modifier.weight(1f),
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.error,
                                    )
                                    TextButton(onClick = viewModel::refreshSessions) {
                                        Text("Reintentar", color = ZoloGold)
                                    }
                                }
                            }
                            if (otherSessions > 0) {
                                SettingsDivider()
                                SettingsRow(
                                    icon = Icons.AutoMirrored.Filled.Logout,
                                    title = "Cerrar sesión en otros dispositivos",
                                    subtitle = if (otherSessions == 1) "1 sesión activa además de esta" else "$otherSessions sesiones activas además de esta",
                                    destructive = true,
                                    enabled = !state.sessionsBusy,
                                    onClick = { confirmRevokeOthers = true },
                                )
                            }
                        }
                    }
                }
            }

            item(key = "privacy") {
                SettingsSectionTitle("Privacidad")
                SettingsCard {
                    SettingsRow(
                        icon = Icons.Filled.Lock,
                        title = "Política de privacidad",
                        subtitle = "Cómo tratamos tus escuchas",
                        onClick = onPrivacyClick,
                        trailing = {
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                                contentDescription = null,
                                tint = ZoloMuted,
                            )
                        },
                    )
                }
            }

            item(key = "about") {
                SettingsSectionTitle("Acerca de")
                SettingsCard {
                    SettingsRow(
                        icon = Icons.Filled.Info,
                        title = "Zolo",
                        subtitle = "Versión ${BuildConfig.VERSION_NAME} (${BuildConfig.VERSION_CODE})",
                    )
                    SettingsDivider()
                    SettingsRow(
                        icon = Icons.Filled.PhoneAndroid,
                        title = "Servidor",
                        subtitle = serverHost(),
                    )
                    SettingsDivider()
                    SettingsRow(
                        icon = Icons.Filled.Refresh,
                        title = "Estado del servidor",
                        subtitle = when (val status = state.serverStatus) {
                            ServerStatus.Idle -> "Sin comprobar"
                            ServerStatus.Checking -> "Comprobando…"
                            ServerStatus.Offline -> "Sin conexión"
                            is ServerStatus.Online ->
                                if (status.version.isBlank()) "Conectado" else "Conectado · v${status.version}"
                        },
                        trailing = {
                            IconButton(
                                onClick = viewModel::checkServer,
                                enabled = state.serverStatus != ServerStatus.Checking,
                            ) {
                                if (state.serverStatus == ServerStatus.Checking) {
                                    CircularProgressIndicator(
                                        modifier = Modifier.size(18.dp),
                                        strokeWidth = 2.dp,
                                        color = ZoloGold,
                                    )
                                } else {
                                    Icon(
                                        imageVector = Icons.Filled.Refresh,
                                        contentDescription = "Comprobar servidor",
                                        tint = ZoloGold,
                                    )
                                }
                            }
                        },
                    )
                }
            }
        }
    }

    if (confirmLogout) {
        ConfirmDialog(
            title = "Cerrar sesión",
            text = "Se cerrará tu sesión en este dispositivo. Tus descargas e historial local se conservan.",
            confirmLabel = "Cerrar sesión",
            onConfirm = {
                confirmLogout = false
                onLogout()
            },
            onDismiss = { confirmLogout = false },
        )
    }
    if (confirmClearDownloads) {
        ConfirmDialog(
            title = "Borrar descargas",
            text = "Se eliminarán las ${downloads.items.size} pistas descargadas en este dispositivo. La biblioteca y tus listas no cambian.",
            confirmLabel = "Borrar todo",
            onConfirm = {
                confirmClearDownloads = false
                viewModel.clearDownloads()
            },
            onDismiss = { confirmClearDownloads = false },
        )
    }
    if (confirmClearCache) {
        ConfirmDialog(
            title = "Borrar caché de imágenes",
            text = "Se borrarán las portadas guardadas temporalmente. Se volverán a descargar cuando hagan falta.",
            confirmLabel = "Borrar caché",
            onConfirm = {
                confirmClearCache = false
                viewModel.clearImageCache()
            },
            onDismiss = { confirmClearCache = false },
        )
    }
    if (confirmClearHistory) {
        ConfirmDialog(
            title = "Borrar historial local",
            text = "Se vaciará «Escuchado recientemente» en este dispositivo. Tu historial en el servidor no se modifica.",
            confirmLabel = "Borrar historial",
            onConfirm = {
                confirmClearHistory = false
                viewModel.clearLocalHistory()
            },
            onDismiss = { confirmClearHistory = false },
        )
    }
    if (confirmRemoveAvatar) {
        ConfirmDialog(
            title = "Quitar foto",
            text = "Tu perfil volverá a mostrar las iniciales. Podrás subir otra foto cuando quieras.",
            confirmLabel = "Quitar foto",
            onConfirm = {
                confirmRemoveAvatar = false
                viewModel.removeAvatar()
            },
            onDismiss = { confirmRemoveAvatar = false },
        )
    }
    if (confirmRevokeOthers) {
        ConfirmDialog(
            title = "Cerrar otras sesiones",
            text = "Se cerrará la sesión en los demás dispositivos conectados. Solo esta sesión seguirá activa.",
            confirmLabel = "Cerrar las demás",
            onConfirm = {
                confirmRevokeOthers = false
                viewModel.revokeOtherSessions()
            },
            onDismiss = { confirmRevokeOthers = false },
        )
    }
    val target = revokeTarget?.let { id -> state.sessions.firstOrNull { it.id == id } }
    if (target != null) {
        ConfirmDialog(
            title = "Cerrar sesión",
            text = "Se cerrará la sesión en ${sessionLabel(target)}. Tendrás que iniciar sesión de nuevo en ese dispositivo.",
            confirmLabel = "Cerrar sesión",
            onConfirm = {
                revokeTarget = null
                viewModel.revokeSession(target)
            },
            onDismiss = { revokeTarget = null },
        )
    }
}

@Composable
private fun AccountHeader(user: SessionUser) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            modifier = Modifier
                .size(56.dp)
                .clip(CircleShape)
                .background(
                    Brush.radialGradient(
                        colors = listOf(Color(0xFF2B2408), Color(0xFF151515)),
                    ),
                )
                .border(1.5.dp, ZoloGold.copy(alpha = 0.85f), CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = user.username.trim().firstOrNull()?.uppercaseChar()?.toString().orEmpty().ifBlank { "Z" },
                color = ZoloGold,
                fontWeight = FontWeight.Bold,
                fontSize = 22.sp,
            )
            val avatarRequest = rememberZoloImageRequest(user.avatarUrl)
            if (avatarRequest != null) {
                AsyncImage(
                    model = avatarRequest,
                    contentDescription = "Foto de perfil",
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.matchParentSize().clip(CircleShape),
                )
            }
        }
        Spacer(Modifier.width(14.dp))
        Column(Modifier.weight(1f)) {
            Text(
                text = user.username,
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.Bold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.height(2.dp))
            Text(
                text = if (user.role == "admin") "Administrador" else "Escucha",
                style = MaterialTheme.typography.bodySmall,
                color = ZoloMuted,
            )
            Spacer(Modifier.height(2.dp))
            Text(
                text = if (user.totpEnabled) "Verificación en dos pasos activa" else "Verificación en dos pasos sin configurar",
                style = MaterialTheme.typography.labelSmall,
                color = if (user.totpEnabled) ZoloGold else ZoloMuted,
            )
        }
    }
}

@Composable
private fun SessionRow(
    session: UserSessionDto,
    busy: Boolean,
    onRevoke: () -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            modifier = Modifier
                .size(36.dp)
                .clip(RoundedCornerShape(10.dp))
                .background(ZoloSurfaceVariant),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = Icons.Filled.PhoneAndroid,
                contentDescription = null,
                tint = ZoloGold,
                modifier = Modifier.size(19.dp),
            )
        }
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(
                text = sessionLabel(session),
                style = MaterialTheme.typography.bodyLarge,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.height(2.dp))
            Text(
                text = "${platformLabel(session.platform)} · ${sessionSeen(session)}",
                style = MaterialTheme.typography.bodySmall,
                color = ZoloMuted,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (session.current) {
            Text(
                text = "Este dispositivo",
                modifier = Modifier
                    .clip(RoundedCornerShape(20.dp))
                    .background(ZoloGold.copy(alpha = 0.14f))
                    .padding(horizontal = 10.dp, vertical = 5.dp),
                style = MaterialTheme.typography.labelSmall,
                color = ZoloGold,
                fontWeight = FontWeight.SemiBold,
            )
        } else {
            IconButton(onClick = onRevoke, enabled = !busy) {
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.Logout,
                    contentDescription = "Cerrar sesión en ${sessionLabel(session)}",
                    tint = MaterialTheme.colorScheme.error,
                )
            }
        }
    }
}

@Composable
private fun SettingsSectionTitle(title: String) {
    Text(
        text = title.uppercase(),
        modifier = Modifier.padding(start = 24.dp, end = 20.dp, top = 22.dp, bottom = 8.dp),
        style = MaterialTheme.typography.labelSmall,
        color = ZoloGold,
        fontWeight = FontWeight.Bold,
        letterSpacing = 1.2.sp,
    )
}

@Composable
private fun SettingsCard(content: @Composable () -> Unit) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp)
            .clip(RoundedCornerShape(18.dp))
            .background(ZoloSurface),
    ) {
        content()
    }
}

@Composable
private fun SettingsDivider() {
    HorizontalDivider(
        modifier = Modifier.padding(start = 64.dp, end = 16.dp),
        color = MaterialTheme.colorScheme.outline.copy(alpha = 0.35f),
    )
}

@Composable
private fun SettingsRow(
    icon: ImageVector,
    title: String,
    subtitle: String? = null,
    onClick: (() -> Unit)? = null,
    enabled: Boolean = true,
    destructive: Boolean = false,
    trailing: (@Composable () -> Unit)? = null,
) {
    val contentColor = when {
        !enabled -> ZoloMuted.copy(alpha = 0.5f)
        destructive -> MaterialTheme.colorScheme.error
        else -> MaterialTheme.colorScheme.onSurface
    }
    val iconTint = when {
        !enabled -> ZoloMuted.copy(alpha = 0.5f)
        destructive -> MaterialTheme.colorScheme.error
        else -> ZoloGold
    }
    val rowModifier = Modifier
        .fillMaxWidth()
        .then(if (onClick != null && enabled) Modifier.clickable(onClick = onClick) else Modifier)
        .padding(horizontal = 16.dp, vertical = 12.dp)

    Row(
        modifier = rowModifier,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            modifier = Modifier
                .size(36.dp)
                .clip(RoundedCornerShape(10.dp))
                .background(ZoloSurfaceVariant),
            contentAlignment = Alignment.Center,
        ) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                tint = iconTint,
                modifier = Modifier.size(19.dp),
            )
        }
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(
                text = title,
                style = MaterialTheme.typography.bodyLarge,
                fontWeight = FontWeight.SemiBold,
                color = contentColor,
            )
            if (subtitle != null) {
                Spacer(Modifier.height(2.dp))
                Text(
                    text = subtitle,
                    style = MaterialTheme.typography.bodySmall,
                    color = if (destructive && enabled) contentColor.copy(alpha = 0.8f) else ZoloMuted,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        if (trailing != null) {
            Spacer(Modifier.width(8.dp))
            trailing()
        }
    }
}

@Composable
private fun ConfirmDialog(
    title: String,
    text: String,
    confirmLabel: String,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = { Text(text) },
        confirmButton = {
            TextButton(onClick = onConfirm) {
                Text(confirmLabel, color = MaterialTheme.colorScheme.error)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("Cancelar") }
        },
    )
}

private fun sessionSeen(session: UserSessionDto): String {
    val instant = runCatching { Instant.parse(session.lastSeen.orEmpty()) }.getOrNull()
        ?: return "Actividad reciente"
    val elapsed = Duration.between(instant, Instant.now())
    val minutes = elapsed.toMinutes().coerceAtLeast(0)
    return when {
        minutes < 1 -> "Activa ahora"
        minutes < 60 -> "hace $minutes min"
        minutes < 1440 -> "hace ${minutes / 60} h"
        else -> "hace ${minutes / 1440} ${if (minutes / 1440 == 1L) "día" else "días"}"
    }
}

private fun serverHost(): String =
    BuildConfig.API_BASE_URL.removePrefix("https://").removePrefix("http://").trimEnd('/')
