package com.zolo.music.data.api

import okhttp3.MultipartBody
import retrofit2.Call
import retrofit2.http.Body
import retrofit2.http.DELETE
import retrofit2.http.GET
import retrofit2.http.Multipart
import retrofit2.http.PATCH
import retrofit2.http.POST
import retrofit2.http.PUT
import retrofit2.http.Part
import retrofit2.http.Path
import retrofit2.http.Query

interface ZoloApi {

    @POST("v1/auth/login")
    suspend fun login(@Body body: LoginRequest): TokenResponse

    @POST("v1/auth/refresh")
    suspend fun refresh(@Body body: RefreshRequest): TokenResponse

    @POST("v1/auth/logout")
    suspend fun logout()

    @GET("v1/me")
    suspend fun me(): MeResponseDto

    @PUT("v1/me/avatar")
    @Multipart
    suspend fun uploadAvatar(@Part avatar: MultipartBody.Part): MeResponseDto

    @DELETE("v1/me/avatar")
    suspend fun deleteAvatar(): MeResponseDto

    @GET("v1/ping")
    suspend fun ping(): PingDto

    @GET("v1/me/sessions")
    suspend fun mySessions(): UserSessionsResponseDto

    @DELETE("v1/me/sessions/{id}")
    suspend fun revokeMySession(@Path("id") id: String)

    @POST("v1/me/sessions/revoke-others")
    suspend fun revokeOtherSessions(): RevokeOthersResponseDto

    @GET("v1/artists")
    suspend fun artists(
        @Query("limit") limit: Int,
        @Query("after") after: String?,
        @Query("with_releases") withReleases: Int,
    ): ArtistPageDto

    @GET("v1/artists/{id}")
    suspend fun artist(@Path("id") id: String): ArtistDetailDto

    @GET("v1/artists/{id}/popular")
    suspend fun artistPopular(
        @Path("id") id: String,
        @Query("limit") limit: Int,
    ): ArtistPopularDto

    @GET("v1/genres")
    suspend fun genres(): GenresResponseDto

    @GET("v1/genres/{id}")
    suspend fun genre(@Path("id") id: String): ExploreCollectionDto

    @GET("v1/moods")
    suspend fun moods(): MoodsResponseDto

    @GET("v1/moods/{id}")
    suspend fun mood(@Path("id") id: String): ExploreCollectionDto

    @GET("v1/releases")
    suspend fun releases(
        @Query("limit") limit: Int,
        @Query("after") after: String?,
        @Query("sort") sort: String? = null,
    ): ReleasePageDto

    @GET("v1/releases/{id}")
    suspend fun release(@Path("id") id: String): ReleaseDetailDto

    @GET("v1/search")
    suspend fun search(
        @Query("q") query: String,
        @Query("limit") limit: Int,
    ): SearchResponseDto

    @GET("v1/recordings/{id}/playback")
    fun playbackCall(@Path("id") id: String): Call<PlaybackTicketDto>

    @GET("v1/favorites")
    suspend fun favorites(): FavoritesResponseDto

    @GET("v1/favorites/releases")
    suspend fun releaseFavorites(): ReleaseFavoritesResponseDto

    @GET("v1/library/artists")
    suspend fun followedArtists(): ArtistPageDto

    @PUT("v1/artists/{id}/follow")
    suspend fun followArtist(@Path("id") artistId: String)

    @DELETE("v1/artists/{id}/follow")
    suspend fun unfollowArtist(@Path("id") artistId: String)

    @PUT("v1/favorites/{id}")
    suspend fun addFavorite(@Path("id") recordingId: String)

    @DELETE("v1/favorites/{id}")
    suspend fun removeFavorite(@Path("id") recordingId: String)

    @PUT("v1/releases/{id}/favorite")
    suspend fun addReleaseFavorite(@Path("id") releaseId: String)

    @DELETE("v1/releases/{id}/favorite")
    suspend fun removeReleaseFavorite(@Path("id") releaseId: String)

    @GET("v1/playlists")
    suspend fun playlists(): PlaylistsResponseDto

    @POST("v1/playlists")
    suspend fun createPlaylist(@Body body: CreatePlaylistRequest): PlaylistDto

    @GET("v1/playlists/{id}")
    suspend fun playlist(@Path("id") id: String): PlaylistDetailDto

    @PATCH("v1/playlists/{id}")
    suspend fun updatePlaylist(
        @Path("id") id: String,
        @Body body: UpdatePlaylistRequest,
    ): PlaylistDto

    @DELETE("v1/playlists/{id}")
    suspend fun deletePlaylist(@Path("id") id: String)

    @POST("v1/playlists/{id}/items")
    suspend fun addPlaylistItem(
        @Path("id") id: String,
        @Body body: AddPlaylistItemRequest,
    ): PlaylistItemDto

    @DELETE("v1/playlists/{id}/items/{itemId}")
    suspend fun removePlaylistItem(
        @Path("id") id: String,
        @Path("itemId") itemId: String,
    )

    @POST("v1/history/plays")
    suspend fun recordPlays(@Body body: PlaysRequestDto): PlaysAcceptedDto

    @GET("v1/history/recent")
    suspend fun recentPlays(@Query("limit") limit: Int): RecentPlaysDto
}
