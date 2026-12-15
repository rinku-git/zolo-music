package com.zolo.music.ui.viewmodel

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.zolo.music.data.ApiException
import com.zolo.music.data.AuthRepository
import com.zolo.music.data.userMessage
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class LoginUiState(
    val username: String = "",
    val password: String = "",
    val totp: String = "",
    val showTotp: Boolean = false,
    val loading: Boolean = false,
    val error: String? = null,
)

@HiltViewModel
class LoginViewModel @Inject constructor(
    private val auth: AuthRepository,
) : ViewModel() {

    private val _ui = MutableStateFlow(LoginUiState())
    val ui = _ui.asStateFlow()

    fun onUsername(value: String) {
        _ui.update { it.copy(username = value, error = null) }
    }

    fun onPassword(value: String) {
        _ui.update { it.copy(password = value, error = null) }
    }

    fun onTotp(value: String) {
        _ui.update { it.copy(totp = value.filter(Char::isDigit).take(6), error = null) }
    }

    fun submit() {
        val current = _ui.value
        if (current.loading) return
        if (current.username.isBlank() || current.password.isBlank()) {
            _ui.update { it.copy(error = "Escribe usuario y contraseña.") }
            return
        }
        if (current.showTotp && current.totp.isBlank()) {
            _ui.update { it.copy(error = "Escribe el código TOTP.") }
            return
        }

        _ui.update { it.copy(loading = true, error = null) }
        viewModelScope.launch {
            auth.login(current.username, current.password, current.totp)
                .onSuccess {
                    _ui.update { it.copy(loading = false) }
                }
                .onFailure { error ->
                    val code = (error as? ApiException)?.code
                    _ui.update {
                        it.copy(
                            loading = false,
                            showTotp = it.showTotp ||
                                code == "totp_required" ||
                                code == "invalid_totp",
                            error = loginMessage(code, error.userMessage()),
                        )
                    }
                }
        }
    }

    private fun loginMessage(code: String?, fallback: String): String = when (code) {
        "invalid_credentials" -> "Usuario o contraseña incorrectos."
        "totp_required" -> "Escribe el código de 6 dígitos de tu app de autenticación."
        "invalid_totp" -> "El código TOTP no es válido."
        "totp_not_configured" -> "La cuenta debe configurar TOTP en el panel."
        "user_disabled" -> "Este usuario está desactivado."
        "rate_limited" -> "Demasiados intentos. Espera un minuto."
        "network" -> "No se pudo conectar con el servidor."
        else -> fallback
    }
}
