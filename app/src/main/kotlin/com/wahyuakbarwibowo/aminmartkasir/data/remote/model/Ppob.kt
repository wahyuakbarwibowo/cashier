package com.wahyuakbarwibowo.aminmartkasir.data.remote.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class PpobCatalog(
    val balance: Long,
    /** Mode uji: tidak ada pulsa yang benar-benar terkirim. */
    val testing: Boolean,
    val products: List<PpobProduct>
)

@Serializable
data class PpobProduct(
    val sku: String,
    val kind: String,
    val name: String,
    val category: String,
    val brand: String,
    val type: String = "",
    val description: String = "",
    /** Modal toko; untuk pascabayar hanya biaya admin. */
    val price: Long
) {
    val isPostpaid: Boolean get() = kind == "pasca"
}

@Serializable
data class PpobOrder(
    val id: String,
    val sku: String,
    @SerialName("customer_no") val customerNo: String,
    val price: Long = 0
)

@Serializable
data class PpobTransaction(
    val id: String,
    @SerialName("customer_no") val customerNo: String,
    @SerialName("customer_name") val customerName: String = "",
    /** Dipotong dari saldo toko. */
    val price: Long,
    /** Pascabayar: total tagihan pelanggan. */
    val bill: Long = 0,
    /** inquiry, pending, success, atau failed. */
    val status: String,
    val sn: String = "",
    val message: String = ""
)
