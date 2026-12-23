package com.wahyuakbarwibowo.aminmartkasir.data.remote.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import java.time.Instant

@Serializable
data class StoreFeatureFlag(
    @SerialName("store_id") val storeId: String,
    @SerialName("feature_key") val featureKey: String,
    val enabled: Boolean,
    @SerialName("expires_at") val expiresAt: String? = null
) {
    fun isActive(now: Instant = Instant.now()): Boolean = enabled &&
        (expiresAt == null || runCatching { Instant.parse(expiresAt).isAfter(now) }.getOrDefault(false))
}
