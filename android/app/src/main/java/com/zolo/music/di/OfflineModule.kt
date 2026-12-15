package com.zolo.music.di

import android.content.Context
import androidx.annotation.OptIn
import androidx.media3.common.util.UnstableApi
import androidx.media3.database.DatabaseProvider
import androidx.media3.database.StandaloneDatabaseProvider
import androidx.media3.datasource.cache.NoOpCacheEvictor
import androidx.media3.datasource.cache.SimpleCache
import androidx.media3.exoplayer.offline.DownloadManager
import com.zolo.music.playback.PlaybackUrlProvider
import com.zolo.music.playback.networkDataSourceFactory
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import java.io.File
import java.util.concurrent.Executors
import javax.inject.Singleton

@Module
@InstallIn(SingletonComponent::class)
object OfflineModule {

    @OptIn(UnstableApi::class)
    @Provides
    @Singleton
    fun provideMediaDatabase(@ApplicationContext context: Context): DatabaseProvider =
        StandaloneDatabaseProvider(context)

    @OptIn(UnstableApi::class)
    @Provides
    @Singleton
    fun provideDownloadCache(
        @ApplicationContext context: Context,
        database: DatabaseProvider,
    ): SimpleCache = SimpleCache(
        File(context.filesDir, "downloads"),
        NoOpCacheEvictor(),
        database,
    )

    @OptIn(UnstableApi::class)
    @Provides
    @Singleton
    fun provideDownloadManager(
        @ApplicationContext context: Context,
        cache: SimpleCache,
        database: DatabaseProvider,
        urls: PlaybackUrlProvider,
    ): DownloadManager {
        val executor = Executors.newFixedThreadPool(2)
        return DownloadManager(
            context,
            database,
            cache,
            networkDataSourceFactory(urls),
            executor,
        )
    }
}
