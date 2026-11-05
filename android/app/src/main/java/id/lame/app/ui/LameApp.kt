package id.lame.app.ui

import kotlinx.coroutines.launch
import id.lame.app.auth.prepareAccountAccess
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
    var accountBusiness by rememberSaveable { mutableStateOf<String?>(null) }
    var accountActor by rememberSaveable { mutableStateOf<String?>(null) }
    LaunchedEffect(Unit) {
        if (mode == null) mode = if(container.ownerRepository.identities().isNotEmpty()) "owner"
            else if(container.database.weighingDao().workspace()!=null) "field" else "auth"
    }
    when (mode) {
        "auth" -> id.lame.app.auth.AuthApp(container, onLegacy = { scope.launch { accountBusiness=null;accountActor=null;mode=ownerStartMode(container.ownerRepository.identities().isNotEmpty()) } }) { member,account ->
            container.prepareAccountAccess(member,account)
            val identities=container.ownerRepository.identities()
            val workspace=container.database.weighingDao().workspace()
            accountBusiness=member.businessId
            accountActor=account
            mode=when {
                member.role in setOf("OWNER","ADMIN") && identities.any { it.business==member.businessId && it.actor==account } -> "owner"
                workspace?.businessId==member.businessId && workspace.userId==account -> "field"
                else -> throw id.lame.app.auth.AuthFault("MODULE_ACCESS_REQUIRED")
            }
        }
        "owner" -> OwnerApp(container,onAccount={mode="auth"},boundIdentity=accountBusiness?.let { id.lame.app.owner.OwnerIdentity(it,accountActor.orEmpty()) })
        "sales" -> SalesApp(container) { mode = "purchase" }
        "inventory" -> InventoryApp(container) { mode = "purchase" }
        "finance" -> FinanceApp(container) { mode = "purchase" }
        "purchase" -> PurchaseApp(container, onSales = { mode = "sales" }, onFinance = { mode = "finance" }, onInventory = { mode = "inventory" }) { mode = "field" }
        "field" -> FieldApp(container,onAccount={mode="auth"}) { scope.launch { mode = if (container.ownerRepository.identities().isNotEmpty()) "owner" else "purchase" } }
        else -> Text("Menyiapkan data di HP…")
    }
}

fun ownerStartMode(hasEligibleGrant: Boolean) = if (hasEligibleGrant) "owner" else "field"
