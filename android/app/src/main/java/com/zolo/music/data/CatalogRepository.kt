package com.zolo.music.data

import com.zolo.music.data.api.ArtistPopularTrackDto
import com.zolo.music.data.api.ZoloApi
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.serialization.json.Json

@Singleton
class CatalogRepository @Inject constructor(
    private val api: ZoloApi,
    private val json: Json,
) {

    suspend fun artists(after: String?) =
        apiCall(json) { api.artists(limit = 50, after = after, withReleases = 1) }

    suspend fun artist(id: String) =
        apiCall(json) { api.artist(id) }

    suspend fun artistPopular(id: String): List<ArtistPopularTrackDto> =
        apiCall(json) { api.artistPopular(id, limit = 5) }.tracks

    suspend fun genres() = apiCall(json) { api.genres() }.genres

    suspend fun moods() = apiCall(json) { api.moods() }.moods

    suspend fun genre(id: String) = apiCall(json) { api.genre(id) }

    suspend fun mood(id: String) = apiCall(json) { api.mood(id) }

    suspend fun releases(after: String?, sort: String? = null, limit: Int = 50) =
        apiCall(json) { api.releases(limit = limit, after = after, sort = sort) }

    suspend fun release(id: String) =
        apiCall(json) { api.release(id) }

    suspend fun search(query: String) =
        apiCall(json) { api.search(query = query.trim(), limit = 50) }
}
