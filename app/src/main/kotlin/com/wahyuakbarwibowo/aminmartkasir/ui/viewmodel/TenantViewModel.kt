package com.wahyuakbarwibowo.aminmartkasir.ui.viewmodel

import com.wahyuakbarwibowo.aminmartkasir.data.remote.ApiClient
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.Store
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class TenantUiState(
    val stores: List<Store> = emptyList(),
    val isLoading: Boolean = true,
    val message: String? = null
)

// Kelola tenant (toko); hanya super_admin yang boleh menulis (dijaga server).
class TenantViewModel : ViewModel() {
    private val _uiState = MutableStateFlow(TenantUiState())
    val uiState: StateFlow<TenantUiState> = _uiState

    init {
        load()
    }

    fun load() = run("Gagal memuat toko") { reload() }

    fun save(store: Store) = run("Gagal menyimpan toko", "Toko disimpan") {
        val body = buildJsonObject {
            put("name", store.name)
            put("address", store.address.orEmpty())
            put("phone", store.phone.orEmpty())
        }.toString()
        if (store.id == null) {
            ApiClient.request("POST", "/v1/stores", body)
        } else {
            ApiClient.request("PATCH", "/v1/stores/${store.id}", body)
        }
        reload()
    }

    fun toggleActive(store: Store) = run("Gagal mengubah status") {
        ApiClient.request("PATCH", "/v1/stores/${store.id}", buildJsonObject { put("is_active", !store.isActive) }.toString())
        reload()
    }

    fun delete(store: Store) = run("Gagal menghapus toko", "Toko \"${store.name}\" dihapus") {
        ApiClient.request("DELETE", "/v1/stores/${store.id}")
        reload()
    }

    fun clearMessage() = _uiState.update { it.copy(message = null) }

    private suspend fun reload() {
        val stores = ApiClient.get<List<Store>>("/v1/stores")
        _uiState.update { it.copy(stores = stores) }
    }

    private fun run(errorPrefix: String, success: String? = null, block: suspend () -> Unit) {
        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true) }
            val msg = try {
                block()
                success
            } catch (e: Exception) {
                "$errorPrefix: ${e.message}"
            }
            _uiState.update { it.copy(isLoading = false, message = msg) }
        }
    }
}
