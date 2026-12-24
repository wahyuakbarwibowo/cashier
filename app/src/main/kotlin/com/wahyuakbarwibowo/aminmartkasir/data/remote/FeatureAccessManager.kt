package com.wahyuakbarwibowo.aminmartkasir.data.remote

import android.content.Context
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.StoreFeatureFlag
import kotlinx.serialization.encodeToString
import kotlinx.serialization.decodeFromString
import java.io.IOException
import kotlinx.coroutines.CancellationException

enum class PaidFeature(val key: String, val label: String) {
    PRODUCT_SYNC("cloud_product_sync", "Sinkronisasi cloud"),
    CLOUD_BACKUP("cloud_backup", "Backup cloud"),
    /** Dinyalakan per toko oleh super admin, tidak ikut paket. */
    PPOB("ppob", "PPOB online")
}

fun interface FeatureAccess {
    suspend fun requireFeature(storeId: String, feature: PaidFeature)
}

object FeatureAccessManager : FeatureAccess {
    private const val PREFS_NAME = "store_feature_flags"
    private lateinit var prefs: android.content.SharedPreferences
    private val json = ApiClient.json

    fun init(context: Context) {
        prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
    }

    override suspend fun requireFeature(storeId: String, feature: PaidFeature) {
        val cached = readCached(storeId)
        if (ApiClient.isConfigured) {
            try {
                val grants = ApiClient.get<List<StoreFeatureFlag>>("/v1/stores/$storeId/features")
                writeCached(storeId, grants)
                if (grants.any { it.featureKey == feature.key && it.isActive() }) return
                throw FeatureNotAvailableException(feature)
            } catch (e: FeatureNotAvailableException) {
                throw e
            } catch (e: IOException) {
                if (cached.any { it.featureKey == feature.key && it.isActive() }) return
                throw e
            }
        }
        if (cached.none { it.featureKey == feature.key && it.isActive() }) {
            throw FeatureNotAvailableException(feature)
        }
    }

    suspend fun isEnabled(storeId: String, feature: PaidFeature): Boolean = try {
        requireFeature(storeId, feature)
        true
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        false
    }

    private fun readCached(storeId: String): List<StoreFeatureFlag> = runCatching {
        prefs.getString(storeId, null)?.let { json.decodeFromString<List<StoreFeatureFlag>>(it) }
    }.getOrNull().orEmpty()

    private fun writeCached(storeId: String, grants: List<StoreFeatureFlag>) {
        prefs.edit().putString(storeId, json.encodeToString(grants)).apply()
    }
}

class FeatureNotAvailableException(feature: PaidFeature) :
    IllegalStateException("${feature.label} memerlukan paket Toko atau Juragan yang aktif.")
