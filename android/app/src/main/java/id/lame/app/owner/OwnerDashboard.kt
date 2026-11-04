package id.lame.app.owner

import androidx.compose.foundation.layout.*
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import id.lame.app.inventory.inventoryKg
import id.lame.app.ui.designsystem.*

/** One complete authorized snapshot, never a cash balance or a daily total. */
internal fun ownerSnapshotTotal(section: OwnerSection, field: String, finalizedOnly: Boolean = false): Long? {
    if (section.status != "AVAILABLE" || section.rows == null) return null
    return try {
        section.rows.filter { !finalizedOnly || it.state == "FINALIZED" }.fold(0L) { total, row ->
            Math.addExact(total, row.numbers[field] ?: return null)
        }
    } catch (_: ArithmeticException) { null }
}

@Composable
internal fun OwnerDashboard(overview: OwnerOverview, navigate: (String) -> Unit, open: (String, OwnerRow?) -> Unit) {
    fun amount(key: String, field: String, finalized: Boolean = false): String {
        val section = overview.sections.getValue(key)
        return when (section.status) {
            "INACTIVE" -> "Belum aktif"
            "ACCESS_REQUIRED" -> "Akses diperlukan"
            else -> ownerSnapshotTotal(section, field, finalized)?.let(::money) ?: "Belum diketahui"
        }
    }
    LameSummaryPanel(Modifier.fillMaxWidth()) {
        Text("Pembelian final", style = LameTypography.label)
        Text(amount("purchases", "final_rupiah", true), style = LameTypography.amount)
        Text("Nilai final diterima · seluruh catatan ringkasan", style = LameTypography.caption)
        androidx.compose.material3.HorizontalDivider(color = LameColors.onBrand.copy(alpha = 0.25f))
        Text("Penjualan final", style = LameTypography.caption)
        Text(amount("sales", "final_rupiah", true), style = LameTypography.titleMedium)
        Text("Bukan saldo kas atau total harian", style = LameTypography.caption)
    }
    FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(LameSpacing.small),
        verticalArrangement = Arrangement.spacedBy(LameSpacing.compact),
        maxItemsInEachRow = if (LocalDensity.current.fontScale >= 1.4f) 2 else 4) {
        LameQuickAction("Timbang", LameIcons.weigh, { open("weighing", null) }, Modifier.weight(1f),
            overview.sections.getValue("weighing").status == "AVAILABLE")
        LameQuickAction("Transaksi", LameIcons.receipt, { navigate("transactions") }, Modifier.weight(1f))
        LameQuickAction("Saldo", LameIcons.wallet, { navigate("balances") }, Modifier.weight(1f))
        LameQuickAction("Lihat stok", LameIcons.stock, { navigate("stock") }, Modifier.weight(1f))
    }
    val balances: @Composable () -> Unit = {
        LameValue("Utang pemasok", amount("supplier_finance", "payable_rupiah"))
        LameFact("Kasbon tersedia", amount("supplier_finance", "advance_rupiah"))
    }
    // At large text size, preserve the complete signed amount instead of squeezing two columns.
    if (LocalDensity.current.fontScale >= 1.4f ||
        amount("supplier_finance", "payable_rupiah").length > 13 ||
        amount("customer_receivables", "rupiah").length > 13) {
        LameCard(Modifier.fillMaxWidth()) { balances() }
        LameCard(Modifier.fillMaxWidth()) { LameValue("Piutang pelanggan", amount("customer_receivables", "rupiah")) }
    } else Row(horizontalArrangement = Arrangement.spacedBy(LameSpacing.compact)) {
        LameCard(Modifier.weight(1f)) { balances() }
        LameCard(Modifier.weight(1f)) { LameValue("Piutang pelanggan", amount("customer_receivables", "rupiah")) }
    }
    val stock = overview.sections.getValue("inventory")
    LameFact("Stok terakhir diketahui", when (stock.status) {
        "INACTIVE" -> "Belum aktif"
        "ACCESS_REQUIRED" -> "Akses diperlukan"
        else -> ownerSnapshotTotal(stock, "grams")?.let(::inventoryKg) ?: "Belum diketahui"
    })
}
