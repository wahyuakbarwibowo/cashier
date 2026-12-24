package com.wahyuakbarwibowo.aminmartkasir.data.local.entity

import androidx.room.ColumnInfo
import androidx.room.Entity
import androidx.room.Index
import androidx.room.PrimaryKey

@Entity(tableName = "products", indices = [Index(value = ["remoteId"], unique = true)])
data class ProductEntity(
    @PrimaryKey(autoGenerate = true)
    val id: Long = 0,
    val code: String? = null,
    val name: String,
    val purchasePrice: Double = 0.0,
    val purchasePackagePrice: Double = 0.0,
    val purchasePackageQty: Int = 0,
    val sellingPrice: Double = 0.0,
    val packagePrice: Double = 0.0,
    val packageQty: Int = 0,
    val discount: Double = 0.0,
    val stock: Int = 0,
    val lowStockThreshold: Int = 5,
    val createdAt: String? = null,
    val updatedAt: String? = null,
    val remoteId: String? = null,
    val syncUpdatedAt: Long = 0,
    val isSynced: Boolean = false,
    val isDeleted: Boolean = false,
    /**
     * Stok terakhir yang disepakati dengan cloud; selisih `stock - syncedStock` adalah
     * delta yang belum dikirim. Null = basis tidak diketahui (data dari versi lama/backup).
     */
    val syncedStock: Int? = 0,
    /** Kiriman delta stok yang belum dikonfirmasi server; dikirim ulang dengan ID yang sama. */
    val pendingStockOpId: String? = null,
    @ColumnInfo(defaultValue = "0")
    val pendingStockDelta: Int = 0
)
