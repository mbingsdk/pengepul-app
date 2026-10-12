package id.lame.app.ui

import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.material3.Text
import id.lame.app.core.AppContainer
import id.lame.app.purchase.ui.PurchaseApp
import id.lame.app.weighing.ui.FieldApp

@Composable
fun LameApp(container: AppContainer) {
    var mode by rememberSaveable { mutableStateOf<String?>(null) }
    LaunchedEffect(Unit) {
        if (mode == null) mode = if (container.database.purchaseDao().contexts().isEmpty()) "field" else "purchase"
    }
    when (mode) {
        "purchase" -> PurchaseApp(container) { mode = "field" }
        "field" -> FieldApp(container) { mode = "purchase" }
        else -> Text("Menyiapkan data di HP…")
    }
}
