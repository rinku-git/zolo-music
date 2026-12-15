package com.zolo.music.ui

import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.zolo.music.BuildConfig
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.theme.ZoloGraphite
import com.zolo.music.ui.theme.ZoloMuted
import com.zolo.music.ui.theme.ZoloTheme
import com.zolo.music.ui.viewmodel.LoginUiState
import com.zolo.music.ui.viewmodel.LoginViewModel

private val FieldShape = RoundedCornerShape(18.dp)
private val ButtonShape = RoundedCornerShape(16.dp)
private val FieldBackground = Color(0xFF141414)

@Composable
fun LoginScreen(viewModel: LoginViewModel = hiltViewModel()) {
    val ui by viewModel.ui.collectAsStateWithLifecycle()
    LoginContent(
        ui = ui,
        onUsername = viewModel::onUsername,
        onPassword = viewModel::onPassword,
        onTotp = viewModel::onTotp,
        onSubmit = viewModel::submit,
    )
}

@Composable
private fun LoginContent(
    ui: LoginUiState,
    onUsername: (String) -> Unit,
    onPassword: (String) -> Unit,
    onTotp: (String) -> Unit,
    onSubmit: () -> Unit,
) {
    val totpFocus = remember { FocusRequester() }
    var passwordVisible by rememberSaveable { mutableStateOf(false) }

    LaunchedEffect(ui.showTotp) {
        if (ui.showTotp) totpFocus.requestFocus()
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(ZoloGraphite),
    ) {
        LoginBackdrop(Modifier.fillMaxSize())

        Column(
            modifier = Modifier
                .fillMaxSize()
                .imePadding()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 28.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Spacer(Modifier.height(56.dp))
            ZoloMark()
            Spacer(Modifier.height(24.dp))
            Text(
                text = "Bienvenido",
                style = MaterialTheme.typography.headlineLarge,
                fontWeight = FontWeight.Bold,
                fontSize = 34.sp,
                color = MaterialTheme.colorScheme.onBackground,
            )
            Spacer(Modifier.height(8.dp))
            Text(
                text = "Tu música, sin límites.",
                style = MaterialTheme.typography.bodyLarge,
                color = ZoloMuted,
            )
            Spacer(Modifier.height(36.dp))

            LoginField(
                value = ui.username,
                onValueChange = onUsername,
                label = "Usuario",
                leading = Icons.Outlined.Person,
                enabled = !ui.loading,
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Next),
            )
            Spacer(Modifier.height(14.dp))
            LoginField(
                value = ui.password,
                onValueChange = onPassword,
                label = "Contraseña",
                leading = Icons.Outlined.Lock,
                enabled = !ui.loading,
                visualTransformation = if (passwordVisible) {
                    VisualTransformation.None
                } else {
                    PasswordVisualTransformation()
                },
                trailing = {
                    IconButton(
                        onClick = { passwordVisible = !passwordVisible },
                        modifier = Modifier.size(34.dp),
                    ) {
                        Icon(
                            imageVector = if (passwordVisible) {
                                Icons.Filled.VisibilityOff
                            } else {
                                Icons.Filled.Visibility
                            },
                            contentDescription = if (passwordVisible) {
                                "Ocultar contraseña"
                            } else {
                                "Mostrar contraseña"
                            },
                            tint = ZoloMuted,
                            modifier = Modifier.size(20.dp),
                        )
                    }
                },
                keyboardOptions = KeyboardOptions(
                    keyboardType = KeyboardType.Password,
                    imeAction = if (ui.showTotp) ImeAction.Next else ImeAction.Done,
                ),
                keyboardActions = KeyboardActions(onDone = { onSubmit() }),
            )
            if (ui.showTotp) {
                Spacer(Modifier.height(14.dp))
                LoginField(
                    value = ui.totp,
                    onValueChange = onTotp,
                    label = "Código de verificación",
                    leading = Icons.Outlined.Lock,
                    enabled = !ui.loading,
                    supportingText = "6 dígitos de tu app de autenticación",
                    modifier = Modifier.focusRequester(totpFocus),
                    keyboardOptions = KeyboardOptions(
                        keyboardType = KeyboardType.NumberPassword,
                        imeAction = ImeAction.Done,
                    ),
                    keyboardActions = KeyboardActions(onDone = { onSubmit() }),
                )
            }
            if (ui.error != null) {
                Spacer(Modifier.height(16.dp))
                Text(
                    text = ui.error.orEmpty(),
                    color = MaterialTheme.colorScheme.error,
                    style = MaterialTheme.typography.bodyMedium,
                    textAlign = TextAlign.Center,
                    modifier = Modifier.fillMaxWidth(),
                )
            }
            Spacer(Modifier.height(26.dp))
            Button(
                onClick = onSubmit,
                enabled = !ui.loading,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(56.dp)
                    .shadow(
                        elevation = 14.dp,
                        shape = ButtonShape,
                        ambientColor = ZoloGold.copy(alpha = 0.35f),
                        spotColor = ZoloGold.copy(alpha = 0.35f),
                    ),
                shape = ButtonShape,
                colors = ButtonDefaults.buttonColors(
                    containerColor = ZoloGold,
                    contentColor = Color.Black,
                    disabledContainerColor = ZoloGold.copy(alpha = 0.45f),
                    disabledContentColor = Color.Black.copy(alpha = 0.6f),
                ),
            ) {
                if (ui.loading) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(22.dp),
                        strokeWidth = 2.dp,
                        color = Color.Black,
                    )
                } else {
                    Text("Iniciar Sesión", fontWeight = FontWeight.SemiBold, fontSize = 17.sp)
                }
            }
            Spacer(Modifier.height(28.dp))
            Text(
                text = BuildConfig.API_BASE_URL,
                style = MaterialTheme.typography.labelSmall,
                color = ZoloMuted.copy(alpha = 0.45f),
                textAlign = TextAlign.Center,
            )
            Spacer(Modifier.height(32.dp))
        }
    }
}

@Composable
private fun LoginField(
    value: String,
    onValueChange: (String) -> Unit,
    label: String,
    leading: ImageVector,
    enabled: Boolean,
    modifier: Modifier = Modifier,
    visualTransformation: VisualTransformation = VisualTransformation.None,
    trailing: (@Composable () -> Unit)? = null,
    supportingText: String? = null,
    keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    keyboardActions: KeyboardActions = KeyboardActions.Default,
) {
    val interaction = remember { MutableInteractionSource() }
    val focused by interaction.collectIsFocusedAsState()

    val borderColor = when {
        !enabled -> Color(0xFF222222)
        focused -> ZoloGold
        else -> Color(0xFF2B2B2B)
    }
    val labelColor = when {
        !enabled -> ZoloMuted.copy(alpha = 0.5f)
        focused -> ZoloGold
        else -> ZoloMuted.copy(alpha = 0.8f)
    }
    val textColor = if (enabled) {
        MaterialTheme.colorScheme.onSurface
    } else {
        ZoloMuted.copy(alpha = 0.6f)
    }

    Column(modifier.fillMaxWidth()) {
        BasicTextField(
            value = value,
            onValueChange = onValueChange,
            modifier = Modifier.fillMaxWidth(),
            enabled = enabled,
            singleLine = true,
            textStyle = MaterialTheme.typography.bodyLarge.copy(
                color = textColor,
                fontWeight = FontWeight.Medium,
                fontSize = 16.sp,
            ),
            cursorBrush = SolidColor(ZoloGold),
            visualTransformation = visualTransformation,
            keyboardOptions = keyboardOptions,
            keyboardActions = keyboardActions,
            interactionSource = interaction,
            decorationBox = { innerTextField ->
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(FieldShape)
                        .background(FieldBackground)
                        .border(width = 1.2.dp, color = borderColor, shape = FieldShape)
                        .padding(horizontal = 16.dp, vertical = 11.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(
                        imageVector = leading,
                        contentDescription = null,
                        tint = labelColor,
                        modifier = Modifier.size(22.dp),
                    )
                    Spacer(Modifier.width(12.dp))
                    Column(Modifier.weight(1f)) {
                        Text(
                            text = label,
                            style = MaterialTheme.typography.labelMedium,
                            color = labelColor,
                            fontSize = 13.sp,
                        )
                        Spacer(Modifier.height(2.dp))
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 21.dp),
                            contentAlignment = Alignment.CenterStart,
                        ) {
                            innerTextField()
                        }
                    }
                    if (trailing != null) {
                        Spacer(Modifier.width(4.dp))
                        trailing()
                    }
                }
            },
        )
        if (supportingText != null) {
            Text(
                text = supportingText,
                style = MaterialTheme.typography.bodySmall,
                color = ZoloMuted.copy(alpha = 0.75f),
                modifier = Modifier.padding(start = 18.dp, top = 6.dp),
            )
        }
    }
}

/** Halo cálido detrás del isotipo, similar al de la referencia. */
@Composable
private fun LoginBackdrop(modifier: Modifier = Modifier) {
    Canvas(modifier) {
        drawRect(
            brush = Brush.radialGradient(
                colors = listOf(
                    ZoloGold.copy(alpha = 0.16f),
                    ZoloGold.copy(alpha = 0.05f),
                    Color.Transparent,
                ),
                center = Offset(size.width / 2f, size.height * 0.24f),
                radius = size.width * 1.05f,
            ),
        )
    }
}

@Composable
private fun ZoloMark() {
    val glow = rememberInfiniteTransition(label = "logo-glow")
    val glowAlpha by glow.animateFloat(
        initialValue = 0.55f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 2600, easing = FastOutSlowInEasing),
            repeatMode = RepeatMode.Reverse,
        ),
        label = "logo-glow-alpha",
    )

    Box(
        modifier = Modifier.size(148.dp),
        contentAlignment = Alignment.Center,
    ) {
        Canvas(Modifier.fillMaxSize()) {
            drawCircle(
                brush = Brush.radialGradient(
                    colors = listOf(
                        ZoloGold.copy(alpha = 0.22f * glowAlpha),
                        ZoloGold.copy(alpha = 0.07f * glowAlpha),
                        Color.Transparent,
                    ),
                    radius = size.minDimension * 0.5f,
                ),
                radius = size.minDimension * 0.5f,
            )
        }
        Box(
            modifier = Modifier
                .size(104.dp)
                .shadow(
                    elevation = 22.dp,
                    shape = CircleShape,
                    ambientColor = ZoloGold.copy(alpha = 0.35f),
                    spotColor = ZoloGold.copy(alpha = 0.35f),
                )
                .clip(CircleShape)
                .background(
                    Brush.radialGradient(
                        colors = listOf(Color(0xFF1D190A), Color(0xFF101010)),
                    ),
                )
                .border(width = 2.dp, color = ZoloGold, shape = CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            ZoloWaveMark(Modifier.size(width = 58.dp, height = 44.dp))
        }
    }
}

@Preview(
    name = "Login",
    showBackground = true,
    backgroundColor = 0xFF0A0A0A,
    widthDp = 393,
    heightDp = 852,
)
@Composable
private fun LoginPreview() {
    ZoloTheme {
        LoginContent(
            ui = LoginUiState(username = "marcos_audio"),
            onUsername = {},
            onPassword = {},
            onTotp = {},
            onSubmit = {},
        )
    }
}
