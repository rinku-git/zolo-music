package com.zolo.music.ui.viewmodel

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.zolo.music.data.CatalogRepository
import com.zolo.music.data.api.ArtistDto
import com.zolo.music.data.userMessage
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class ArtistsUiState(
    val items: List<ArtistDto> = emptyList(),
    val nextAfter: String? = null,
    val loading: Boolean = false,
    val endReached: Boolean = false,
    val error: String? = null,
)

@HiltViewModel
class ArtistsViewModel @Inject constructor(
    private val repo: CatalogRepository,
) : ViewModel() {

    private val _state = MutableStateFlow(ArtistsUiState())
    val state = _state.asStateFlow()

    init {
        refresh()
    }

    fun refresh() {
        if (_state.value.loading) return
        viewModelScope.launch {
            _state.update { it.copy(loading = true, error = null) }
            try {
                val page = repo.artists(after = null)
                _state.value = ArtistsUiState(
                    items = page.artists,
                    nextAfter = page.nextAfter?.takeIf { it.isNotBlank() },
                    loading = false,
                    endReached = page.nextAfter.isNullOrBlank(),
                )
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(loading = false, error = e.userMessage()) }
            }
        }
    }

    fun loadMore() {
        val current = _state.value
        val after = current.nextAfter ?: return
        if (current.loading || current.endReached) return
        viewModelScope.launch {
            _state.update { it.copy(loading = true, error = null) }
            try {
                val page = repo.artists(after)
                _state.update {
                    it.copy(
                        items = (it.items + page.artists).distinctBy(ArtistDto::id),
                        nextAfter = page.nextAfter?.takeIf { next -> next.isNotBlank() },
                        loading = false,
                        endReached = page.nextAfter.isNullOrBlank(),
                    )
                }
            } catch (e: Exception) {
                if (e is CancellationException) throw e
                _state.update { it.copy(loading = false, error = e.userMessage()) }
            }
        }
    }
}
