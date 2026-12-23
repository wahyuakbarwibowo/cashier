package com.wahyuakbarwibowo.aminmartkasir.data.local.dao

import androidx.room.*
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.DigitalCategoryEntity
import kotlinx.coroutines.flow.Flow

@Dao
interface DigitalCategoryDao {
    /** Termasuk yang sudah dihapus. */
    @Query("SELECT * FROM digital_categories")
    suspend fun getAllDigitalCategoriesForBackup(): List<DigitalCategoryEntity>

    @Query("SELECT * FROM digital_categories WHERE isDeleted = 0 ORDER BY sortOrder ASC, name ASC")
    fun getAllDigitalCategories(): Flow<List<DigitalCategoryEntity>>

    @Query("SELECT * FROM digital_categories WHERE id = :id")
    suspend fun getDigitalCategoryById(id: Long): DigitalCategoryEntity?

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insert(digitalCategory: DigitalCategoryEntity): Long

    @Update
    suspend fun update(digitalCategory: DigitalCategoryEntity)

    @Query("UPDATE digital_categories SET isDeleted = 1 WHERE id = :id")
    suspend fun deleteById(id: Long)
}
