package com.wahyuakbarwibowo.aminmartkasir.data.repository

import com.wahyuakbarwibowo.aminmartkasir.data.local.dao.PhoneHistoryDao
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.PhoneHistoryEntity
import com.wahyuakbarwibowo.aminmartkasir.data.remote.ApiException
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.PpobProduct
import com.wahyuakbarwibowo.aminmartkasir.ui.viewmodel.cleanCustomerNo
import com.wahyuakbarwibowo.aminmartkasir.utils.DateUtils
import java.io.IOException
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import org.mockito.kotlin.any
import org.mockito.kotlin.anyOrNull
import org.mockito.kotlin.doReturn
import org.mockito.kotlin.eq
import org.mockito.kotlin.mock
import org.mockito.kotlin.never
import org.mockito.kotlin.verify

class PpobRepositoryTest {
    private val product = PpobProduct("xld10", "prepaid", "Xl 10.000", "Pulsa", "XL", price = 11000)
    private val order = PhoneHistoryEntity(phoneNumber = "087800001230", notes = "TRX Digital: Xl 10.000", createdAt = DateUtils.nowDateTime())
    private val pending = order.copy(id = 7, remoteId = "r1", status = "pending")

    private fun dao(waiting: List<PhoneHistoryEntity> = emptyList()): PhoneHistoryDao = mock {
        onBlocking { insertWithReceivable(any(), anyOrNull()) } doReturn 7L
        onBlocking { getPendingPpob() } doReturn waiting
    }

    private fun answer(status: String, sn: String = "") =
        """{"id":"r1","customer_no":"087800001230","price":11000,"status":"$status","sn":"$sn","message":"pesan"}"""

    private fun buy(dao: PhoneHistoryDao, respond: () -> String) = runBlocking {
        PpobRepository(dao, "toko", { _, _, _ -> respond() }).buy(product, null, order, null)
    }

    private fun sync(dao: PhoneHistoryDao, now: Long = System.currentTimeMillis(), respond: () -> String) = runBlocking {
        PpobRepository(dao, "toko", { _, _, _ -> respond() }).syncPending(now)
    }

    @Test
    fun `sukses menyimpan SN agar tercetak di struk`() = runBlocking {
        val dao = dao()
        buy(dao) { answer("success", "SN123") }
        verify(dao).settlePpob(7, "success", "TRX Digital: Xl 10.000\nNOTE: SN123")
    }

    @Test
    fun `koneksi putus atau server error tetap pending`() = runBlocking {
        listOf<() -> String>({ throw IOException() }, { throw ApiException(502, "x") }).forEach { respond ->
            val dao = dao()
            assertEquals("pending", buy(dao, respond).status)
            verify(dao, never()).settlePpob(any(), any(), anyOrNull())
        }
    }

    @Test
    fun `ditolak server langsung gagal`() = runBlocking {
        val dao = dao()
        try {
            buy(dao) { throw ApiException(409, "Saldo kurang") }
            fail("harus melempar")
        } catch (e: ApiException) {
            assertEquals("Saldo kurang", e.message)
        }
        verify(dao).settlePpob(7, "failed", order.notes)
    }

    @Test
    fun `transaksi yang tidak dikenal server baru dianggap gagal setelah lama`() = runBlocking {
        val later = System.currentTimeMillis() + 10 * 60_000
        val missing: () -> String = { throw ApiException(404, "x") }
        dao(listOf(pending)).let { sync(it, respond = missing); verify(it, never()).settlePpob(any(), any(), anyOrNull()) }
        dao(listOf(pending)).let { sync(it, later, missing); verify(it).settlePpob(eq(7), eq("failed"), anyOrNull()) }
        dao(listOf(pending)).let { sync(it, later) { answer("inquiry") }; verify(it).settlePpob(eq(7), eq("failed"), anyOrNull()) }
        dao(listOf(pending)).let { sync(it, later) { answer("pending") }; verify(it, never()).settlePpob(any(), any(), anyOrNull()) }
        dao(listOf(pending)).let { sync(it, later) { throw IOException() }; verify(it, never()).settlePpob(any(), any(), anyOrNull()) }
    }

    @Test
    fun `nomor dari kontak dirapikan`() {
        assertEquals("081234567890", cleanCustomerNo("+62 812-3456-7890"))
        assertEquals("530000000001", cleanCustomerNo(" 530000000001 "))
        assertTrue(cleanCustomerNo("  ").isEmpty())
    }
}
