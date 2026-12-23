package com.wahyuakbarwibowo.aminmartkasir.data.local.dao

import androidx.room.*
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.PaymentMethodEntity
import kotlinx.coroutines.flow.Flow

@Dao
interface PaymentMethodDao {
    /** Termasuk yang sudah dihapus. */
    @Query("SELECT * FROM payment_methods")
    suspend fun getAllPaymentMethodsForBackup(): List<PaymentMethodEntity>

    @Query("SELECT * FROM payment_methods WHERE isDeleted = 0 ORDER BY sortOrder ASC, name ASC")
    fun getAllPaymentMethods(): Flow<List<PaymentMethodEntity>>

    @Query("SELECT * FROM payment_methods WHERE id = :id")
    suspend fun getPaymentMethodById(id: Long): PaymentMethodEntity?

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insert(paymentMethod: PaymentMethodEntity): Long

    @Update
    suspend fun update(paymentMethod: PaymentMethodEntity)

    @Query("UPDATE payment_methods SET isDeleted = 1 WHERE id = :id")
    suspend fun deleteById(id: Long)
}
