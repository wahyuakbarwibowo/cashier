package com.wahyuakbarwibowo.aminmartkasir.data.repository

import com.wahyuakbarwibowo.aminmartkasir.data.local.dao.PhoneHistoryDao
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.PhoneHistoryEntity
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.ReceivableEntity
import com.wahyuakbarwibowo.aminmartkasir.data.remote.ApiClient
import com.wahyuakbarwibowo.aminmartkasir.data.remote.ApiException
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.PpobCatalog
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.PpobOrder
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.PpobProduct
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.PpobTransaction
import com.wahyuakbarwibowo.aminmartkasir.utils.DateUtils
import java.io.IOException
import java.util.UUID
import kotlinx.serialization.encodeToString

/**
 * PPOB online lewat server. Transaksi dicatat di kasir sebagai pending sebelum dikirim,
 * jadi koneksi yang putus atau aplikasi yang tertutup tidak menghilangkan jejaknya.
 */
class PpobRepository(
    private val dao: PhoneHistoryDao,
    storeId: String,
    private val request: suspend (method: String, path: String, body: String?) -> String =
        { method, path, body -> ApiClient.request(method, path, body) }
) {
    private val base = "/v1/stores/$storeId/ppob"
    private val json = ApiClient.json

    suspend fun catalog(): PpobCatalog = json.decodeFromString(request("GET", base, null))

    suspend fun inquire(product: PpobProduct, customerNo: String): PpobTransaction {
        val order = PpobOrder(UUID.randomUUID().toString(), product.sku, customerNo)
        return json.decodeFromString(request("POST", "$base/inquiries", json.encodeToString(order)))
    }

    /** [inquiry] wajib untuk pascabayar. Hasil pending berarti masih diproses, bukan gagal. */
    suspend fun buy(
        product: PpobProduct,
        inquiry: PpobTransaction?,
        history: PhoneHistoryEntity,
        receivable: ReceivableEntity?
    ): PhoneHistoryEntity {
        val remoteId = inquiry?.id ?: UUID.randomUUID().toString()
        val pending = history.copy(remoteId = remoteId, status = "pending")
        val id = dao.insertWithReceivable(pending, receivable)
        try {
            val response = if (inquiry != null) {
                request("POST", "$base/transactions/$remoteId/pay", null)
            } else {
                val order = PpobOrder(remoteId, product.sku, pending.phoneNumber.orEmpty(), product.price)
                request("POST", "$base/transactions", json.encodeToString(order))
            }
            settle(pending.copy(id = id), json.decodeFromString(response))
        } catch (e: ApiException) {
            // 4xx: server menolak sebelum membeli. 5xx tidak pasti, biarkan pending.
            if (e.status >= 500) return pending.copy(id = id)
            dao.settlePpob(id, "failed", pending.notes)
            throw e
        } catch (e: IOException) {
            return pending.copy(id = id)
        }
        return dao.getPhoneHistoryById(id) ?: pending.copy(id = id)
    }

    /** Perbarui transaksi yang masih diproses; mengembalikan jumlah yang belum selesai. */
    suspend fun syncPending(now: Long = System.currentTimeMillis()): Int {
        dao.getPendingPpob().forEach { item ->
            // Jauh lebih lama dari batas waktu kirim, jadi permintaannya pasti sudah tidak di jalan.
            val isOld = item.createdAt?.let { runCatching { DateUtils.parseDateTime(it) }.getOrNull() }
                ?.let { now - it.time > NEVER_ARRIVED_MS } ?: true
            try {
                val remote = json.decodeFromString<PpobTransaction>(
                    request("GET", "$base/transactions/${item.remoteId}", null)
                )
                // Tagihan yang masih "inquiry" berarti permintaan bayarnya tidak pernah sampai.
                if (remote.status == "inquiry" && isOld) dao.settlePpob(item.id, "failed", item.notes)
                else settle(item, remote)
            } catch (e: ApiException) {
                if (e.status == 404 && isOld) dao.settlePpob(item.id, "failed", item.notes)
            } catch (e: IOException) {
                return dao.getPendingPpob().size // offline; coba lagi nanti
            }
        }
        return dao.getPendingPpob().size
    }

    suspend fun find(id: Long): PhoneHistoryEntity? = dao.getPhoneHistoryById(id)

    private suspend fun settle(item: PhoneHistoryEntity, remote: PpobTransaction) {
        // Format NOTE sama dengan transaksi manual, jadi SN/token ikut tercetak di struk.
        val note = remote.sn.ifBlank { if (remote.status == "failed") remote.message else "" }.replace('\n', ' ').trim()
        val notes = if (note.isEmpty()) item.notes else "${item.notes}\nNOTE: $note"
        if (remote.status == "success" || remote.status == "failed") dao.settlePpob(item.id, remote.status, notes)
    }

    private companion object {
        const val NEVER_ARRIVED_MS = 5 * 60_000L
    }
}
