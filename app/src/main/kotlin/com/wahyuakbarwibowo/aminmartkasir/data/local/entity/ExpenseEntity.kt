package com.wahyuakbarwibowo.aminmartkasir.data.local.entity

import androidx.room.ColumnInfo
import androidx.room.Entity
import androidx.room.Index
import androidx.room.PrimaryKey

@Entity(tableName = "expenses", indices = [Index("createdAt")])
data class ExpenseEntity(
    @PrimaryKey(autoGenerate = true)
    val id: Long = 0,
    val category: String,
    val amount: Double = 0.0,
    val notes: String? = null,
    val createdAt: String? = null,
    /** Soft delete: baris tetap disimpan, semua daftar dan total mengabaikannya. */
    @ColumnInfo(defaultValue = "0")
    val isDeleted: Boolean = false
)

/** Kategori pengeluaran otomatis dari pembelian stok ke supplier. */
const val STOCK_PURCHASE_CATEGORY = "Pembelian Stok"
