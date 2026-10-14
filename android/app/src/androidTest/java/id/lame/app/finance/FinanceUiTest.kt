package id.lame.app.finance

import android.content.Context
import androidx.activity.ComponentActivity
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.unit.Density
import androidx.lifecycle.ViewModelStore
import androidx.test.core.app.ApplicationProvider
import id.lame.app.core.local.AppDatabase
import id.lame.app.finance.data.*
import id.lame.app.finance.sync.*
import id.lame.app.finance.ui.*
import id.lame.app.ui.designsystem.LameTheme
import id.lame.app.weighing.domain.newId
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test

class FinanceUiTest {
    @get:Rule val compose = createAndroidComposeRule<ComponentActivity>()
    private lateinit var model: FinanceViewModel
    private val context get() = ApplicationProvider.getApplicationContext<Context>()
    private fun fixture(role: String = "OWNER", scopes: Set<String> = financeScopes, active: Boolean = true,
        large: Boolean = false, block: (AppDatabase, FinanceRepository, FinanceFixture) -> Unit) {
        val name = "finance-ui-${newId()}.db"; val db = openFinanceDb(context, name); val f = FinanceFixture(); val store = ViewModelStore()
        val repo = FinanceRepository(db)
        try {
            f.cap = f.cap.copy(access = f.cap.access.copy(role = role, capabilities = scopes.toList()), cutoverState = if (active) "ACTIVE" else "DISABLED")
            if (role != "FIELD_WORKER") runBlocking {
                repo.refreshSuppliers(f.b, f)
                if (active && "finance.read" in scopes) repo.refresh(f.b, f.supplier, f)
            }
            model = FinanceViewModel(repo, f) { repo.verify(f.b, f); f.b }; store.put("finance", model)
            compose.setContent {
                val current = LocalDensity.current
                CompositionLocalProvider(LocalDensity provides Density(current.density, if (large) 1.6f else current.fontScale)) {
                    LameTheme { FinanceScreen(model, offline = true, onExit = {}) }
                }
            }
            compose.waitUntil(10000) { model.state.value.ready }
            block(db, repo, f)
        } finally { compose.runOnUiThread { store.clear() }; db.close(); context.deleteDatabase(name) }
    }
    private fun click(text: String) {
        compose.onNodeWithText(text).performScrollTo().assertIsDisplayed().assertIsEnabled().performClick()
        settled()
    }
    private fun input(label: String, value: String) { compose.onNodeWithContentDescription(label).performScrollTo().performClick().performTextReplacement(value); settled() }
    private fun settled() { compose.waitForIdle(); compose.waitUntil(15000) { !model.state.value.busy }; compose.waitForIdle() }
    private fun fill(amount: String, reason: String = "Tunai sudah diserahkan") { input("Nominal Rupiah", amount); input("Alasan pencatatan", reason); click("Review catatan") }

    @Test fun partialPaymentOfflineDoubleTapReceiptAndStalePosition() = fixture { db, repo, f ->
        click("Pak Amir"); compose.onNodeWithText("Saldo terakhir diketahui").assertExists()
        click("Catat pembayaran"); fill("200")
        compose.runOnUiThread { model.confirm(false); model.confirm(false) }; settled()
        val id = model.state.value.form!!.operationId
        assertEquals(1, runBlocking { db.financeDao().operations(f.b).size })
        compose.onNodeWithText("Menunggu pengiriman").assertExists()
        assertEquals(1000L, runBlocking { repo.position(f.b, f.supplier)!!.payable })
        f.lose = true
        assertEquals(FinanceSyncResult.Retry, runBlocking { FinanceSync(db, f).flush() })
        compose.waitUntil(5000) { model.state.value.workspace!!.operations.single().outbox.state == "UNKNOWN" }
        compose.onNodeWithText("Menunggu kepastian server").assertExists()
        assertEquals(FinanceSyncResult.Complete, runBlocking { FinanceSync(db, f).flush() })
        compose.waitUntil(5000) { model.state.value.workspace!!.operations.single().receipt != null }
        compose.onNodeWithText("Diterima server").assertExists()
        assertEquals(id, model.state.value.workspace!!.operations.single().intent.operationId)
        assertEquals(1, f.receipts.size)
        assertEquals(1000L, runBlocking { repo.position(f.b, f.supplier)!!.payable })
    }
    @Test fun advanceApplicationAndExplicitCreditAtLargeFont() = fixture(large = true) { db, repo, f ->
        click("Pak Amir"); click("Catat kasbon"); fill("100", "Kasbon tunai")
        click("Konfirmasi dan simpan"); click("Selesai melihat catatan")
        runBlocking { FinanceSync(db, f).flush(); repo.refresh(f.b, f.supplier, f) }
        click("Gunakan kasbon")
        val label = "Posisi awal ${f.supplier.takeLast(8)} · Rp 500"
        click(label); fill("300", "Pakai kasbon lama"); click("Konfirmasi dan simpan"); click("Selesai melihat catatan")
        runBlocking { FinanceSync(db, f).flush(); repo.refresh(f.b, f.supplier, f) }
        click("Catat pembayaran"); fill("800")
        compose.onNodeWithText("Periksa sebelum menyimpan").performScrollTo()
        val screenshot = androidx.test.platform.app.InstrumentationRegistry.getInstrumentation().uiAutomation.takeScreenshot()
        java.io.File(context.filesDir, "finance-review-large.png").outputStream().use { screenshot.compress(android.graphics.Bitmap.CompressFormat.PNG, 100, it) }
        screenshot.recycle()
        compose.onNodeWithText("Konfirmasi dan simpan").performScrollTo().assertIsNotEnabled()
        click("Saya memahami dan menyetujui potensi kelebihan pembayaran")
        click("Konfirmasi dan simpan")
        runBlocking { FinanceSync(db, f).flush(); repo.refresh(f.b, f.supplier, f) }
        click("Selesai melihat catatan")
        compose.waitUntil(5000) { model.state.value.workspace?.detail?.position?.payable == -100L }
        compose.onNodeWithText("Rp -100").assertExists()
        assertEquals(3, runBlocking { db.financeDao().operations(f.b).size })
    }
    @Test fun inactiveDisablesFinancialActions() = fixture(active = false) { _, _, _ ->
        click("Pak Amir")
        compose.onNodeWithText("Catat pembayaran").performScrollTo().assertIsNotEnabled()
        compose.onNodeWithText("Catat kasbon").assertIsNotEnabled()
        compose.onNodeWithText(financeProblem("FINANCE_INACTIVE")).assertExists()
    }
    @Test fun fieldWorkerCannotEnrollOrRead() = fixture(role = "FIELD_WORKER") { db, _, _ ->
        compose.onNodeWithText("Akses keuangan terpisah").assertExists()
        input("Kredensial keuangan", "synthetic-field-token"); click("Hubungkan akses keuangan")
        assertNull(model.state.value.workspace)
        assertTrue(runBlocking { db.financeDao().contexts().isEmpty() })
        compose.onNodeWithText("Catat pembayaran").assertDoesNotExist()
    }
    @Test fun adminWriteOnlyDoesNotExposeCachedBalancesOrHistory() = fixture(role = "ADMIN", scopes = setOf("payment.record")) { db, _, f ->
        // Cached read data can predate a grant restriction; presentation must filter it.
        runBlocking { db.financeDao().savePosition(FinancePositionCache(f.b, f.supplier, 987654, 0, 987654, 1)) }
        click("Pak Amir")
        compose.onNodeWithText("Rp 987.654").assertDoesNotExist()
        compose.onNodeWithText("Riwayat keuangan").assertDoesNotExist()
        compose.onNodeWithText("Gunakan kasbon").assertDoesNotExist()
        click("Catat pembayaran"); fill("100")
        compose.onNodeWithText("Konfirmasi dan simpan").performScrollTo().assertIsNotEnabled()
        assertTrue(model.state.value.workspace!!.positions.isEmpty())
    }
    @Test fun conflictAndRevokedAccessRetainOperations() = fixture { db, _, f ->
        click("Pak Amir"); click("Catat pembayaran"); fill("100"); click("Konfirmasi dan simpan")
        f.reject = true; runBlocking { FinanceSync(db, f).flush() }
        compose.waitUntil(5000) { model.state.value.workspace!!.operations.single().outbox.state == "CONFLICT" }
        compose.onNodeWithText("Perlu pemeriksaan").assertExists()
        runBlocking { val a = db.financeDao().access(f.b)!!; db.financeDao().saveAccess(a.copy(expiresAt = a.serverTime)) }
        compose.waitUntil(5000) { model.state.value.workspace == null }
        compose.onNodeWithText("Akses keuangan terpisah").assertExists()
        runBlocking { FinanceRepository(db).verify(f.b, f) }
        compose.waitUntil(5000) { model.state.value.workspace != null }
        f.revoked = true; runBlocking { FinanceSync(db, f).flush() }
        compose.waitUntil(5000) { model.state.value.workspace == null }
        compose.onNodeWithText("Akses keuangan terpisah").assertExists()
        assertEquals(1, runBlocking { db.financeDao().operations(f.b).size })
    }
}
