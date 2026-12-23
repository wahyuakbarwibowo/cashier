package com.wahyuakbarwibowo.aminmartkasir.data.local.entity

import androidx.room.ColumnInfo
import androidx.room.Entity
import androidx.room.PrimaryKey

@Entity(tableName = "digital_categories")
data class DigitalCategoryEntity(
    @PrimaryKey(autoGenerate = true)
    val id: Long = 0,
    val name: String,
    val icon: String? = null,
    val sortOrder: Int = 0,
    /** Soft delete: baris tetap disimpan, semua daftar dan total mengabaikannya. */
    @ColumnInfo(defaultValue = "0")
    val isDeleted: Boolean = false
)
