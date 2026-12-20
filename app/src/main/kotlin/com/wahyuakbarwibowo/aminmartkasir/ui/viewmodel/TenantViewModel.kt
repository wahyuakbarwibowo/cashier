package com.wahyuakbarwibowo.aminmartkasir.ui.viewmodel

import com.wahyuakbarwibowo.aminmartkasir.data.remote.ApiClient
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.Store
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.StoreFeatureFlag
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class TenantUiState(
    val stores: List<Store> = emptyList(),
    val featureStoreId: String? = null,
    val featureFlags: List<StoreFeatureFlag>? = null,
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

    fun loadFeatures(storeId: String) {
        _uiState.update { it.copy(featureStoreId = storeId, featureFlags = null) }
        run("Gagal memuat paket Pro") {
            val flags = ApiClient.get<List<StoreFeatureFlag>>("/v1/stores/$storeId/features")
            _uiState.update { if (it.featureStoreId == storeId) it.copy(featureFlags = flags) else it }
        }
    }

    fun saveFeatures(flags: List<StoreFeatureFlag>, onSaved: () -> Unit) =
        run("Gagal menyimpan paket Pro", "Paket Pro disimpan") {
            val storeId = flags.firstOrNull()?.storeId ?: return@run
            ApiClient.request(
                "PUT", "/v1/stores/$storeId/features",
                ApiClient.json.encodeToString(ListSerializer(StoreFeatureFlag.serializer()), flags)
            )
            onSaved()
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
