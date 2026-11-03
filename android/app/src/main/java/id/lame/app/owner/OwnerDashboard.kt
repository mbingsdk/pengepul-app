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
    LameCard(Modifier.fillMaxWidth()) {
        Text("Ringkasan usaha", style = LameTypography.label, color = LameColors.textSecondary)
        if (LocalDensity.current.fontScale < 1.4f) Row(horizontalArrangement = Arrangement.spacedBy(LameSpacing.medium)) {
            LameValue("Pembelian final", amount("purchases", "final_rupiah", true), Modifier.weight(1f))
            LameValue("Penjualan final", amount("sales", "final_rupiah", true), Modifier.weight(1f))
        } else {
            LameValue("Pembelian final", amount("purchases", "final_rupiah", true))
            LameValue("Penjualan final", amount("sales", "final_rupiah", true))
        }
        Text("Total catatan final dalam ringkasan server · bukan arus kas", style = LameTypography.caption, color = LameColors.textSecondary)
    }
    FlowRow(horizontalArrangement = Arrangement.spacedBy(LameSpacing.medium), maxItemsInEachRow = 2) {
        LameActionRow("Utang", { open("supplier_finance", null) }, Modifier.weight(1f), icon = LameIcons.wallet,
            enabled = overview.sections.getValue("supplier_finance").status == "AVAILABLE")
        LameActionRow("Piutang", { open("customer_receivables", null) }, Modifier.weight(1f), icon = LameIcons.receipt,
            enabled = overview.sections.getValue("customer_receivables").status == "AVAILABLE")
        LameActionRow("Transaksi", { navigate("transactions") }, Modifier.weight(1f), icon = LameIcons.receipt)
        LameActionRow("Stok", { navigate("stock") }, Modifier.weight(1f), icon = LameIcons.stock)
    }
    LameFact("Utang pemasok", amount("supplier_finance", "payable_rupiah"))
    LameFact("Kasbon tersedia", amount("supplier_finance", "advance_rupiah"))
    LameFact("Piutang pelanggan", amount("customer_receivables", "rupiah"))
    val stock = overview.sections.getValue("inventory")
    LameFact("Stok terakhir diketahui", when (stock.status) {
        "INACTIVE" -> "Belum aktif"
        "ACCESS_REQUIRED" -> "Akses diperlukan"
        else -> ownerSnapshotTotal(stock, "grams")?.let(::inventoryKg) ?: "Belum diketahui"
    })
}
