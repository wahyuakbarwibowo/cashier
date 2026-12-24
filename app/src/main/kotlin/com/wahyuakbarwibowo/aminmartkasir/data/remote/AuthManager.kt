package com.wahyuakbarwibowo.aminmartkasir.data.remote

import android.content.Context
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.UserProfile
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch
import com.wahyuakbarwibowo.aminmartkasir.data.local.TenantDatabaseFiles
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.io.IOException
import javax.net.ssl.SSLException

object AuthManager {

    sealed interface UiState {
        data object Loading : UiState
        data object SignedOut : UiState
        data class Authenticated(val profile: UserProfile, val isOffline: Boolean = false) : UiState
    }

    private const val PREFS_NAME = "auth_session"
    private const val KEY_TOKEN = "token"
    private const val KEY_CACHED_PROFILE = "cached_profile"
    const val PENDING_MESSAGE = "Akun menunggu persetujuan admin."
    const val PASSWORD_HINT = "Minimal 8 karakter, berisi huruf dan angka"

    /** Sama dengan aturan hashPassword di server. */
    fun isPasswordStrong(password: String): Boolean =
        password.length >= 8 && password.any { it in 'a'..'z' || it in 'A'..'Z' } && password.any { it in '0'..'9' }

    /** Nomor HP (0812…, 62812…, +62 812-…) atau email. Sama dengan normalizePhone di server. */
    fun isContactValid(contact: String): Boolean =
        if ('@' in contact) contact.trim().matches(Regex("""[^@\s]+@[^@\s]+\.[^@\s]+"""))
        else contact.replace(Regex("[ .()+-]"), "").matches(Regex("(0|620?)8[0-9]{8,11}"))

    /** Server menyimpan nomor HP dan email di kolom terpisah. */
    fun contactField(contact: String): String = if ('@' in contact) "email" else "phone"

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private val _state = MutableStateFlow<UiState>(UiState.Loading)
    val state: StateFlow<UiState> = _state

    private lateinit var prefs: android.content.SharedPreferences
    private val json = ApiClient.json

    fun init(context: Context) {
        prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
        ApiClient.token = prefs.getString(KEY_TOKEN, null)
        ApiClient.onSessionRejected = ::endSession
        var cachedProfile = readCachedProfile()
        // Profil tanpa token berasal dari server lama: wajib masuk ulang. ID tokonya
        // diingat agar data kasir di HP bisa disalin ke toko baru.
        if (cachedProfile != null && ApiClient.token == null) {
            cachedProfile.storeId?.let { TenantDatabaseFiles.rememberPreviousStore(context, it) }
            clearCachedProfile()
            cachedProfile = null
        }
        _state.value = cachedProfile?.let { UiState.Authenticated(it, isOffline = true) } ?: UiState.SignedOut
        if (ApiClient.token != null && ApiClient.isConfigured) restoreSession()
    }

    /** Segarkan profil; hanya penolakan 401 dari server yang mengakhiri sesi. */
    private fun restoreSession() {
        if (readCachedProfile() == null) _state.value = UiState.Loading
        scope.launch {
            try {
                val profile = ApiClient.get<UserProfile>("/v1/me")
                cacheProfile(profile)
                _state.value = UiState.Authenticated(profile)
            } catch (e: ApiException) {
                // 401 sudah mengakhiri sesi lewat onSessionRejected.
                if (readCachedProfile() == null) _state.value = UiState.SignedOut
            } catch (_: Exception) {
                // Offline atau server down: POS tetap jalan dengan profil tersimpan.
                if (readCachedProfile() == null) _state.value = UiState.SignedOut
            }
        }
    }

    @Serializable
    private data class Session(val token: String, val profile: UserProfile)

    suspend fun signIn(contact: String, password: String): Result<Unit> = call {
        val body = buildJsonObject {
            put("email", contact.trim()) // server menerima email atau nomor HP di field ini
            put("password", password)
        }
        val session = json.decodeFromString<Session>(ApiClient.request("POST", "/v1/auth/login", body.toString()))
        ApiClient.token = session.token
        prefs.edit().putString(KEY_TOKEN, session.token).apply()
        cacheProfile(session.profile)
        _state.value = UiState.Authenticated(session.profile)
    }

    /** Daftar akun baru; akun berstatus pending sampai disetujui. */
    suspend fun signUp(fullName: String, contact: String, password: String): Result<Unit> = call {
        val body = buildJsonObject {
            put("full_name", fullName.trim())
            put(contactField(contact), contact.trim())
            put("password", password)
        }
        ApiClient.request("POST", "/v1/auth/register", body.toString())
    }

    suspend fun resetPassword(email: String): Result<Unit> = call {
        ApiClient.request("POST", "/v1/auth/forgot", buildJsonObject { put("email", email.trim()) }.toString())
    }

    private inline fun call(block: () -> Unit): Result<Unit> = try {
        block()
        Result.success(Unit)
    } catch (e: SSLException) {
        // Sertifikat bukan milik server: biasanya halaman blokir WiFi kantor/umum, atau jam HP salah.
        Result.failure(Exception("Jaringan ini memblokir server kasir. Coba data seluler atau WiFi lain, dan pastikan tanggal HP benar."))
    } catch (e: IOException) {
        Result.failure(Exception("Server tidak bisa dihubungi. Periksa koneksi internet, lalu coba lagi."))
    } catch (e: Exception) {
        Result.failure(e)
    }

    suspend fun signOut() {
        runCatching { ApiClient.request("POST", "/v1/auth/logout") }
        endSession()
    }

    private fun endSession() {
        ApiClient.token = null
        prefs.edit().remove(KEY_TOKEN).apply()
        clearCachedProfile()
        _state.value = UiState.SignedOut
    }

    private fun cacheProfile(profile: UserProfile) {
        prefs.edit().putString(KEY_CACHED_PROFILE, json.encodeToString<UserProfile>(profile)).apply()
    }

    private fun readCachedProfile(): UserProfile? = runCatching {
        prefs.getString(KEY_CACHED_PROFILE, null)?.let { json.decodeFromString<UserProfile>(it) }
    }.getOrNull()

    private fun clearCachedProfile() {
        prefs.edit().remove(KEY_CACHED_PROFILE).apply()
    }
}
