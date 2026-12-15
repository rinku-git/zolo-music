package com.zolo.music.data

import com.zolo.music.data.api.ProblemDto
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.json.Json
import retrofit2.HttpException

class ApiException(
    val code: String,
    override val message: String,
    cause: Throwable? = null,
) : Exception(message, cause)

suspend fun <T> apiCall(json: Json, block: suspend () -> T): T {
    try {
        return block()
    } catch (e: CancellationException) {
        throw e
    } catch (e: HttpException) {
        val problem = runCatching {
            e.response()?.errorBody()?.string()?.let { json.decodeFromString<ProblemDto>(it) }
        }.getOrNull()
        throw ApiException(
            code = problem?.code ?: "http_${e.code()}",
            message = problem?.detail ?: "Error ${e.code()}",
            cause = e,
        )
    } catch (e: IOException) {
        throw ApiException("network", "No se pudo conectar con el servidor.", e)
    }
}

fun Throwable.userMessage(): String = when (this) {
    is ApiException -> message
    else -> message ?: "Error inesperado."
}
