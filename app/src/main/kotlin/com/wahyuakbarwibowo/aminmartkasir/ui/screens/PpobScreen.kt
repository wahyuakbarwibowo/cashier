package com.wahyuakbarwibowo.aminmartkasir.ui.screens

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.*
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModelProvider.Factory
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.DigitalProductEntity
import com.wahyuakbarwibowo.aminmartkasir.data.local.entity.PhoneHistoryEntity
import com.wahyuakbarwibowo.aminmartkasir.ui.viewmodel.PpobViewModel
import com.wahyuakbarwibowo.aminmartkasir.utils.CurrencyUtils.formatCurrency
import com.wahyuakbarwibowo.aminmartkasir.utils.RupiahVisualTransformation

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PpobScreen(
    onNavigateBack: () -> Unit,
    onNavigateToHistory: () -> Unit,
    viewModelFactory: Factory,
    viewModel: PpobViewModel
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    var editMarkup by remember { mutableStateOf(false) }
    var printing by remember { mutableStateOf<PhoneHistoryEntity?>(null) }

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text("PPOB Online") },
                navigationIcon = {
                    IconButton(onClick = onNavigateBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Kembali") }
                },
                actions = {
                    IconButton(onClick = onNavigateToHistory) { Icon(Icons.Default.History, contentDescription = "Riwayat") }
                }
            )
        }
    ) { padding ->
        PullToRefreshBox(
            isRefreshing = state.isLoading,
            onRefresh = { viewModel.refresh() },
            modifier = Modifier.fillMaxSize().padding(padding)
        ) {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                val catalog = state.catalog
                if (catalog?.testing == true) {
                    item {
                        Surface(color = MaterialTheme.colorScheme.errorContainer, shape = MaterialTheme.shapes.medium) {
                            Text(
                                "MODE UJI: pulsa dan token tidak benar-benar terkirim.",
                                modifier = Modifier.fillMaxWidth().padding(12.dp),
                                fontWeight = FontWeight.Bold
                            )
                        }
                    }
                }
                item {
                    Card(Modifier.fillMaxWidth()) {
                        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                            Text("Saldo PPOB toko", style = MaterialTheme.typography.labelMedium)
                            Text(
                                catalog?.let { formatCurrency(it.balance.toDouble()) } ?: "–",
                                style = MaterialTheme.typography.headlineSmall,
                                fontWeight = FontWeight.Bold
                            )
                            OutlinedTextField(
                                value = state.customerNo,
                                onValueChange = viewModel::setCustomerNo,
                                label = { Text("Nomor HP / ID pelanggan") },
                                singleLine = true,
                                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Text, autoCorrectEnabled = false),
                                textStyle = MaterialTheme.typography.titleLarge,
                                modifier = Modifier.fillMaxWidth()
                            )
                            TextButton(onClick = { editMarkup = true }, contentPadding = PaddingValues(0.dp)) {
                                Text("Keuntungan prabayar: ${formatCurrency(state.markup.toDouble())} per transaksi (ubah)")
                            }
                        }
                    }
                }
                item {
                    OutlinedTextField(
                        value = state.query,
                        onValueChange = viewModel::setQuery,
                        placeholder = { Text("Cari produk") },
                        leadingIcon = { Icon(Icons.Default.Search, contentDescription = null) },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
                if (state.query.isBlank()) {
                    item { Chips(state.categories, state.category) { viewModel.setCategory(it) } }
                    if (state.brands.size > 1) {
                        item { Chips(state.brands, state.brand) { viewModel.setBrand(it.takeIf { b -> b != state.brand }) } }
                    }
                }
                if (catalog != null && state.products.isEmpty()) {
                    item { Text("Belum ada produk di sini.", color = MaterialTheme.colorScheme.onSurfaceVariant) }
                }
                items(state.products, key = { it.sku }) { product ->
                    Card(Modifier.fillMaxWidth().clickable { viewModel.select(product) }) {
                        Row(Modifier.padding(16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            Column(Modifier.weight(1f)) {
                                Text(product.name, fontWeight = FontWeight.SemiBold)
                                if (product.description.isNotBlank() && product.description != "-") {
                                    Text(
                                        product.description,
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        maxLines = 2,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                            if (product.isPostpaid) {
                                Text("Cek tagihan", color = MaterialTheme.colorScheme.primary)
                            } else {
                                Column {
                                    Text(formatCurrency(state.sellingPriceOf(product).toDouble()), fontWeight = FontWeight.Bold)
                                    Text("Modal ${formatCurrency(product.price.toDouble())}", style = MaterialTheme.typography.bodySmall)
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    state.selected?.let { product ->
        val inquiry = state.inquiry
        val target = "Tujuan: ${inquiry?.customerNo ?: state.customerNo}"
        DigitalPaymentDialog(
            // Hanya untuk ditampilkan di dialog; tidak disimpan ke daftar produk manual.
            product = DigitalProductEntity(
                category = product.category,
                provider = if (inquiry == null) target else "$target\n${inquiry.customerName}",
                name = product.name,
                sellingPrice = state.sellingPrice.toDouble()
            ),
            paidAmount = state.paidAmount,
            paymentMethods = state.paymentMethods,
            customers = state.customers,
            selectedCustomer = state.customer,
            selectedPaymentMethod = state.paymentMethod,
            onPaidAmountChange = viewModel::setPaidAmount,
            onSelectCustomer = viewModel::setCustomer,
            onSelectPaymentMethod = viewModel::setPaymentMethod,
            onDismiss = viewModel::dismissPayment,
            onConfirm = { _, paid, method, customer -> viewModel.buy(paid, method, customer) }
        )
    }

    if (state.isProcessing) {
        AlertDialog(onDismissRequest = {}, confirmButton = {}, title = { Text("Memproses…") }, text = { CircularProgressIndicator() })
    }

    state.result?.takeIf { printing == null }?.let { result ->
        val note = result.notes?.substringAfter("\nNOTE: ", "").orEmpty()
        AlertDialog(
            onDismissRequest = viewModel::dismissMessage,
            title = {
                Text(
                    when (result.status) {
                        "success" -> "Transaksi berhasil"
                        "failed" -> "Transaksi gagal"
                        else -> "Sedang diproses"
                    }
                )
            },
            text = {
                Text(
                    when (result.status) {
                        "success" -> listOf("Tujuan: ${result.phoneNumber}", note).filter { it.isNotBlank() }.joinToString("\nSN / Token: ")
                        "failed" -> listOf(note, "Saldo toko dikembalikan. Kembalikan juga uang pelanggan.")
                            .filter { it.isNotBlank() }.joinToString("\n\n")
                        else -> "Jangan ulangi transaksi ini. Statusnya diperbarui otomatis dan bisa dilihat di Riwayat Digital."
                    }
                )
            },
            confirmButton = {
                if (result.status == "success") Button(onClick = { printing = result }) { Text("Cetak struk") }
            },
            dismissButton = { TextButton(onClick = viewModel::dismissMessage) { Text("Tutup") } }
        )
    }

    printing?.let { transaction ->
        BluetoothPrinterDialog(
            onDismiss = { printing = null; viewModel.dismissMessage() },
            onDeviceConnected = {},
            digitalTransaction = transaction,
            viewModelFactory = viewModelFactory
        )
    }

    state.error?.let { message ->
        AlertDialog(
            onDismissRequest = viewModel::dismissMessage,
            title = { Text("Gagal") },
            text = { Text(message) },
            confirmButton = { Button(onClick = viewModel::dismissMessage) { Text("Tutup") } }
        )
    }

    if (editMarkup) {
        var value by remember { mutableStateOf(state.markup.toString()) }
        AlertDialog(
            onDismissRequest = { editMarkup = false },
            title = { Text("Keuntungan per transaksi") },
            text = {
                OutlinedTextField(
                    value = value,
                    onValueChange = { if (it.length <= 7 && it.all(Char::isDigit)) value = it },
                    prefix = { Text("Rp ") },
                    singleLine = true,
                    visualTransformation = RupiahVisualTransformation(),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number)
                )
            },
            confirmButton = {
                Button(onClick = { viewModel.setMarkup(value.toLongOrNull() ?: 0); editMarkup = false }) { Text("Simpan") }
            },
            dismissButton = { TextButton(onClick = { editMarkup = false }) { Text("Batal") } }
        )
    }
}

@Composable
private fun Chips(options: List<String>, selected: String?, onSelect: (String) -> Unit) {
    LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        items(options) { option ->
            FilterChip(selected = option == selected, onClick = { onSelect(option) }, label = { Text(option) })
        }
    }
}
