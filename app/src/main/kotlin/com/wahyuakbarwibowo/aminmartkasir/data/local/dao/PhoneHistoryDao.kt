package com.wahyuakbarwibowo.aminmartkasir.data.local.dao

import androidx.room.*
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.PhoneHistoryEntity
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.ReceivableEntity
import kotlinx.coroutines.flow.Flow

@Dao
interface PhoneHistoryDao {
    @Query("SELECT * FROM phone_history ORDER BY id DESC")
    fun getAllPhoneHistory(): Flow<List<PhoneHistoryEntity>>

    @Query("SELECT * FROM phone_history ORDER BY id DESC LIMIT :limit OFFSET :offset")
    suspend fun getPhoneHistory(limit: Int, offset: Int): List<PhoneHistoryEntity>

    @Query("SELECT * FROM phone_history WHERE id = :id")
    suspend fun getPhoneHistoryById(id: Long): PhoneHistoryEntity?

    @Query("SELECT * FROM phone_history WHERE category = :category ORDER BY id DESC")
    fun getPhoneHistoryByCategory(category: String): Flow<List<PhoneHistoryEntity>>


    @Query("SELECT * FROM phone_history WHERE createdAt >= :startDate AND createdAt <= :endDate AND status <> 'failed' ORDER BY id DESC")
    suspend fun getPhoneHistoryByRange(startDate: String, endDate: String): List<PhoneHistoryEntity>

    @Query("SELECT SUM(sellingPrice) FROM phone_history WHERE createdAt >= :startDate AND createdAt <= :endDate AND status <> 'failed'")
    suspend fun getTotalDigitalRevenueByDateRange(startDate: String, endDate: String): Double?

    @Query("SELECT SUM(profit) FROM phone_history WHERE createdAt >= :startDate AND createdAt <= :endDate AND status <> 'failed'")
    suspend fun getTotalDigitalProfitByDateRange(startDate: String, endDate: String): Double?

    @Query("SELECT SUM(sellingPrice) FROM phone_history WHERE status <> 'failed'")
    suspend fun getTotalDigitalRevenueAllTime(): Double?

    @Query("SELECT SUM(profit) FROM phone_history WHERE status <> 'failed'")
    suspend fun getTotalDigitalProfitAllTime(): Double?

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insert(phoneHistory: PhoneHistoryEntity): Long

    @Update
    suspend fun update(phoneHistory: PhoneHistoryEntity)

    @Delete
    suspend fun delete(phoneHistory: PhoneHistoryEntity)

    @Query("DELETE FROM phone_history WHERE id = :id")
    suspend fun deleteById(id: Long)

    @Insert
    suspend fun insertReceivable(receivable: ReceivableEntity): Long

    /** Transaksi digital dan piutangnya (bila Hutang) disimpan bersama atau tidak sama sekali. */
    @Transaction
    suspend fun insertWithReceivable(phoneHistory: PhoneHistoryEntity, receivable: ReceivableEntity?): Long {
        return insert(phoneHistory.copy(receivableId = receivable?.let { insertReceivable(it) }))
    }

    @Query("SELECT * FROM phone_history WHERE status = 'pending' AND remoteId IS NOT NULL ORDER BY id")
    suspend fun getPendingPpob(): List<PhoneHistoryEntity>

    @Query("UPDATE phone_history SET status = :status, notes = :notes WHERE id = :id AND status = 'pending'")
    suspend fun closePending(id: Long, status: String, notes: String?): Int

    @Query("UPDATE receivables SET isDeleted = 1 WHERE id = (SELECT receivableId FROM phone_history WHERE id = :id)")
    suspend fun cancelReceivable(id: Long)

    /** Tutup transaksi PPOB online satu kali; yang gagal ikut membatalkan piutangnya. */
    @Transaction
    suspend fun settlePpob(id: Long, status: String, notes: String?) {
        if (closePending(id, status, notes) > 0 && status == "failed") cancelReceivable(id)
    }

    @Query("""SELECT * FROM phone_history
        WHERE instr(LOWER(phoneNumber), LOWER(:query)) > 0 OR instr(LOWER(provider), LOWER(:query)) > 0
            OR instr(LOWER(notes), LOWER(:query)) > 0 OR instr(LOWER(customerName), LOWER(:query)) > 0
        ORDER BY createdAt DESC, id DESC LIMIT :limit""")
    suspend fun searchPhoneHistory(query: String, limit: Int): List<PhoneHistoryEntity>
}
