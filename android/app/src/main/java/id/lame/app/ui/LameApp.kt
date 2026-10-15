package id.lame.app.ui

import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.material3.Text
import id.lame.app.core.AppContainer
import id.lame.app.purchase.ui.PurchaseApp
import id.lame.app.finance.ui.FinanceApp
import id.lame.app.inventory.ui.InventoryApp
import id.lame.app.weighing.ui.FieldApp

@Composable
fun LameApp(container: AppContainer) {
    var mode by rememberSaveable { mutableStateOf<String?>(null) }
    LaunchedEffect(Unit) {
        if (mode == null) mode = when {
            container.inventoryRepository.businesses().isNotEmpty() -> "inventory"
            container.financeRepository.businesses().isNotEmpty() -> "finance"
            container.database.purchaseDao().contexts().isNotEmpty() -> "purchase"
            else -> "field"
        }
    }
    when (mode) {
        "inventory" -> InventoryApp(container) { mode = "purchase" }
        "finance" -> FinanceApp(container) { mode = "purchase" }
        "purchase" -> PurchaseApp(container, onFinance = { mode = "finance" }, onInventory = { mode = "inventory" }) { mode = "field" }
        "field" -> FieldApp(container) { mode = "purchase" }
        else -> Text("Menyiapkan data di HP…")
    }
}
