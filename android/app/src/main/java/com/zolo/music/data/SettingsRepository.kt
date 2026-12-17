package com.zolo.music.data

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.preferencesDataStore
import dagger.hilt.android.qualifiers.ApplicationContext
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.launch

private val Context.settingsDataStore: DataStore<Preferences> by preferencesDataStore(
    name = "zolo_settings",
)

/** Preferencias locales de la app (por ahora solo descargas por Wi-Fi). */
@Singleton
class SettingsRepository @Inject constructor(@ApplicationContext context: Context) {
    private val dataStore = context.settingsDataStore
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private val _wifiOnlyDownloads = MutableStateFlow(false)
    val wifiOnlyDownloads: StateFlow<Boolean> = _wifiOnlyDownloads.asStateFlow()

    init {
        scope.launch {
            dataStore.data.collect { prefs ->
                _wifiOnlyDownloads.value = prefs[Keys.wifiOnlyDownloads] ?: false
            }
        }
    }

    suspend fun setWifiOnlyDownloads(enabled: Boolean) {
        dataStore.edit { prefs -> prefs[Keys.wifiOnlyDownloads] = enabled }
    }

    private object Keys {
        val wifiOnlyDownloads = booleanPreferencesKey("wifi_only_downloads")
    }
}
