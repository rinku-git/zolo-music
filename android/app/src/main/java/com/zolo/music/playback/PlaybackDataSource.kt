package com.zolo.music.playback

import android.net.Uri
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSource
import androidx.media3.datasource.DataSpec
import androidx.media3.datasource.DefaultHttpDataSource
import androidx.media3.datasource.HttpDataSource
import androidx.media3.datasource.ResolvingDataSource
import androidx.media3.datasource.TransferListener
import androidx.media3.datasource.cache.CacheDataSource
import androidx.media3.datasource.cache.SimpleCache

private const val SCHEME = "zolo"
private const val HOST = "recording"

fun recordingUri(recordingId: String): Uri = Uri.parse("$SCHEME://$HOST/$recordingId")

private fun recordingId(uri: Uri): String? =
    if (uri.scheme == SCHEME && uri.host == HOST) uri.lastPathSegment else null

@UnstableApi
class PlaybackUriResolver(
    private val urls: PlaybackUrlProvider,
) : ResolvingDataSource.Resolver {

    override fun resolveDataSpec(dataSpec: DataSpec): DataSpec {
        val id = recordingId(dataSpec.uri) ?: return dataSpec
        return dataSpec.withUri(Uri.parse(urls.urlFor(id)))
    }
}

/**
 * Envuelve la fuente que resuelve URLs firmadas. Si B2 responde 401/403 a mitad de
 * una pista, invalida la URL y reintenta el mismo DataSpec (mismo Range).
 */
@UnstableApi
class RefreshingDataSource(
    private val delegate: DataSource,
    private val urls: PlaybackUrlProvider,
) : DataSource {

    override fun addTransferListener(transferListener: TransferListener) {
        delegate.addTransferListener(transferListener)
    }

    override fun open(dataSpec: DataSpec): Long {
        return try {
            delegate.open(dataSpec)
        } catch (e: HttpDataSource.InvalidResponseCodeException) {
            val id = recordingId(dataSpec.uri)
            if ((e.responseCode == 401 || e.responseCode == 403) && id != null) {
                delegate.close()
                urls.invalidate(id)
                delegate.open(dataSpec)
            } else {
                throw e
            }
        }
    }

    override fun read(buffer: ByteArray, offset: Int, length: Int): Int =
        delegate.read(buffer, offset, length)

    override fun close() {
        delegate.close()
    }

    override fun getUri(): Uri? = delegate.uri

    override fun getResponseHeaders(): Map<String, List<String>> = delegate.responseHeaders
}

/** Fuente de red pura: resuelve `zolo://` a una URL firmada y renueva ante 401/403. */
@UnstableApi
fun networkDataSourceFactory(urls: PlaybackUrlProvider): DataSource.Factory {
    val http = DefaultHttpDataSource.Factory()
        .setAllowCrossProtocolRedirects(true)
        .setConnectTimeoutMs(15_000)
        .setReadTimeoutMs(30_000)
        .setUserAgent("Zolo/0.1 (Android)")

    val resolver = PlaybackUriResolver(urls)
    val resolving = ResolvingDataSource.Factory(http, resolver)

    return object : DataSource.Factory {
        override fun createDataSource(): DataSource =
            RefreshingDataSource(resolving.createDataSource(), urls)
    }
}

/**
 * Reproducción con caché: si la pista ya se descargó, se lee del [SimpleCache] sin tocar la
 * red. Las reproducciones en streaming no escriben en el caché; solo las descargas lo llenan.
 */
@UnstableApi
fun playbackDataSourceFactory(
    urls: PlaybackUrlProvider,
    cache: SimpleCache,
): DataSource.Factory =
    CacheDataSource.Factory()
        .setCache(cache)
        .setUpstreamDataSourceFactory(networkDataSourceFactory(urls))
        .setCacheWriteDataSinkFactory(null)
        .setFlags(CacheDataSource.FLAG_IGNORE_CACHE_ON_ERROR)
