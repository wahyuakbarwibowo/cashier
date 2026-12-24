package com.wahyuakbarwibowo.aminmartkasir.data.remote

import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.UserProfile
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.UserRole
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.serialization.json.JsonObjectBuilder
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/** Kelola akun pegawai & persetujuan akun. Hak akses dijaga server. */
object AccountManager {

    private val _pendingCount = MutableStateFlow(0)
    /** Jumlah akun yang menunggu persetujuan, untuk badge menu. */
    val pendingCount: StateFlow<Int> = _pendingCount

    /** Server membatasi: super admin lihat semua, lainnya hanya tokonya. */
    suspend fun listProfiles(): List<UserProfile> {
        val list = ApiClient.get<List<UserProfile>>("/v1/profiles")
        _pendingCount.value = list.count { it.isPending }
        return list
    }

    suspend fun refreshPendingCount() {
        runCatching { listProfiles() }
    }

    suspend fun approve(userId: String, storeId: String?, role: UserRole) = update(userId) {
        put("store_id", storeId)
        put("role", ApiClient.json.encodeToJsonElement(UserRole.serializer(), role))
        put("is_approved", true)
    }

    suspend fun setActive(userId: String, active: Boolean) = update(userId) { put("is_active", active) }

    suspend fun setRole(userId: String, role: UserRole) = update(userId) {
        put("role", ApiClient.json.encodeToJsonElement(UserRole.serializer(), role))
    }

    private suspend fun update(userId: String, values: JsonObjectBuilder.() -> Unit) {
        ApiClient.request("PATCH", "/v1/profiles/$userId", buildJsonObject(values).toString())
    }

    suspend fun deleteUser(userId: String) {
        ApiClient.request("DELETE", "/v1/profiles/$userId")
    }

    /** Buat akun yang langsung disetujui untuk toko [storeId]. */
    suspend fun createStaff(fullName: String, contact: String, password: String, storeId: String, role: UserRole) {
        val body = buildJsonObject {
            put("full_name", fullName.trim())
            put(AuthManager.contactField(contact), contact.trim())
            put("password", password)
            put("store_id", storeId)
            put("role", ApiClient.json.encodeToJsonElement(UserRole.serializer(), role))
        }
        ApiClient.request("POST", "/v1/profiles", body.toString())
    }
}

val UserProfile.isPending: Boolean get() = !isApproved && isActive
