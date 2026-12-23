package com.wahyuakbarwibowo.aminmartkasir.data.local.dao

import androidx.room.*
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.DigitalProductEntity
import kotlinx.coroutines.flow.Flow

@Dao
interface DigitalProductDao {
    /** Termasuk yang sudah dihapus. */
    @Query("SELECT * FROM digital_products")
    suspend fun getAllDigitalProductsForBackup(): List<DigitalProductEntity>

    @Query("SELECT * FROM digital_products WHERE isDeleted = 0 ORDER BY sortOrder ASC, name ASC")
    fun getAllDigitalProducts(): Flow<List<DigitalProductEntity>>

    @Query("SELECT * FROM digital_products WHERE isDeleted = 0 AND category = :category ORDER BY sortOrder ASC, name ASC")
    fun getDigitalProductsByCategory(category: String): Flow<List<DigitalProductEntity>>

    @Query("SELECT * FROM digital_products WHERE id = :id")
    suspend fun getDigitalProductById(id: Long): DigitalProductEntity?

    @Query("SELECT * FROM digital_products WHERE isDeleted = 0 AND instr(LOWER(name), LOWER(:query)) > 0 ORDER BY sortOrder ASC, name ASC")
    fun searchDigitalProducts(query: String): Flow<List<DigitalProductEntity>>

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insert(digitalProduct: DigitalProductEntity): Long

    @Update
    suspend fun update(digitalProduct: DigitalProductEntity)

    @Query("UPDATE digital_products SET isDeleted = 1 WHERE id = :id")
    suspend fun deleteById(id: Long)
}
