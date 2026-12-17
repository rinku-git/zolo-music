package com.zolo.music.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.zolo.music.ui.theme.ZoloGold
import com.zolo.music.ui.theme.ZoloGraphite
import com.zolo.music.ui.theme.ZoloMuted
import com.zolo.music.ui.theme.ZoloSurface
import com.zolo.music.ui.theme.ZoloText

@Composable
fun PrivacyScreen(onBack: () -> Unit) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(ZoloGraphite),
    ) {
        ZoloTopBar(
            title = "Privacidad",
            subtitle = "Política de privacidad",
            onBack = onBack,
        )
        Column(
            modifier = Modifier
                .fillMaxSize()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp)
                .padding(top = 8.dp, bottom = 32.dp),
        ) {
            PrivacyIntro(
                "Zolo registra qué pistas se reproducen para construir recomendaciones y " +
                    "estadísticas globales, como las canciones populares de un artista y los " +
                    "artistas similares. Aquí se explica qué se guarda y durante cuánto tiempo.",
            )

            Spacer(Modifier.height(18.dp))
            PrivacyBullet(
                title = "Qué se guarda",
                body = "La grabación reproducida, la fecha y hora, el tiempo escuchado y si la " +
                    "pista se completó. No se guarda el historial de navegación ni datos del dispositivo.",
            )
            PrivacyBullet(
                title = "Cuándo cuenta",
                body = "Una reproducción se registra cuando se escuchan al menos 30 segundos o la " +
                    "mitad de la pista, lo que ocurra primero.",
            )
            PrivacyBullet(
                title = "Base del tratamiento",
                body = "Interés legítimo en ofrecer recomendaciones y estadísticas agregadas " +
                    "dentro del servicio.",
            )
            PrivacyBullet(
                title = "Sin opción de desactivar",
                body = "El registro está siempre activo mientras uses la app. Si no quieres que se " +
                    "registren tus reproducciones, no uses el servicio.",
            )
            PrivacyBullet(
                title = "Retención",
                body = "Los eventos individuales se conservan 12 meses. Los datos agregados " +
                    "(recuentos, similitudes) no identifican a personas y pueden conservarse sin plazo.",
            )
            PrivacyBullet(
                title = "Acceso",
                body = "Tu historial reciente solo lo ves tú. Los demás usuarios únicamente ven " +
                    "agregados globales; nunca tu historial ni tu identidad.",
            )
            PrivacyBullet(
                title = "Eliminación",
                body = "Al borrar tu cuenta se eliminan tus escuchas. También puedes borrar el " +
                    "historial local de este dispositivo desde Ajustes sin afectar al servidor.",
            )
            PrivacyBullet(
                title = "Cesión a terceros",
                body = "No se envía el historial a servicios externos; los cálculos de populares " +
                    "y similares se hacen en nuestros servidores.",
            )
            PrivacyBullet(
                title = "Foto de perfil",
                body = "Es opcional. Si subes una desde Ajustes, se guarda en nuestro " +
                    "almacenamiento para mostrarla en la app y puedes quitarla en cualquier " +
                    "momento. Al borrar tu cuenta se elimina también la foto.",
            )

            Spacer(Modifier.height(22.dp))
            Text(
                text = "Contacto",
                style = MaterialTheme.typography.titleMedium,
                fontWeight = FontWeight.Bold,
                color = ZoloGold,
            )
            Spacer(Modifier.height(8.dp))
            Text(
                text = "Para ejercer tus derechos o resolver dudas sobre privacidad, contacta con " +
                    "el administrador de esta instancia.",
                style = MaterialTheme.typography.bodyMedium,
                color = ZoloMuted,
                lineHeight = MaterialTheme.typography.bodyMedium.lineHeight,
            )
        }
    }
}

@Composable
private fun PrivacyIntro(text: String) {
    Text(
        text = text,
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(16.dp))
            .background(ZoloSurface)
            .padding(16.dp),
        style = MaterialTheme.typography.bodyMedium,
        color = ZoloText,
        lineHeight = MaterialTheme.typography.bodyMedium.lineHeight,
    )
}

@Composable
private fun PrivacyBullet(title: String, body: String) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 7.dp),
    ) {
        Text(
            text = "•",
            modifier = Modifier.width(16.dp),
            style = MaterialTheme.typography.bodyLarge,
            color = ZoloGold,
            fontWeight = FontWeight.Bold,
        )
        Column(Modifier.weight(1f)) {
            Text(
                text = title,
                style = MaterialTheme.typography.bodyLarge,
                fontWeight = FontWeight.SemiBold,
                color = ZoloText,
            )
            Spacer(Modifier.height(2.dp))
            Text(
                text = body,
                style = MaterialTheme.typography.bodyMedium,
                color = ZoloMuted,
            )
        }
    }
}
