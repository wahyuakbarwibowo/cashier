package com.wahyuakbarwibowo.aminmartkasir.data.local.dao

import androidx.room.*
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.ReceivableEntity
import kotlinx.coroutines.flow.Flow

@Dao
interface ReceivableDao {
    /** Termasuk yang sudah dihapus. */
    @Query("SELECT * FROM receivables")
    suspend fun getAllReceivablesForBackup(): List<ReceivableEntity>

    @Query("SELECT * FROM receivables WHERE isDeleted = 0 ORDER BY createdAt DESC, id DESC")
    fun getAllReceivables(): Flow<List<ReceivableEntity>>

    @Query("SELECT * FROM receivables WHERE isDeleted = 0 ORDER BY createdAt DESC, id DESC LIMIT :limit OFFSET :offset")
    suspend fun getReceivables(limit: Int, offset: Int): List<ReceivableEntity>

    @Query("SELECT * FROM receivables WHERE isDeleted = 0 AND status = :status ORDER BY createdAt DESC, id DESC LIMIT :limit OFFSET :offset")
    suspend fun getReceivablesByStatus(status: String, limit: Int, offset: Int): List<ReceivableEntity>

    @Query("SELECT * FROM receivables WHERE isDeleted = 0 AND customerId = :customerId ORDER BY createdAt DESC, id DESC")
    fun getReceivablesByCustomerId(customerId: Long): Flow<List<ReceivableEntity>>

    @Query("SELECT * FROM receivables WHERE id = :id")
    suspend fun getReceivableById(id: Long): ReceivableEntity?

    @Query("SELECT * FROM receivables WHERE isDeleted = 0 AND saleId = :saleId")
    suspend fun getReceivableBySaleId(saleId: Long): ReceivableEntity?

    @Query("SELECT * FROM receivables WHERE isDeleted = 0 AND status = :status ORDER BY dueDate ASC")
    fun getReceivablesByStatus(status: String): Flow<List<ReceivableEntity>>

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insert(receivable: ReceivableEntity): Long

    @Update
    suspend fun update(receivable: ReceivableEntity)

    @Query("UPDATE receivables SET isDeleted = 1 WHERE id = :id")
    suspend fun deleteById(id: Long)

    @Query("UPDATE receivables SET status = :status WHERE id = :id")
    suspend fun updateStatus(id: Long, status: String)

    /** Tambah pembayaran relatif ke nilai di DB (bukan salinan di UI) agar tap ganda/list basi tidak menimpa. */
    @Query("""UPDATE receivables SET paidAmount = paidAmount + :amount,
        status = CASE WHEN paidAmount + :amount >= amount THEN 'paid' ELSE 'pending' END
        WHERE id = :id""")
    suspend fun addPayment(id: Long, amount: Double)
}
