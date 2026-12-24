package com.wahyuakbarwibowo.aminmartkasir.data.local.entity

import androidx.room.ColumnInfo
import androidx.room.Entity
import androidx.room.Index
import androidx.room.PrimaryKey

@Entity(
    tableName = "phone_history",
    indices = [Index("createdAt")]
)
data class PhoneHistoryEntity(
    @PrimaryKey(autoGenerate = true)
    val id: Long = 0,
    val category: String = "PULSA",
    val phoneNumber: String? = null,
    val customerName: String? = null,
    val provider: String? = null,
    val senderName: String? = null,
    val receiverName: String? = null,
    val amount: Double = 0.0,
    val costPrice: Double = 0.0,
    val sellingPrice: Double = 0.0,
    val profit: Double = 0.0,
    val notes: String? = null,
    val paid: Double = 0.0,
    val createdAt: String? = null,
    /** ID transaksi PPOB online di server; null untuk transaksi yang dicatat manual. */
    val remoteId: String? = null,
    /** success, pending, atau failed. Yang failed tidak dihitung di laporan. */
    @ColumnInfo(defaultValue = "success")
    val status: String = "success",
    /** Piutang transaksi ini, dibatalkan bila transaksinya gagal. */
    val receivableId: Long? = null
)
