package com.wahyuakbarwibowo.aminmartkasir.data.repository

import com.wahyuakbarwibowo.aminmartkasir.data.remote.ApiClient
import com.wahyuakbarwibowo.aminmartkasir.data.remote.ApiException
import com.wahyuakbarwibowo.aminmartkasir.data.local.dao.ProductDao
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.ProductEntity
import com.wahyuakbarwibowo.aminmartkasir.data.remote.FeatureAccessManager
import com.wahyuakbarwibowo.aminmartkasir.data.remote.FeatureAccess
import com.wahyuakbarwibowo.aminmartkasir.data.remote.PaidFeature
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.CloudProduct
import java.util.UUID
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

interface ProductCloudDataSource {
    suspend fun findProduct(storeId: String, remoteId: String): CloudProduct?
    /** Upsert data produk tanpa kolom stock; baris baru mulai dari stok 0 di server. */
    suspend fun upsertProduct(product: CloudProduct)
    suspend fun getProducts(storeId: String): List<CloudProduct>
    /** Tambahkan [delta] ke stok server sekali saja per [opId]; null bila produk tidak ada. */
    suspend fun addStock(storeId: String, remoteId: String, delta: Int, opId: String): Int?
}

class ApiProductCloudDataSource : ProductCloudDataSource {
    private fun path(storeId: String) = "/v1/stores/$storeId/products"

    override suspend fun findProduct(storeId: String, remoteId: String): CloudProduct? = try {
        ApiClient.get<CloudProduct>("${path(storeId)}/$remoteId")
    } catch (e: ApiException) {
        if (e.status == 404) null else throw e
    }

    // Server mengabaikan stock di sini; stok hanya berubah lewat addStock.
    override suspend fun upsertProduct(product: CloudProduct) {
        ApiClient.request(
            "PUT", "${path(product.storeId)}/${product.remoteId}",
            ApiClient.json.encodeToString(CloudProduct.serializer(), product)
        )
    }

    override suspend fun addStock(storeId: String, remoteId: String, delta: Int, opId: String): Int? = try {
        val response = ApiClient.request(
            "POST", "${path(storeId)}/$remoteId/stock", buildJsonObject {
                put("delta", delta)
                put("op_id", opId)
            }.toString()
        )
        ApiClient.json.parseToJsonElement(response).jsonObject.getValue("stock").jsonPrimitive.int
    } catch (e: ApiException) {
        if (e.status == 404) null else throw e
    }

    override suspend fun getProducts(storeId: String): List<CloudProduct> {
        val all = mutableListOf<CloudProduct>()
        do {
            val after = all.lastOrNull()?.let { "?after=${it.remoteId}" }.orEmpty()
            val page = ApiClient.get<List<CloudProduct>>(path(storeId) + after)
            all += page
        } while (page.size == PAGE_SIZE)
        return all
    }

    private companion object {
        // Harus sama dengan pageSize di server.
        const val PAGE_SIZE = 500
    }
}

class ProductSyncRepository(
    private val productDao: ProductDao,
    private val cloud: ProductCloudDataSource = ApiProductCloudDataSource(),
    private val featureAccess: FeatureAccess = FeatureAccessManager
) {
    companion object {
        private val syncMutex = Mutex()
    }

    suspend fun sync(storeId: String): Int = syncMutex.withLock {
        featureAccess.requireFeature(storeId, PaidFeature.PRODUCT_SYNC)
        var pushed = 0
        for (local in productDao.getPendingSync()) {
            val remoteId = local.remoteId ?: UUID.randomUUID().toString().also {
                productDao.assignRemoteId(local.id, it)
            }
            val product = local.copy(remoteId = remoteId)
            val existingRemote = cloud.findProduct(storeId, remoteId)
            // Hasil impor yang sudah ada di cloud: data dan stok cloud diambil di tahap tarik.
            if (product.isSynced && product.syncedStock == null && existingRemote != null) continue
            // isSynced = true di sini berarti hanya delta stok yang tertunda, kecuali produk itu
            // tidak ada di cloud (impor backup dari server lain) sehingga harus dikirim utuh.
            if (!product.isSynced || existingRemote == null) {
                if (existingRemote != null && existingRemote.syncUpdatedAt > product.syncUpdatedAt) {
                    applyRemote(existingRemote.toLocal(product.id), product.syncUpdatedAt, false)
                } else {
                    cloud.upsertProduct(product.toCloud(storeId))
                    productDao.markSynced(product.id, product.syncUpdatedAt)
                    pushed++
                }
            }
            pushStock(storeId, product, existingRemote)
        }

        cloud.getProducts(storeId).forEach { remoteProduct ->
            val local = productDao.getByRemoteId(remoteProduct.remoteId)
            if (local == null) {
                productDao.insertIfAbsent(remoteProduct.toLocal(0))
            } else {
                if (local.isSynced && remoteProduct.syncUpdatedAt > local.syncUpdatedAt) {
                    applyRemote(remoteProduct.toLocal(local.id), local.syncUpdatedAt, true)
                }
                productDao.reconcileStock(local.id, remoteProduct.stock)
            }
        }
        pushed
    }

    /**
     * Kirim selisih stok sejak sync terakhir. Basis null (data versi lama) memakai stok
     * server saat ini, sehingga stok lokal menimpa sekali lalu sesudahnya berbasis delta.
     * Kiriman yang belum dikonfirmasi diulang dulu dengan ID yang sama; server mengabaikan
     * ID yang sudah diterapkan, jadi respons yang hilang tidak membuat stok terhitung dua kali.
     */
    private suspend fun pushStock(storeId: String, local: ProductEntity, remoteBefore: CloudProduct?) {
        val base = local.syncedStock ?: remoteBefore?.stock ?: 0
        val delta = if (local.pendingStockOpId != null) local.pendingStockDelta else local.stock - base
        if (delta == 0) {
            if (local.syncedStock == null) productDao.markStockPushed(local.id, local.stock, base)
            return
        }
        val opId = local.pendingStockOpId ?: UUID.randomUUID().toString().also {
            productDao.beginStockPush(local.id, base, it, delta)
        }
        val pushedStock = base + delta
        val serverStock = cloud.addStock(storeId, requireNotNull(local.remoteId), delta, opId)
            ?: error("Stok ${local.name} ditolak server")
        productDao.markStockPushed(local.id, pushedStock, serverStock)
        // Penjualan setelah kiriman tertunda itu masih harus dikirim.
        if (local.stock != pushedStock) {
            val rest = local.copy(
                stock = local.stock + serverStock - pushedStock, syncedStock = serverStock,
                pendingStockOpId = null, pendingStockDelta = 0
            )
            pushStock(storeId, rest, remoteBefore)
        }
    }

    private fun ProductEntity.toCloud(storeId: String) = CloudProduct(
        remoteId = requireNotNull(remoteId), storeId = storeId, code = code, name = name,
        purchasePrice = purchasePrice, purchasePackagePrice = purchasePackagePrice,
        purchasePackageQty = purchasePackageQty, sellingPrice = sellingPrice,
        packagePrice = packagePrice, packageQty = packageQty, discount = discount,
        stock = stock, lowStockThreshold = lowStockThreshold, createdAt = createdAt,
        updatedAt = updatedAt, syncUpdatedAt = syncUpdatedAt, isDeleted = isDeleted
    )

    private fun CloudProduct.toLocal(id: Long) = ProductEntity(
        id = id, remoteId = remoteId, code = code, name = name,
        purchasePrice = purchasePrice, purchasePackagePrice = purchasePackagePrice,
        purchasePackageQty = purchasePackageQty, sellingPrice = sellingPrice,
        packagePrice = packagePrice, packageQty = packageQty, discount = discount,
        stock = stock, lowStockThreshold = lowStockThreshold, createdAt = createdAt,
        updatedAt = updatedAt, syncUpdatedAt = syncUpdatedAt, isSynced = true,
        isDeleted = isDeleted, syncedStock = stock
    )

    private suspend fun applyRemote(product: ProductEntity, expectedAt: Long, expectedSynced: Boolean) {
        productDao.applyRemoteIfUnchanged(
            id = product.id,
            code = product.code,
            name = product.name,
            purchasePrice = product.purchasePrice,
            purchasePackagePrice = product.purchasePackagePrice,
            purchasePackageQty = product.purchasePackageQty,
            sellingPrice = product.sellingPrice,
            packagePrice = product.packagePrice,
            packageQty = product.packageQty,
            discount = product.discount,
            lowStockThreshold = product.lowStockThreshold,
            createdAt = product.createdAt,
            updatedAt = product.updatedAt,
            remoteId = requireNotNull(product.remoteId),
            syncUpdatedAt = product.syncUpdatedAt,
            isDeleted = product.isDeleted,
            expectedSyncUpdatedAt = expectedAt,
            expectedIsSynced = expectedSynced
        )
    }
}
