package com.wahyuakbarwibowo.aminmartkasir.data.local.dao

import androidx.room.*
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.ExpenseEntity
import kotlinx.coroutines.flow.Flow

data class CategoryExpenseDto(
    val category: String,
    val totalAmount: Double
)

@Dao
interface ExpenseDao {
    /** Termasuk yang sudah dihapus. */
    @Query("SELECT * FROM expenses")
    suspend fun getAllExpensesForBackup(): List<ExpenseEntity>

    @Query("SELECT * FROM expenses WHERE isDeleted = 0 ORDER BY id DESC")
    fun getAllExpenses(): Flow<List<ExpenseEntity>>

    @Query("SELECT * FROM expenses WHERE isDeleted = 0 ORDER BY id DESC LIMIT :limit OFFSET :offset")
    suspend fun getExpenses(limit: Int, offset: Int): List<ExpenseEntity>

    @Query(
        "SELECT * FROM expenses WHERE isDeleted = 0 AND createdAt >= :startDateTime AND createdAt <= :endDateTime " +
            "ORDER BY id DESC LIMIT :limit OFFSET :offset"
    )
    suspend fun getExpensesByDateRange(
        startDateTime: String,
        endDateTime: String,
        limit: Int,
        offset: Int
    ): List<ExpenseEntity>

    @Query("SELECT * FROM expenses WHERE id = :id")
    suspend fun getExpenseById(id: Long): ExpenseEntity?


    @Query("SELECT SUM(amount) FROM expenses WHERE isDeleted = 0 AND createdAt >= :startDate AND createdAt <= :endDate")
    suspend fun getTotalExpensesByDateRange(startDate: String, endDate: String): Double?

    @Query("SELECT SUM(amount) FROM expenses WHERE isDeleted = 0")
    suspend fun getTotalExpensesAllTime(): Double?

    @Query("SELECT category, SUM(amount) as totalAmount FROM expenses WHERE isDeleted = 0 AND createdAt >= :startDate AND createdAt <= :endDate GROUP BY category ORDER BY totalAmount DESC")
    suspend fun getExpensesByCategoryByDateRange(startDate: String, endDate: String): List<CategoryExpenseDto>

    @Query("SELECT category, SUM(amount) as totalAmount FROM expenses WHERE isDeleted = 0 GROUP BY category ORDER BY totalAmount DESC")
    suspend fun getExpensesByCategoryAllTime(): List<CategoryExpenseDto>

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insert(expense: ExpenseEntity): Long

    @Update
    suspend fun update(expense: ExpenseEntity)

    @Query("UPDATE expenses SET isDeleted = 1 WHERE id = :id")
    suspend fun deleteById(id: Long)
}
