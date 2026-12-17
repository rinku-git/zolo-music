package com.zolo.music.data.api

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class LoginRequest(
    val username: String,
    val password: String,
    @SerialName("totp_code") val totpCode: String? = null,
    @SerialName("device_name") val deviceName: String,
    val platform: String,
)

@Serializable
data class RefreshRequest(
    @SerialName("refresh_token") val refreshToken: String,
    @SerialName("device_name") val deviceName: String,
    val platform: String,
)

@Serializable
data class TokenResponse(
    @SerialName("access_token") val accessToken: String,
    @SerialName("refresh_token") val refreshToken: String,
    @SerialName("token_type") val tokenType: String = "Bearer",
    @SerialName("expires_at") val expiresAt: String,
    @SerialName("refresh_expires_at") val refreshExpiresAt: String,
    val user: UserDto,
)

@Serializable
data class UserDto(
    val id: String,
    val username: String,
    val role: String,
    val disabled: Boolean = false,
    @SerialName("totp_enabled") val totpEnabled: Boolean = false,
    @SerialName("created_at") val createdAt: String? = null,
    @SerialName("avatar_url") val avatarUrl: String? = null,
)

@Serializable
data class MeResponseDto(
    val user: UserDto,
)

@Serializable
data class UserSessionDto(
    val id: String,
    @SerialName("device_name") val deviceName: String? = null,
    val platform: String? = null,
    @SerialName("created_at") val createdAt: String? = null,
    @SerialName("last_seen") val lastSeen: String? = null,
    @SerialName("expires_at") val expiresAt: String? = null,
    val current: Boolean = false,
)

@Serializable
data class UserSessionsResponseDto(
    val sessions: List<UserSessionDto> = emptyList(),
)

@Serializable
data class RevokeOthersResponseDto(
    val revoked: Int = 0,
)

@Serializable
data class PingDto(
    val message: String = "",
    val version: String = "",
)

@Serializable
data class ArtistDto(
    val id: String,
    val name: String,
    @SerialName("sort_name") val sortName: String? = null,
    @SerialName("release_count") val releaseCount: Int = 0,
    @SerialName("has_art") val hasArt: Boolean = false,
    @SerialName("image_sha256") val imageSha256: String? = null,
    @SerialName("art_url") val artUrl: String? = null,
)

@Serializable
data class ArtistPageDto(
    val artists: List<ArtistDto> = emptyList(),
    @SerialName("next_after") val nextAfter: String? = null,
)

@Serializable
data class ArtistDetailDto(
    val id: String,
    val name: String,
    @SerialName("sort_name") val sortName: String? = null,
    @SerialName("release_count") val releaseCount: Int = 0,
    @SerialName("has_art") val hasArt: Boolean = false,
    @SerialName("art_url") val artUrl: String? = null,
    @SerialName("art_url_full") val artUrlFull: String? = null,
    @SerialName("track_count") val trackCount: Int? = null,
    val following: Boolean = false,
    val releases: List<ReleaseDto> = emptyList(),
)

@Serializable
data class ArtistPopularTrackDto(
    @SerialName("recording_id") val recordingId: String,
    val title: String,
    val artists: List<String> = emptyList(),
    @SerialName("duration_ms") val durationMs: Int? = null,
    @SerialName("has_file") val hasFile: Boolean = false,
    @SerialName("release_id") val releaseId: String? = null,
    @SerialName("release_title") val releaseTitle: String? = null,
    @SerialName("art_url") val artUrl: String? = null,
)

@Serializable
data class ArtistPopularDto(
    val tracks: List<ArtistPopularTrackDto> = emptyList(),
)

@Serializable
data class GenreCardDto(
    val id: String,
    val name: String,
    @SerialName("track_count") val trackCount: Int = 0,
    @SerialName("art_url") val artUrl: String? = null,
)

@Serializable
data class GenresResponseDto(
    val genres: List<GenreCardDto> = emptyList(),
)

@Serializable
data class MoodDto(
    val id: String,
    val label: String,
    @SerialName("track_count") val trackCount: Int = 0,
    @SerialName("art_url") val artUrl: String? = null,
)

@Serializable
data class MoodsResponseDto(
    val moods: List<MoodDto> = emptyList(),
)

@Serializable
data class ExploreCollectionDto(
    val id: String = "",
    val kind: String = "",
    val title: String = "",
    @SerialName("track_count") val trackCount: Int = 0,
    val recordings: List<RecordingSummaryDto> = emptyList(),
)

@Serializable
data class ArtistRefDto(
    val id: String,
    val name: String,
)

@Serializable
data class ReleaseDto(
    val id: String,
    val title: String,
    val type: String = "other",
    val year: Int? = null,
    @SerialName("album_artist") val albumArtist: ArtistRefDto? = null,
    @SerialName("track_count") val trackCount: Int = 0,
    @SerialName("disc_count") val discCount: Int = 1,
    @SerialName("has_art") val hasArt: Boolean = false,
    @SerialName("art_url") val artUrl: String? = null,
)

@Serializable
data class ReleasePageDto(
    val releases: List<ReleaseDto> = emptyList(),
    @SerialName("next_after") val nextAfter: String? = null,
)

@Serializable
data class ReleaseFavoritesResponseDto(
    val releases: List<ReleaseDto> = emptyList(),
)

@Serializable
data class ReleaseDetailDto(
    val id: String,
    val title: String,
    val type: String = "other",
    val year: Int? = null,
    @SerialName("album_artist") val albumArtist: ArtistRefDto? = null,
    @SerialName("track_count") val trackCount: Int = 0,
    @SerialName("disc_count") val discCount: Int = 1,
    @SerialName("has_art") val hasArt: Boolean = false,
    @SerialName("art_url") val artUrl: String? = null,
    val tracks: List<ReleaseTrackDto> = emptyList(),
    val favorited: Boolean = false,
)

@Serializable
data class ReleaseTrackDto(
    val id: String,
    @SerialName("recording_id") val recordingId: String,
    val title: String,
    val artists: List<String> = emptyList(),
    @SerialName("disc_no") val discNo: Int? = null,
    @SerialName("track_no") val trackNo: Int? = null,
    @SerialName("duration_ms") val durationMs: Int? = null,
    @SerialName("has_file") val hasFile: Boolean = false,
)

@Serializable
data class RecordingSummaryDto(
    val id: String,
    val title: String,
    val artists: List<String> = emptyList(),
    @SerialName("duration_ms") val durationMs: Int? = null,
    @SerialName("has_file") val hasFile: Boolean = false,
    @SerialName("art_url") val artUrl: String? = null,
)

@Serializable
data class FavoritesResponseDto(
    val favorites: List<RecordingSummaryDto> = emptyList(),
)

@Serializable
data class PlaylistDto(
    val id: String,
    val title: String,
    val description: String = "",
    @SerialName("item_count") val itemCount: Int = 0,
    @SerialName("art_url") val artUrl: String? = null,
    @SerialName("created_at") val createdAt: String? = null,
    @SerialName("updated_at") val updatedAt: String? = null,
)

@Serializable
data class PlaylistItemDto(
    val id: String,
    @SerialName("recording_id") val recordingId: String,
    val position: Int = 0,
    val title: String,
    val artists: List<String> = emptyList(),
    @SerialName("duration_ms") val durationMs: Int? = null,
    @SerialName("has_file") val hasFile: Boolean = false,
    @SerialName("art_url") val artUrl: String? = null,
)

@Serializable
data class PlaylistDetailDto(
    val id: String,
    val title: String,
    val description: String = "",
    @SerialName("item_count") val itemCount: Int = 0,
    @SerialName("created_at") val createdAt: String? = null,
    @SerialName("updated_at") val updatedAt: String? = null,
    val items: List<PlaylistItemDto> = emptyList(),
)

@Serializable
data class PlaylistsResponseDto(
    val playlists: List<PlaylistDto> = emptyList(),
)

@Serializable
data class CreatePlaylistRequest(
    val title: String,
    val description: String = "",
)

@Serializable
data class UpdatePlaylistRequest(
    val title: String? = null,
    val description: String? = null,
)

@Serializable
data class AddPlaylistItemRequest(
    @SerialName("recording_id") val recordingId: String,
)

@Serializable
data class SearchResponseDto(
    val query: String = "",
    val artists: List<ArtistDto> = emptyList(),
    val releases: List<ReleaseDto> = emptyList(),
    val recordings: List<RecordingSummaryDto> = emptyList(),
) {
    val isEmpty: Boolean
        get() = artists.isEmpty() && releases.isEmpty() && recordings.isEmpty()
}

@Serializable
data class PlaybackTicketDto(
    val url: String,
    @SerialName("expires_at") val expiresAt: String,
)

@Serializable
data class ProblemDto(
    val code: String? = null,
    val detail: String? = null,
    val title: String? = null,
    val status: Int? = null,
)
