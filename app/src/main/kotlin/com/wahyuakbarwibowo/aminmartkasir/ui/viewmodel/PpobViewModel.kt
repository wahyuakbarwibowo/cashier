package com.wahyuakbarwibowo.aminmartkasir.ui.viewmodel

import android.content.SharedPreferences
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.CustomerEntity
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.PaymentMethodEntity
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.PhoneHistoryEntity
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.ReceivableEntity
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.PpobCatalog
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.PpobProduct
import com.wahyuakbarwibowo.aminmartkasir.data.remote.model.PpobTransaction
import com.wahyuakbarwibowo.aminmartkasir.data.repository.CustomerRepository
import com.wahyuakbarwibowo.aminmartkasir.data.repository.PaymentMethodRepository
import com.wahyuakbarwibowo.aminmartkasir.data.repository.PpobRepository
import com.wahyuakbarwibowo.aminmartkasir.utils.DateUtils
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class PpobUiState(
    val catalog: PpobCatalog? = null,
    val category: String? = null,
    val brand: String? = null,
    val query: String = "",
    val customerNo: String = "",
    val markup: Long = 0,
    /** Produk yang menunggu konfirmasi bayar; pascabayar selalu bersama [inquiry]. */
    val selected: PpobProduct? = null,
    val inquiry: PpobTransaction? = null,
    val paidAmount: String = "",
    val paymentMethods: List<PaymentMethodEntity> = emptyList(),
    val customers: List<CustomerEntity> = emptyList(),
    val paymentMethod: PaymentMethodEntity? = null,
    val customer: CustomerEntity? = null,
    val isLoading: Boolean = false,
    val isProcessing: Boolean = false,
    val result: PhoneHistoryEntity? = null,
    val error: String? = null
) {
    val categories: List<String> get() = catalog?.products.orEmpty().map { it.category }.distinct()
    val brands: List<String> get() = catalog?.products.orEmpty().filter { it.category == category }.map { it.brand }.distinct()
    val products: List<PpobProduct>
        get() = catalog?.products.orEmpty().filter {
            if (query.isNotBlank()) "${it.name} ${it.brand} ${it.category}".contains(query.trim(), ignoreCase = true)
            else it.category == category && (brand == null || it.brand == brand)
        }
    val sellingPrice: Long get() = selected?.let { inquiry?.bill ?: sellingPriceOf(it) } ?: 0

    /** Tagihan pascabayar dijual sesuai total resminya; keuntungannya dari komisi. */
    fun sellingPriceOf(product: PpobProduct): Long = if (product.isPostpaid) product.price else product.price + markup
}

/** Nomor HP dari kontak sering berisi spasi, strip, atau +62. */
internal fun cleanCustomerNo(raw: String): String {
    val number = raw.filterNot { it.isWhitespace() || it == '-' }
    return if (number.startsWith("+62")) "0" + number.drop(3) else number
}

class PpobViewModel(
    private val ppobRepository: PpobRepository,
    paymentMethodRepository: PaymentMethodRepository,
    customerRepository: CustomerRepository,
    private val prefs: SharedPreferences
) : ViewModel() {

    private val _uiState = MutableStateFlow(PpobUiState(markup = prefs.getLong(MARKUP, 2_000)))
    val uiState: StateFlow<PpobUiState> = _uiState.asStateFlow()

    init {
        refresh()
        viewModelScope.launch(Dispatchers.IO) {
            combine(paymentMethodRepository.allPaymentMethods, customerRepository.allCustomers, ::Pair)
                .collect { (methods, customers) -> _uiState.update { it.copy(paymentMethods = methods, customers = customers) } }
        }
        viewModelScope.launch(Dispatchers.IO) {
            while (true) {
                val pending = try {
                    ppobRepository.syncPending()
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Exception) {
                    0
                }
                _uiState.value.result?.takeIf { it.status == "pending" }?.let { shown ->
                    val latest = ppobRepository.find(shown.id)
                    _uiState.update { if (it.result?.id == shown.id) it.copy(result = latest) else it }
                }
                delay(if (pending > 0) 5_000 else 30_000)
            }
        }
    }

    fun refresh() = run(loading = true) {
        val catalog = ppobRepository.catalog()
        _uiState.update { state ->
            val category = state.category.takeIf { c -> catalog.products.any { it.category == c } }
                ?: catalog.products.firstOrNull()?.category
            state.copy(catalog = catalog, category = category, brand = state.brand.takeIf { category == state.category })
        }
    }

    fun setCategory(value: String) = _uiState.update { it.copy(category = value, brand = null, query = "") }
    fun setBrand(value: String?) = _uiState.update { it.copy(brand = value) }
    fun setQuery(value: String) = _uiState.update { it.copy(query = value) }
    fun setCustomerNo(value: String) = _uiState.update { it.copy(customerNo = value) }
    fun setPaidAmount(value: String) = _uiState.update { it.copy(paidAmount = value) }
    fun setPaymentMethod(value: PaymentMethodEntity?) = _uiState.update { it.copy(paymentMethod = value) }
    fun setCustomer(value: CustomerEntity?) = _uiState.update { it.copy(customer = value) }
    fun dismissPayment() = _uiState.update { it.copy(selected = null, inquiry = null, customer = null, paymentMethod = null) }
    fun dismissMessage() = _uiState.update { it.copy(error = null, result = null) }

    fun setMarkup(value: Long) {
        prefs.edit().putLong(MARKUP, value).apply()
        _uiState.update { it.copy(markup = value) }
    }

    /** Prabayar langsung ke pembayaran; pascabayar cek tagihan dulu. */
    fun select(product: PpobProduct) {
        val number = cleanCustomerNo(_uiState.value.customerNo)
        if (number.length < 3) {
            _uiState.update { it.copy(error = "Isi nomor tujuan dulu.") }
            return
        }
        _uiState.update { it.copy(customerNo = number) }
        if (!product.isPostpaid) {
            show(product, null)
            return
        }
        run { show(product, ppobRepository.inquire(product, number)) }
    }

    private fun show(product: PpobProduct, inquiry: PpobTransaction?) =
        _uiState.update { it.copy(selected = product, inquiry = inquiry).let { s -> s.copy(paidAmount = s.sellingPrice.toString()) } }

    fun buy(paid: Double, method: PaymentMethodEntity?, customer: CustomerEntity?) {
        val state = _uiState.value
        val product = state.selected ?: return
        val inquiry = state.inquiry
        val number = inquiry?.customerNo ?: state.customerNo
        val price = state.sellingPrice.toDouble()
        val cost = (inquiry?.price ?: product.price).toDouble()
        val now = DateUtils.nowDateTime()
        val label = if (state.catalog?.testing == true) "[UJI] ${product.name}" else product.name
        val history = PhoneHistoryEntity(
            category = product.category,
            phoneNumber = number,
            customerName = customer?.name,
            provider = product.brand,
            receiverName = inquiry?.customerName?.ifBlank { null },
            amount = price,
            costPrice = cost,
            sellingPrice = price,
            profit = price - cost,
            notes = "TRX Digital: $label",
            paid = paid,
            createdAt = now
        )
        val receivable = if (method?.name?.contains("Hutang", ignoreCase = true) == true) {
            ReceivableEntity(
                customerId = customer?.id,
                amount = price,
                paidAmount = paid,
                status = if (paid >= price) "paid" else "pending",
                createdAt = now,
                notes = "Hutang dari PPOB $label ke $number"
            )
        } else null

        run {
            dismissPayment()
            val result = ppobRepository.buy(product, inquiry, history, receivable)
            _uiState.update { it.copy(result = result, customerNo = if (result.status == "failed") it.customerNo else "") }
            // Saldo berubah; gagal memuatnya tidak boleh menutupi hasil transaksi.
            runCatching { ppobRepository.catalog() }.onSuccess { catalog -> _uiState.update { it.copy(catalog = catalog) } }
        }
    }

    private fun run(loading: Boolean = false, block: suspend () -> Unit) {
        // Satu aksi pada satu waktu, supaya ketukan ganda tidak membeli dua kali.
        if (_uiState.value.isProcessing || _uiState.value.isLoading) return
        _uiState.update { it.copy(isLoading = loading, isProcessing = !loading, error = null) }
        viewModelScope.launch(Dispatchers.IO) {
            try {
                block()
            } catch (e: CancellationException) {
                throw e
            } catch (e: IOException) {
                _uiState.update { it.copy(error = "Tidak bisa terhubung ke server. Periksa koneksi internet.") }
            } catch (e: Exception) {
                _uiState.update { it.copy(error = e.message ?: "Terjadi kesalahan.") }
            } finally {
                _uiState.update { it.copy(isLoading = false, isProcessing = false) }
            }
        }
    }

    private companion object {
        const val MARKUP = "markup"
    }
}
