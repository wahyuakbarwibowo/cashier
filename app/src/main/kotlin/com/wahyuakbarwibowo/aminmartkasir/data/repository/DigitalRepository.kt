package com.wahyuakbarwibowo.aminmartkasir.data.repository

import com.wahyuakbarwibowo.aminmartkasir.data.local.dao.DigitalCategoryDao
import com.wahyuakbarwibowo.aminmartkasir.data.local.dao.DigitalProductDao
import com.wahyuakbarwibowo.aminmartkasir.data.local.dao.PhoneHistoryDao
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.DigitalCategoryEntity
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.DigitalProductEntity
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.PhoneHistoryEntity
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.ReceivableEntity
import kotlinx.coroutines.flow.Flow

class DigitalCategoryRepository(private val digitalCategoryDao: DigitalCategoryDao) {
    val allDigitalCategories: Flow<List<DigitalCategoryEntity>> = digitalCategoryDao.getAllDigitalCategories()

    suspend fun insert(digitalCategory: DigitalCategoryEntity): Long {
        return digitalCategoryDao.insert(digitalCategory)
    }

    suspend fun update(digitalCategory: DigitalCategoryEntity) {
        digitalCategoryDao.update(digitalCategory)
    }

    suspend fun delete(digitalCategory: DigitalCategoryEntity) {
        digitalCategoryDao.deleteById(digitalCategory.id)
    }

    suspend fun deleteById(id: Long) {
        digitalCategoryDao.deleteById(id)
    }
}

class DigitalProductRepository(private val digitalProductDao: DigitalProductDao) {
    val allDigitalProducts: Flow<List<DigitalProductEntity>> = digitalProductDao.getAllDigitalProducts()

    fun getDigitalProductsByCategory(category: String): Flow<List<DigitalProductEntity>> {
        return digitalProductDao.getDigitalProductsByCategory(category)
    }

    fun searchDigitalProducts(query: String): Flow<List<DigitalProductEntity>> {
        return digitalProductDao.searchDigitalProducts(query)
    }

    suspend fun insert(digitalProduct: DigitalProductEntity): Long {
        return digitalProductDao.insert(digitalProduct)
    }

    suspend fun update(digitalProduct: DigitalProductEntity) {
        digitalProductDao.update(digitalProduct)
    }

    suspend fun delete(digitalProduct: DigitalProductEntity) {
        digitalProductDao.deleteById(digitalProduct.id)
    }

    suspend fun deleteById(id: Long) {
        digitalProductDao.deleteById(id)
    }
}

class PhoneHistoryRepository(private val phoneHistoryDao: PhoneHistoryDao) {
    val allPhoneHistory: Flow<List<PhoneHistoryEntity>> = phoneHistoryDao.getAllPhoneHistory()

    suspend fun insertWithReceivable(phoneHistory: PhoneHistoryEntity, receivable: ReceivableEntity?): Long =
        phoneHistoryDao.insertWithReceivable(phoneHistory, receivable)

    suspend fun searchPhoneHistory(query: String, limit: Int = 100): List<PhoneHistoryEntity> =
        phoneHistoryDao.searchPhoneHistory(query, limit)

    suspend fun getPhoneHistoryById(id: Long): PhoneHistoryEntity? {
        return phoneHistoryDao.getPhoneHistoryById(id)
    }

    suspend fun getPhoneHistory(limit: Int, offset: Int): List<PhoneHistoryEntity> {
        return phoneHistoryDao.getPhoneHistory(limit, offset)
    }
    suspend fun getPhoneHistoryByRange(startDate: String, endDate: String): List<PhoneHistoryEntity> {
        return phoneHistoryDao.getPhoneHistoryByRange(startDate, endDate)
    }



    fun getPhoneHistoryByCategory(category: String): Flow<List<PhoneHistoryEntity>> {
        return phoneHistoryDao.getPhoneHistoryByCategory(category)
    }

    suspend fun insert(phoneHistory: PhoneHistoryEntity): Long {
        return phoneHistoryDao.insert(phoneHistory)
    }

    suspend fun update(phoneHistory: PhoneHistoryEntity) {
        phoneHistoryDao.update(phoneHistory)
    }

    suspend fun delete(phoneHistory: PhoneHistoryEntity) {
        phoneHistoryDao.delete(phoneHistory)
    }

    suspend fun deleteById(id: Long) {
        phoneHistoryDao.deleteById(id)
    }

    suspend fun getTotalDigitalRevenueByDateRange(startDate: String, endDate: String): Double {
        return phoneHistoryDao.getTotalDigitalRevenueByDateRange(startDate, endDate) ?: 0.0
    }

    suspend fun getTotalDigitalProfitByDateRange(startDate: String, endDate: String): Double {
        return phoneHistoryDao.getTotalDigitalProfitByDateRange(startDate, endDate) ?: 0.0
    }

    suspend fun getTotalDigitalRevenueAllTime(): Double {
        return phoneHistoryDao.getTotalDigitalRevenueAllTime() ?: 0.0
    }

    suspend fun getTotalDigitalProfitAllTime(): Double {
        return phoneHistoryDao.getTotalDigitalProfitAllTime() ?: 0.0
    }
}
