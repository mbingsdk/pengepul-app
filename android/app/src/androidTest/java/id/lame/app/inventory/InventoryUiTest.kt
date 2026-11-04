package id.lame.app.inventory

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
import id.lame.app.finance.openFinanceDb
import id.lame.app.inventory.data.*
import id.lame.app.inventory.sync.*
import id.lame.app.inventory.ui.*
import id.lame.app.ui.designsystem.LameTheme
import id.lame.app.weighing.domain.newId
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test

class InventoryUiTest {
    @get:Rule val compose = createAndroidComposeRule<ComponentActivity>()
    private lateinit var model: InventoryViewModel
    private val context get() = ApplicationProvider.getApplicationContext<Context>()
    private fun fixture(role: String = "OWNER", scopes: Set<String> = inventoryScopes, active: Boolean = true,
        block: (AppDatabase, InventoryRepository, InventoryFixture) -> Unit) {
        val name = "inventory-ui-${newId()}.db"
        val db = openFinanceDb(context, name)
        val repo = InventoryRepository(db)
        val f = InventoryFixture()
        val store = ViewModelStore()
        try {
            f.cap = f.cap.copy(access = f.cap.access.copy(role = role, capabilities = scopes.toList()), cutoverState = if (active) "ACTIVE" else "DISABLED")
            if (role != "FIELD_WORKER") runBlocking { repo.refresh(f.b, f) }
            model = InventoryViewModel(repo, f) { repo.verify(f.b, f); f.b }
            store.put("inventory", model)
            compose.setContent {
                CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density, 1.6f)) {
                    LameTheme { InventoryScreen(model, offline = true, onExit = {}) }
                }
            }
            compose.waitUntil(10000) { model.state.value.ready }
            block(db, repo, f)
        } finally { compose.runOnUiThread { store.clear() }; db.close(); context.deleteDatabase(name) }
    }
    private fun settled() { compose.waitForIdle(); compose.waitUntil(15000) { !model.state.value.busy }; compose.waitForIdle() }
    private fun click(text: String) { compose.onNodeWithText(text).performScrollTo().assertIsDisplayed().assertIsEnabled().performClick(); settled() }
    private fun input(label: String, value: String) { compose.onNodeWithContentDescription(label).performScrollTo().performClick().performTextReplacement(value); settled() }

    @Test fun sortingLargeFontKeyboardOfflineDoubleTapAndRecovery() = fixture { db, repo, f ->
        compose.onNodeWithText("Stok terakhir diketahui").assertExists()
        click("Catat sortir"); click("Pilih Komoditas"); click("Wortel"); click("Pilih Grade sumber"); click("Campur")
        input("Berat masuk (kg)", "10")
        click("Tambah grade hasil"); click("Pilih Grade hasil 1")
        compose.onAllNodesWithText("Pilihan").onLast().performScrollTo().performClick(); settled()
        input("Hasil 1 (kg)", "9"); input("Susut proses (kg)", "1"); input("Alasan", "Sortir diperiksa")
        val draft = model.state.value.form!!
        assertEquals(f.commodity, draft.commodityId)
        assertEquals(f.source, draft.sourceGradeId)
        assertEquals("10", draft.inputKg)
        assertEquals("1", draft.lossKg)
        val selectedOutputs = inventoryJson.decodeFromString<List<InventoryDraftOutput>>(draft.outputs)
        assertEquals(f.output, selectedOutputs.single().gradeId)
        assertEquals("9", selectedOutputs.single().kilograms)
        click("Review catatan")
        assertEquals(model.state.value.error, "REVIEW", model.state.value.form?.stage)
        compose.onNodeWithText("Konfirmasi dan simpan").performScrollTo().assertIsDisplayed()
        compose.runOnUiThread { model.confirm(); model.confirm() }; settled()
        assertEquals(1, runBlocking { repo.dao.operations(f.b).size })
        compose.onNodeWithText("Menunggu pengiriman").assertExists()
        val id = model.state.value.form!!.operationId
        f.lose = true
        assertEquals(InventorySyncResult.Retry, runBlocking { InventorySync(db, f).flush() })
        compose.waitUntil(5000) { model.state.value.workspace!!.operations.single().outbox.state == "UNKNOWN" }
        compose.onNodeWithText("Menunggu kepastian server").assertExists()
        assertEquals(InventorySyncResult.Complete, runBlocking { InventorySync(db, f).flush() })
        compose.waitUntil(5000) { model.state.value.workspace!!.operations.single().receipt != null }
        compose.onNodeWithText("Diterima server").assertExists()
        assertEquals(id, model.state.value.workspace!!.operations.single().intent.operationId)
        assertEquals(10000L, runBlocking { repo.workspace(f.b).stocks.single().grams })
        assertEquals(1, f.receipts.size)
        click("Selesai melihat catatan")
        click("Wortel · Campur")
        compose.onNodeWithText("Riwayat perubahan stok").assertExists()
        click("Daftar stok")
    }
    @Test fun shrinkageConflictExpiryAndRevocation() = fixture { db, repo, f ->
        click("Catat susut"); click("Pilih Komoditas"); click("Wortel"); click("Pilih Grade sumber"); click("Campur")
        input("Berat hilang (kg)", "0,001"); input("Alasan", "Rusak")
        click("Review catatan"); click("Konfirmasi dan simpan")
        assertEquals(1L, runBlocking { repo.dao.operations(f.b).single().inputGrams })
        f.conflict = true; runBlocking { InventorySync(db, f).flush() }
        compose.waitUntil(5000) { model.state.value.workspace!!.operations.single().outbox.state == "CONFLICT" }
        compose.onNodeWithText("Perlu pemeriksaan").assertExists()
        runBlocking { val a = repo.dao.access(f.b)!!; repo.dao.saveAccess(a.copy(expiresAt = a.serverTime)) }
        compose.waitUntil(5000) { model.state.value.workspace == null }
        compose.onNodeWithText("Akses stok terpisah").assertExists()
        runBlocking { repo.verify(f.b, f) }
        compose.waitUntil(5000) { model.state.value.workspace != null }
        f.revoked = true; runBlocking { InventorySync(db, f).flush() }
        compose.waitUntil(5000) { model.state.value.workspace == null }
        assertEquals(1, runBlocking { repo.dao.operations(f.b).size })
    }
    @Test fun inactiveDisablesBothActions() = fixture(active = false) { _, _, _ ->
        compose.onNodeWithText("Catat sortir").performScrollTo().assertIsNotEnabled()
        compose.onNodeWithText("Catat susut").performScrollTo().assertIsNotEnabled()
        compose.onNodeWithText(inventoryProblem("INVENTORY_INACTIVE")).assertExists()
    }
    @Test fun fieldWorkerCannotEnroll() = fixture(role = "FIELD_WORKER") { db, _, _ ->
        input("Kredensial stok", "synthetic-field-token"); click("Hubungkan akses stok")
        assertNull(model.state.value.workspace)
        assertTrue(runBlocking { db.inventoryDao().contexts().isEmpty() })
        compose.onNodeWithText("Catat sortir").assertDoesNotExist()
    }
    @Test fun adminWriteOnlyCannotReadOldCacheOrSort() = fixture(role = "ADMIN", scopes = setOf("inventory.shrinkage")) { _, repo, f ->
        runBlocking {
            repo.dao.insertStock(InventoryStockRow(f.b, f.commodity, f.source, 987654))
            repo.dao.saveSnapshot(InventorySnapshot(f.b, "2026-10-15T00:00:00Z", 1))
        }
        compose.onNodeWithText("Stok terakhir diketahui").assertDoesNotExist()
        compose.onNodeWithText("Catat sortir").assertDoesNotExist()
        click("Catat susut"); click("Pilih Komoditas"); click("Wortel"); click("Pilih Grade sumber"); click("Campur")
        input("Berat hilang (kg)", "999"); input("Alasan", "Server memeriksa")
        click("Review catatan")
        // Hidden cache cannot disclose availability through validation errors either.
        compose.onNodeWithText("Konfirmasi dan simpan").performScrollTo().assertIsEnabled()
        assertTrue(model.state.value.workspace!!.stocks.isEmpty())
    }
}
