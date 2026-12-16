package com.zolo.music.data.api

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class PlayEventDto(
    @SerialName("client_event_id") val clientEventId: String,
    @SerialName("recording_id") val recordingId: String,
    @SerialName("played_at") val playedAt: String,
    @SerialName("ms_played") val msPlayed: Int,
    val completed: Boolean,
)

@Serializable
data class PlaysRequestDto(
    val events: List<PlayEventDto>,
)

@Serializable
data class PlaysAcceptedDto(
    val accepted: Int = 0,
)

@Serializable
data class RecentPlayDto(
    val id: String,
    val title: String,
    val artists: List<String> = emptyList(),
    @SerialName("duration_ms") val durationMs: Int? = null,
    @SerialName("has_file") val hasFile: Boolean = false,
    @SerialName("art_url") val artUrl: String? = null,
    @SerialName("played_at") val playedAt: String? = null,
)

@Serializable
data class RecentPlaysDto(
    val tracks: List<RecentPlayDto> = emptyList(),
)
