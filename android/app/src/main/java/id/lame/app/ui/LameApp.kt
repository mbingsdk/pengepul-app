package id.lame.app.ui

import kotlinx.coroutines.launch
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.material3.Text
import id.lame.app.owner.OwnerApp
import id.lame.app.core.AppContainer
import id.lame.app.purchase.ui.PurchaseApp
import id.lame.app.finance.ui.FinanceApp
import id.lame.app.inventory.ui.InventoryApp
import id.lame.app.sales.ui.SalesApp
import id.lame.app.weighing.ui.FieldApp

@Composable
fun LameApp(container: AppContainer) {
    val scope = rememberCoroutineScope()
    var mode by rememberSaveable { mutableStateOf<String?>(null) }
    LaunchedEffect(Unit) {
        if (mode == null) mode = ownerStartMode(container.ownerRepository.identities().isNotEmpty())
    }
    when (mode) {
        "owner" -> OwnerApp(container)
        "sales" -> SalesApp(container) { mode = "purchase" }
        "inventory" -> InventoryApp(container) { mode = "purchase" }
        "finance" -> FinanceApp(container) { mode = "purchase" }
        "purchase" -> PurchaseApp(container, onSales = { mode = "sales" }, onFinance = { mode = "finance" }, onInventory = { mode = "inventory" }) { mode = "field" }
        "field" -> FieldApp(container) { scope.launch { mode = if (container.ownerRepository.identities().isNotEmpty()) "owner" else "purchase" } }
        else -> Text("Menyiapkan data di HP…")
    }
}

fun ownerStartMode(hasEligibleGrant: Boolean) = if (hasEligibleGrant) "owner" else "field"
