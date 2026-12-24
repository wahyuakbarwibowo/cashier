package com.wahyuakbarwibowo.aminmartkasir.data.remote

import com.wahyuakbarwibowo.aminmartkasir.BuildConfig
import java.net.HttpURLConnection
import java.net.URL
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

/** Server menolak permintaan; [message] aman ditampilkan. Gangguan jaringan tetap IOException. */
class ApiException(val status: Int, message: String) : Exception(message)

object ApiClient {
    val isConfigured: Boolean get() = BuildConfig.API_URL.isNotBlank()

    val json = Json { ignoreUnknownKeys = true }

    /** Token sesi; diisi dan disimpan oleh [AuthManager]. */
    @Volatile
    var token: String? = null

    /** Dipanggil saat server menolak token yang sedang dipakai (sesi dicabut atau akun dinonaktifkan). */
    var onSessionRejected: () -> Unit = {}

    suspend fun request(method: String, path: String, body: String? = null): String = withContext(Dispatchers.IO) {
        val connection = URL(BuildConfig.API_URL.trimEnd('/') + path).openConnection() as HttpURLConnection
        try {
            connection.requestMethod = method
            connection.connectTimeout = 15_000
            connection.readTimeout = 60_000
            val sentToken = token
            sentToken?.let { connection.setRequestProperty("Authorization", "Bearer $it") }
            if (body != null) {
                connection.doOutput = true
                connection.setRequestProperty("Content-Type", "application/json")
                connection.outputStream.use { it.write(body.toByteArray()) }
            }
            val status = connection.responseCode
            val stream = if (status < 400) connection.inputStream else connection.errorStream
            val response = stream?.bufferedReader()?.use { it.readText() }.orEmpty()
            if (status == 401 && sentToken != null && sentToken == token) onSessionRejected()
            if (status >= 400) throw ApiException(status, errorMessage(response))
            response
        } finally {
            connection.disconnect()
        }
    }

    private fun errorMessage(response: String): String = runCatching {
        json.parseToJsonElement(response).jsonObject.getValue("error").jsonPrimitive.content
    }.getOrDefault("Server sedang bermasalah, coba lagi.")

    suspend inline fun <reified T> get(path: String): T = json.decodeFromString(request("GET", path))
}
