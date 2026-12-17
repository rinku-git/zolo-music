package com.zolo.music.data

import com.zolo.music.data.api.AddPlaylistItemRequest
import com.zolo.music.data.api.CreatePlaylistRequest
import com.zolo.music.data.api.UpdatePlaylistRequest
import com.zolo.music.data.api.ZoloApi
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.serialization.json.Json

/** Favoritos y listas del usuario autenticado. */
@Singleton
class LibraryRepository @Inject constructor(
    private val api: ZoloApi,
    private val json: Json,
) {

    suspend fun favorites() = apiCall(json) { api.favorites().favorites }

    suspend fun addFavorite(recordingId: String) =
        apiCall(json) { api.addFavorite(recordingId) }

    suspend fun removeFavorite(recordingId: String) =
        apiCall(json) { api.removeFavorite(recordingId) }

    suspend fun addReleaseFavorite(releaseId: String) =
        apiCall(json) { api.addReleaseFavorite(releaseId) }

    suspend fun removeReleaseFavorite(releaseId: String) =
        apiCall(json) { api.removeReleaseFavorite(releaseId) }

    suspend fun releaseFavorites() = apiCall(json) { api.releaseFavorites() }.releases

    suspend fun followedArtists() = apiCall(json) { api.followedArtists() }.artists

    suspend fun followArtist(artistId: String) =
        apiCall(json) { api.followArtist(artistId) }

    suspend fun unfollowArtist(artistId: String) =
        apiCall(json) { api.unfollowArtist(artistId) }

    suspend fun playlists() = apiCall(json) { api.playlists().playlists }

    suspend fun createPlaylist(title: String, description: String = "") =
        apiCall(json) { api.createPlaylist(CreatePlaylistRequest(title.trim(), description.trim())) }

    suspend fun playlist(id: String) = apiCall(json) { api.playlist(id) }

    suspend fun renamePlaylist(id: String, title: String) =
        apiCall(json) { api.updatePlaylist(id, UpdatePlaylistRequest(title = title.trim())) }

    suspend fun deletePlaylist(id: String) = apiCall(json) { api.deletePlaylist(id) }

    suspend fun addPlaylistItem(playlistId: String, recordingId: String) =
        apiCall(json) { api.addPlaylistItem(playlistId, AddPlaylistItemRequest(recordingId)) }

    suspend fun removePlaylistItem(playlistId: String, itemId: String) =
        apiCall(json) { api.removePlaylistItem(playlistId, itemId) }
}
