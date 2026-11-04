package id.lame.app.owner

import android.content.Context
import android.graphics.Bitmap
import android.os.Build
import androidx.activity.compose.setContent
import androidx.activity.ComponentActivity
import androidx.activity.enableEdgeToEdge
import androidx.activity.SystemBarStyle
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.lifecycle.ViewModelStore
import androidx.test.core.app.ApplicationProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.finance.*
import id.lame.app.finance.data.*
import id.lame.app.finance.ui.*
import id.lame.app.inventory.*
import id.lame.app.inventory.data.*
import id.lame.app.inventory.ui.*
import id.lame.app.sales.*
import id.lame.app.sales.data.*
import id.lame.app.sales.ui.*
import id.lame.app.ui.designsystem.*
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import java.io.File
import java.util.UUID
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

/** Real device screenshots of native Compose, with explicitly controlled test data only. */
private fun lameWindowFocused(): Boolean {
    var focused = false
    InstrumentationRegistry.getInstrumentation().runOnMainSync {
        focused = if (Build.VERSION.SDK_INT >= 29) android.view.inspector.WindowInspector.getGlobalWindowViews()
            .any { it.isShown && it.hasWindowFocus() }
        else androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry.getInstance()
            .getActivitiesInStage(androidx.test.runner.lifecycle.Stage.RESUMED).any { it.hasWindowFocus() }
    }
    return focused
}

internal fun captureA2(name: String) {
    if (InstrumentationRegistry.getArguments().getString("a2.capture") != "true") return
    val instrumentation = InstrumentationRegistry.getInstrumentation()
    // Semantics can settle before SurfaceFlinger presents the first native frame.
    val frames = CountDownLatch(1)
    instrumentation.runOnMainSync {
        android.view.Choreographer.getInstance().postFrameCallback {
            android.view.Choreographer.getInstance().postFrameCallback { frames.countDown() }
        }
    }
    check(frames.await(5, TimeUnit.SECONDS)) { "Frames did not settle before screenshot" }
    instrumentation.uiAutomation.waitForIdle(300, 3000)
    val directory = File(instrumentation.targetContext.filesDir, "a2-evidence").apply { mkdirs() }
    repeat(8) {
        check(lameWindowFocused()) { "Lame must remain in the foreground for a screenshot" }
        val bitmap = checkNotNull(instrumentation.uiAutomation.takeScreenshot())
        val background = bitmap.getPixel(bitmap.width / 2, bitmap.height / 2)
        var varied = 0
        for (x in 5..95) for (y in 10..85) {
            val pixel = bitmap.getPixel(bitmap.width * x / 100, bitmap.height * y / 100)
            if (kotlin.math.abs(android.graphics.Color.red(pixel) - android.graphics.Color.red(background)) +
                kotlin.math.abs(android.graphics.Color.green(pixel) - android.graphics.Color.green(background)) +
                kotlin.math.abs(android.graphics.Color.blue(pixel) - android.graphics.Color.blue(background)) > 60) varied++
        }
        if (varied > 15) {
            File(directory, "$name.png").outputStream().use { check(bitmap.compress(Bitmap.CompressFormat.PNG, 100, it)) }
            bitmap.recycle()
            return
        }
        bitmap.recycle()
        instrumentation.uiAutomation.waitForIdle(500, 3000)
    }
    error("System screenshot remained blank: $name")
}

class OwnerRedesignTest {
    @get:Rule val compose = createAndroidComposeRule<ComponentActivity>()
    private val context get() = ApplicationProvider.getApplicationContext<Context>()
    private fun emulatorOnly() {
        assumeTrue("Synthetic UI fixtures are emulator-only", Build.HARDWARE in setOf("ranchu", "goldfish"))
        // Match MainActivity's edge-to-edge host without constructing its production app graph.
        compose.runOnUiThread { compose.activity.enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.light(android.graphics.Color.TRANSPARENT, context.getColor(id.lame.app.R.color.lame_canvas)),
            navigationBarStyle = SystemBarStyle.light(android.graphics.Color.TRANSPARENT, context.getColor(id.lame.app.R.color.lame_text_primary)),
        ) }
    }
    private fun scroll(text: String) {
        if (compose.onAllNodes(hasScrollToNodeAction()).fetchSemanticsNodes().isNotEmpty())
            compose.onNode(hasScrollToNodeAction()).performScrollToNode(hasText(text))
        else compose.onNodeWithText(text).performScrollTo()
    }
    private fun click(text: String) { compose.onNodeWithText(text).performScrollTo().assertIsDisplayed().performClick(); compose.waitForIdle() }
    private fun navigate(label: String) {
        val node = compose.onAllNodes(hasText(label) and hasClickAction()).onLast()
        if (!node.isDisplayed()) node.performScrollTo()
        node.assertIsDisplayed().performClick(); compose.waitForIdle()
    }
    private fun shot(name: String) { compose.waitForIdle(); captureA2(name) }

    @Test fun authorizedFinalSummaryAndMissingAccessRemainDistinct() {
        emulatorOnly()
        val f = OwnerFixture()
        // Presentation fixture only: these amounts are never enrolled or persisted as transactions.
        val original = decodeOwner(f.raw, f.identity.business)
        val sections = original.sections.mapValues { (key, section) ->
            when (key) {
                "purchases", "sales" -> section.copy(rows = section.rows!!.take(1).map {
                    it.copy(state = "FINALIZED", numbers = it.numbers + ("final_rupiah" to if (key == "purchases") 1004L else 1005L))
                })
                "supplier_finance" -> section.copy(rows = section.rows!!.take(1).map {
                    it.copy(numbers = mapOf("payable_rupiah" to 804L, "advance_rupiah" to 100L, "net_rupiah" to 704L))
                })
                "customer_receivables" -> section.copy(rows = section.rows!!.take(1).map { it.copy(numbers = mapOf("rupiah" to 300L)) })
                else -> section
            }
        }
        var overview by mutableStateOf(original.copy(sections = sections, attention = emptyList()))
        compose.setContent { LameTheme { OwnerScreen(OwnerUiState(ready = true, identity = f.identity,
            view = OwnerView(overview, "LAST_KNOWN")), {}, { _, _ -> }, {}, open = { _, _ -> }) } }
        compose.onAllNodesWithText("Rp 1.004").onFirst().assertExists()
        compose.onAllNodesWithText("Rp 1.005").onFirst().assertExists()
        shot("owner-home-final")
        compose.runOnIdle { overview = overview.copy(sections = overview.sections + ("purchases" to OwnerSection("ACCESS_REQUIRED"))) }
        compose.onNodeWithText("Rp 1.004").assertDoesNotExist()
        compose.onNodeWithText("Rp 0").assertDoesNotExist()
        shot("owner-home-partial-access")
    }

    @Test fun ownerTabsOriginalReferencesPopupOfflineAndDenied() {
        emulatorOnly()
        val f = OwnerFixture()
        var state by mutableStateOf(OwnerUiState(ready = true, identity = f.identity,
            view = OwnerView(decodeOwner(f.raw, f.identity.business), "LAST_KNOWN")))
        var opened: Pair<String, OwnerRow?>? = null
        var reports = 0
        compose.setContent { LameTheme { OwnerScreen(state, {}, { source, code -> state = state.copy(source = source, code = code) }, {},
            report = { reports++ }, open = { key, row -> opened = key to row }) } }
        compose.onNodeWithText("Beranda Pemilik").assertIsDisplayed(); shot("owner-home")
        compose.onNodeWithContentDescription("Notifikasi").performClick(); shot("notifications")
        compose.onNodeWithText("Tutup").performClick()
        navigate("Transaksi"); scroll("Cari ID transaksi"); shot("transactions")
        scroll("Lihat detail Pembelian"); compose.onNodeWithText("Lihat detail Pembelian").performClick()
        assertEquals("purchases", opened!!.first)
        navigate("Saldo"); scroll("Utang pemasok"); shot("balances")
        // Exact signed credit remains visible; no cross-party cash total is fabricated.
        scroll("Posisi bersih pemasok"); shot("signed-credit")
        scroll("Piutang"); compose.onNodeWithText("Piutang").performClick()
        scroll("Lihat detail Piutang Pelanggan"); compose.onNodeWithText("Lihat detail Piutang Pelanggan").performClick()
        assertEquals("customer_receivables", opened!!.first)
        navigate("Stok"); scroll("Stok terakhir diketahui"); shot("owner-stock")
        navigate("Laporan"); click("Laporan Harian"); assertEquals(1, reports)
        navigate("Beranda")
        compose.onNodeWithContentDescription("Tentang").performClick(); compose.onNodeWithText("Tutup").assertIsDisplayed(); shot("popup")
        assertTrue(InstrumentationRegistry.getInstrumentation().uiAutomation.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_BACK))
        // Accessibility dispatch is asynchronous and is not covered by Compose's idle clock.
        compose.waitUntil(5000) { compose.onAllNodesWithText("Tentang ringkasan").fetchSemanticsNodes().isEmpty() }
        compose.onNodeWithText("Tentang ringkasan").assertDoesNotExist()
        compose.runOnIdle { state = state.copy(view = state.view.copy(problem = "OFFLINE")) }
        scroll(ownerProblem("OFFLINE")); shot("owner-offline")
        compose.runOnIdle { state = state.copy(identity = null, view = OwnerView(knowledge = "ACCESS_REQUIRED")) }
        scroll("Akses diperlukan"); shot("owner-denied")
        compose.onNodeWithText("Lihat detail Pembelian").assertDoesNotExist()
    }

    @Test fun supplierBalanceDetailPartialPaymentKeyboardReviewAndPending() {
        emulatorOnly()
        val name = "a2-finance-${UUID.randomUUID()}.db"; val db = openFinanceDb(context, name)
        val f = FinanceFixture(); val repo = FinanceRepository(db); val store = ViewModelStore()
        lateinit var model: FinanceViewModel
        try {
            runBlocking { repo.refreshSuppliers(f.b, f); repo.refresh(f.b, f.supplier, f) }
            compose.runOnUiThread { model = FinanceViewModel(repo, f) { f.b }; store.put("finance", model) }
            compose.setContent { LameTheme { FinanceScreen(model, true, {}) } }
            compose.waitUntil(15000) { model.state.value.workspace != null }
            compose.onNodeWithText("Pak Amir").assertExists(); shot("supplier-list")
            click("Pak Amir"); compose.waitUntil(10000) { model.state.value.workspace?.detail != null }; compose.onNodeWithText("Posisi bersih").assertExists(); shot("supplier-detail")
            click("Catat pembayaran"); compose.waitUntil(10000) { model.state.value.form != null }
            compose.onNodeWithContentDescription("Nominal Rupiah").performScrollTo().performClick().performTextReplacement("200")
            compose.waitUntil(10000) { model.state.value.form?.amount == "200" && !model.state.value.busy }
            compose.onNodeWithContentDescription("Alasan pencatatan").performScrollTo().performClick().performTextReplacement("Pembayaran sebagian uji")
            compose.waitUntil(10000) { model.state.value.form?.reason == "Pembayaran sebagian uji" && !model.state.value.busy }
            compose.onNodeWithText("Review catatan").performScrollTo().assertIsDisplayed(); shot("payment-keyboard")
            click("Review catatan"); compose.waitUntil(10000) { model.state.value.form?.stage == "REVIEW" }; scroll("Periksa sebelum menyimpan"); shot("payment-review")
            click("Konfirmasi dan simpan"); compose.waitUntil(10000) { model.state.value.form?.stage == "SAVED" }
            compose.onNodeWithText("Menunggu pengiriman").assertExists(); shot("payment-pending")
            assertEquals(1000L, runBlocking { repo.position(f.b, f.supplier)!!.payable })
        } finally { compose.runOnUiThread { store.clear() }; db.close(); context.deleteDatabase(name) }
    }

    @Test fun advanceSheetPreservesDraftOnDismissAndNeverChangesCachedBalance() {
        emulatorOnly()
        val name = "v11-advance-${UUID.randomUUID()}.db"; val db = openFinanceDb(context, name)
        val f = FinanceFixture(); val repo = FinanceRepository(db); val store = ViewModelStore()
        lateinit var model: FinanceViewModel
        try {
            runBlocking { repo.refreshSuppliers(f.b, f); repo.refresh(f.b, f.supplier, f) }
            compose.runOnUiThread { model = FinanceViewModel(repo, f) { f.b }; store.put("finance", model) }
            compose.setContent { LameTheme { FinanceScreen(model, true, {}) } }
            compose.waitUntil(15000) { model.state.value.workspace != null }
            click("Pak Amir"); compose.waitUntil(10000) { model.state.value.workspace?.detail != null }
            click("Catat kasbon"); compose.waitUntil(10000) { model.state.value.form != null }
            compose.onNodeWithContentDescription("Nominal Rupiah").performScrollTo().performTextReplacement("300")
            compose.onNodeWithContentDescription("Alasan pencatatan").performScrollTo().performTextReplacement("Kasbon uji visual")
            compose.waitUntil(10000) { model.state.value.form?.reason == "Kasbon uji visual" && !model.state.value.busy }
            val operation = model.state.value.form!!.operationId
            shot("advance-form")
            click("Review catatan"); compose.waitUntil(10000) { model.state.value.form?.stage == "REVIEW" }
            shot("advance-review")
            compose.onNodeWithContentDescription("Tutup").performClick()
            compose.waitUntil(10000) { model.state.value.route == "home" }
            click("Lanjutkan catatan tersimpan")
            compose.waitUntil(10000) { model.state.value.route == "form" }
            assertEquals(operation, model.state.value.form!!.operationId)
            assertEquals("300", model.state.value.form!!.amount)
            assertEquals(1000L, runBlocking { repo.position(f.b, f.supplier)!!.payable })
        } finally { compose.runOnUiThread { store.clear() }; db.close(); context.deleteDatabase(name) }
    }

    @Test fun inventoryListHistoryAndShrinkageReview() {
        emulatorOnly()
        val name = "a2-stock-${UUID.randomUUID()}.db"; val db = openFinanceDb(context, name)
        val f = InventoryFixture(); val repo = InventoryRepository(db); val store = ViewModelStore()
        lateinit var model: InventoryViewModel
        try {
            runBlocking { repo.refresh(f.b, f) }
            compose.runOnUiThread { model = InventoryViewModel(repo, f) { f.b }; store.put("inventory", model) }
            compose.setContent { LameTheme { InventoryScreen(model, true, {}) } }
            compose.waitUntil(10000) { model.state.value.workspace != null }
            compose.onNodeWithText("Wortel · Campur").assertExists(); shot("stock-list")
            click("Wortel · Campur"); scroll("Riwayat perubahan stok"); shot("stock-detail")
            click("Catat susut"); compose.waitUntil(10000) { model.state.value.form != null }; click("Pilih Komoditas"); click("Wortel"); compose.waitUntil(10000) { model.state.value.form?.commodityId == f.commodity && !model.state.value.busy }; click("Pilih Grade sumber"); click("Campur"); compose.waitUntil(10000) { model.state.value.form?.sourceGradeId == f.source && !model.state.value.busy }
            compose.onNodeWithContentDescription("Berat hilang (kg)").performScrollTo().performTextReplacement("0,123")
            compose.waitUntil(10000) { model.state.value.form?.inputKg == "0,123" && !model.state.value.busy }
            compose.onNodeWithContentDescription("Alasan").performScrollTo().performClick().performTextReplacement("Rusak uji")
            compose.waitUntil(10000) { model.state.value.form?.reason == "Rusak uji" && !model.state.value.busy }
            click("Review catatan"); compose.waitUntil(10000) { model.state.value.form?.stage == "REVIEW" }; scroll("Periksa sebelum menyimpan"); shot("shrinkage-review")
            compose.onNodeWithText("Konfirmasi dan simpan").performScrollTo().assertIsEnabled()
        } finally { compose.runOnUiThread { store.clear() }; db.close(); context.deleteDatabase(name) }
    }

    @Test fun salesAndReceivableStaySeparateFromSupplierFinance() {
        emulatorOnly()
        val name = "a2-sales-${UUID.randomUUID()}.db"; val db = openFinanceDb(context, name)
        val f = SalesFixture(); val repo = SalesRepository(db); val store = ViewModelStore()
        lateinit var model: SalesViewModel
        try {
            runBlocking { repo.refresh(f.b, f) }
            compose.runOnUiThread { model = SalesViewModel(repo, f) { f.b }; store.put("sales", model) }
            compose.setContent { LameTheme { SalesScreen(model, true, {}) } }
            compose.waitUntil(10000) { model.state.value.workspace != null }
            compose.onNodeWithText("Buat draf penjualan").assertExists(); shot("sales")
            click("Piutang Pelanggan uji"); compose.waitUntil(10000) { !model.state.value.busy }
            compose.onNodeWithText("Saldo terakhir diketahui").assertExists(); shot("customer-receivable")
            compose.onNodeWithText("Utang pemasok").assertDoesNotExist()
        } finally { compose.runOnUiThread { store.clear() }; db.close(); context.deleteDatabase(name) }
    }

    @Test fun dailyOnlineOnlyDateErrorAndLongScrollablePopup() {
        emulatorOnly()
        var state by mutableStateOf(DailyUiState("2026-10-19", view = DailyView(decodeDaily(dailyFixture(), OwnerFixture().identity.business, "2026-10-19"))))
        var popup by mutableStateOf(false)
        compose.setContent { LameTheme {
            DailyScreen(state, { state = state.copy(date = it, view = DailyView()) }, {}, { popup = true }, {}, { _, _ -> })
            if (popup) LameInfoDialog("Pemeriksaan uji", { popup = false }) {
                repeat(20) { Text("Sumber ${it + 1}: catatan hanya sesuai akses yang tersedia.") }
                Text("Akhir pemeriksaan")
            }
        } }
        compose.onNodeWithText("Tanggal (YYYY-MM-DD)").assertExists(); shot("daily")
        scroll("Pemeriksaan Akhir Hari"); compose.onNodeWithText("Pemeriksaan Akhir Hari").performClick()
        compose.onNodeWithText("Akhir pemeriksaan").performScrollTo().assertIsDisplayed(); compose.onNodeWithText("Tutup").assertIsDisplayed(); shot("long-popup")
        compose.onNodeWithText("Tutup").performClick()
        compose.runOnIdle { state = state.copy(view = DailyView(problem = "OFFLINE")) }
        scroll("Laporan memerlukan koneksi. Tidak ada laporan lama yang ditampilkan."); shot("daily-offline")
        compose.onNodeWithText("Laporan berhasil dimuat").assertDoesNotExist()
    }

 }

/** No fixture, enrollment, repository or transaction access on a pilot phone. */
class PhysicalOwnerVisualTest {
    @get:Rule val compose = androidx.compose.ui.test.junit4.createEmptyComposeRule()
    @Test fun physicalReadOnlyOwnerAccessPresentation() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        assumeTrue("Explicit physical visual opt-in required",
            InstrumentationRegistry.getArguments().getString("a2.physical") == "true" &&
                Build.HARDWARE !in setOf("ranchu", "goldfish"))
        // Use the normal launcher path, as in PhysicalFieldPilotTest: MIUI can
        // reject ActivityScenario's background test Activity launch.
        instrumentation.uiAutomation.executeShellCommand(
            "am start -a android.intent.action.MAIN -c android.intent.category.LAUNCHER -n id.lame.app.debug/id.lame.app.MainActivity"
        ).use { java.io.FileInputStream(it.fileDescriptor).readBytes() }
        var activity: id.lame.app.MainActivity? = null
        compose.waitUntil(30000) {
            instrumentation.runOnMainSync {
                activity = androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry.getInstance()
                    .getActivitiesInStage(androidx.test.runner.lifecycle.Stage.RESUMED)
                    .filterIsInstance<id.lame.app.MainActivity>().firstOrNull()
            }
            activity != null
        }
        // Let the real first frame dismiss the Android 12/MIUI launch surface.
        compose.waitUntil(30000) {
            compose.onAllNodesWithText("Selamat bekerja").fetchSemanticsNodes().isNotEmpty()
        }
        compose.waitForIdle()
        // Only replace the test window's presentation. No business context,
        // grant, repository or financial snapshot is created or read.
        val state = OwnerUiState(ready = true, view = OwnerView(knowledge = "ACCESS_REQUIRED"))
        compose.runOnUiThread { activity!!.setContentForA2(state) }
        compose.waitUntil(30000) { lameWindowFocused() }
        compose.onNodeWithText("Akses diperlukan").assertIsDisplayed(); compose.waitForIdle(); captureA2("physical-owner-denied")
        compose.onNode(hasText("Saldo") and hasClickAction()).performClick(); compose.onNodeWithText("Akses diperlukan").assertIsDisplayed()
        compose.onNodeWithText("Rp ", substring = true).assertDoesNotExist()
        compose.onNodeWithContentDescription("Tentang").performClick(); compose.onNodeWithText("Tutup").assertIsDisplayed(); compose.waitForIdle(); captureA2("physical-popup")
        compose.onNodeWithText("Tutup").performClick()
        compose.runOnUiThread { activity!!.finish() }
    }
    private fun id.lame.app.MainActivity.setContentForA2(state: OwnerUiState) {
        setContent { LameTheme { OwnerScreen(state, {}, { _, _ -> }, {}, open = { _, _ -> error("No module authority") }) } }
    }
}
