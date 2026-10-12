package id.lame.app.purchase

import android.graphics.Bitmap
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.lifecycle.ViewModelProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.LameApplication
import id.lame.app.MainActivity
import id.lame.app.purchase.ui.PurchaseViewModel
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import java.io.File

/** Every mutation below is a click/text action in the real activity. Room is read
 * only for assertions. The Go harness changes API reachability and kills the app. */
class PurchaseUiAcceptanceTest {
    @get:Rule val compose = createAndroidComposeRule<MainActivity>()
    private val app get() = compose.activity.application as LameApplication
    private val model get() = ViewModelProvider(compose.activity)[PurchaseViewModel::class.java]
    private fun waitText(text: String) {
        compose.waitUntil(90_000) { compose.onAllNodesWithText(text).fetchSemanticsNodes().isNotEmpty() }
    }
    private fun click(text: String) {
        waitText(text)
        compose.waitUntil(30_000) { compose.onAllNodes(hasText(text) and isEnabled()).fetchSemanticsNodes().isNotEmpty() }
        compose.onNodeWithText(text).performScrollTo().assertIsEnabled().performClick(); compose.waitForIdle()
    }
    private fun input(label: String, value: String) { compose.onNodeWithContentDescription(label).performScrollTo().performTextReplacement(value) }
    private fun settled() { compose.waitForIdle(); compose.waitUntil(30_000) { !model.state.value.busy }; compose.waitForIdle() }
    private fun screenshot(name: String, anchor: String? = null) {
        compose.runOnUiThread {
            val input = app.getSystemService(android.content.Context.INPUT_METHOD_SERVICE) as android.view.inputmethod.InputMethodManager
            input.hideSoftInputFromWindow(compose.activity.window.decorView.windowToken, 0)
        }
        compose.waitUntil(5_000) {
            var hidden = false
            compose.runOnUiThread {
                hidden = androidx.core.view.ViewCompat.getRootWindowInsets(compose.activity.window.decorView)
                    ?.isVisible(androidx.core.view.WindowInsetsCompat.Type.ime()) != true
            }
            hidden
        }
        InstrumentationRegistry.getInstrumentation().uiAutomation.waitForIdle(500, 5_000)
        if (anchor != null) compose.onNodeWithText(anchor).performScrollTo()
        compose.waitForIdle()
        val image = InstrumentationRegistry.getInstrumentation().uiAutomation.takeScreenshot()
        File(app.filesDir, "purchase-ui-$name.png").outputStream().use { image.compress(Bitmap.CompressFormat.PNG, 100, it) }
        image.recycle()
    }
    private fun openPurchase() { click("Buka pembelian Supplier"); settled(); waitText("Rincian pembelian") }
    private fun price(label: String, value: String, makeFinal: Boolean, reason: String = "") {
        click("Atur harga $label")
        input("Harga Rupiah per kg", value)
        if (makeFinal && compose.onAllNodesWithText("Harga sementara dipilih — ubah ke final").fetchSemanticsNodes().isNotEmpty()) click("Harga sementara dipilih — ubah ke final")
        if (reason.isNotEmpty()) input("Alasan harga / perubahan", reason)
        click("Simpan harga"); settled()
        assertNull("Price Save failed: ${model.state.value.error}", model.state.value.error)
        val stored = model.state.value.workspace!!.lines.single { it.segment.label == label }.price
        assertEquals("Price Save must retain the entered amount", value.toLong(), stored?.rupiahPerKg)
        assertEquals(if (makeFinal) "FINAL" else "PROVISIONAL", stored?.status)
        compose.onNodeWithText("Harga segmen").performScrollTo()
        screenshot("price", "Harga segmen")
        click("Kembali ke rincian")
    }
    @Test fun uiAndViewModelLifecycle() {
        val stage = InstrumentationRegistry.getArguments().getString("purchaseUiStage")
        if (stage == null) {
            // Normal device suite verifies the unprovisioned navigation, without
            // pretending it executed the separately required real-server scenario.
            waitText("Tentang")
            compose.onNodeWithText("Finalkan pembelian").assertDoesNotExist()
            return
        }
        val fixture = Json.parseToJsonElement(File(app.filesDir, "purchase-ui-input.json").readText()).jsonObject
        val b = fixture.getValue("business").jsonPrimitive.content
        val session = fixture.getValue("session").jsonPrimitive.content
        when (stage) {
            "prepare" -> {
                waitText("Tentang"); compose.onNodeWithText("Tentang").performClick()
                click("Hubungkan pemilik/admin")
                input("Kredensial pembelian", fixture.getValue("field_token").jsonPrimitive.content)
                click("Hubungkan akses pembelian"); settled()
                assertNull(model.state.value.business)
                compose.onNodeWithText("Buat penyesuaian").assertDoesNotExist()
                input("Kredensial pembelian", fixture.getValue("token").jsonPrimitive.content)
                click("Hubungkan akses pembelian"); settled()
                waitText("Belum ada pembelian di HP")
                assertEquals(b, model.state.value.business)
                assertTrue(model.state.value.purchases.isEmpty())
                click("Perbarui daftar dari server"); settled()
                compose.onNodeWithTag("create-$session").assertDoesNotExist()
                compose.onNodeWithTag("download-$session").performScrollTo().performClick(); settled()
                assertEquals(23, model.state.value.sources.single { it.id == session }.cached!!.entryCount)
                compose.onNodeWithTag("create-$session").performScrollTo().performClick(); settled()
                waitText("Rincian pembelian")
                click("Kelompokkan kemasan menurut komoditas dan grade"); settled()
                assertEquals(model.state.value.error, 0, model.state.value.workspace!!.unassigned)
                price("Kelompok Grade", "8000", false)
                input("Nama segmen baru", "Kesepakatan kedua")
                click("Tambah segmen Commodity / Grade"); settled()
                click("Pilih kemasan Kesepakatan kedua")
                input("Nomor kemasan", "23")
                click("Simpan pilihan kemasan"); settled()
                assertEquals(1, model.state.value.workspace!!.lines.single { it.segment.label == "Kesepakatan kedua" }.entries.size)
                click("Kembali ke rincian")
                price("Kesepakatan kedua", "500", true)
                click("Tinjau pembelian")
                compose.onNodeWithText("Periksa dan simpan tinjauan").performScrollTo().assertIsNotEnabled()
                assertEquals("PROVISIONAL_PRICE", model.state.value.workspace!!.blocker)
                click("Kembali ke rincian")
                price("Kelompok Grade", "8000", true, "Harga disepakati pemasok")
                click("Tinjau pembelian")
                compose.onNodeWithTag("purchase-total").assertTextEquals("Rp 8.659.700")
                click("Periksa dan simpan tinjauan"); settled()
                assertTrue(model.state.value.workspace!!.reviewed)
                compose.onNodeWithText("Finalkan pembelian").performScrollTo().assertIsNotEnabled()
                screenshot("review")
            }
            "offline-final" -> {
                openPurchase(); click("Tinjau pembelian")
                click("Saya menyetujui pembelian Supplier sebesar Rp 8.659.700")
                click("Finalkan pembelian"); settled()
                assertEquals("FINALIZED", model.state.value.workspace!!.purchase.state)
                assertEquals("PENDING", model.state.value.workspace!!.purchase.syncState)
                click("Kembali ke rincian")
                compose.onNodeWithText("Pembelian final di HP — belum terkirim").performScrollTo().assertIsDisplayed()
                compose.onNodeWithText("Rincian pembelian").performScrollTo()
                screenshot("purchase", "Rincian pembelian")
            }
            "restart-offline" -> {
                openPurchase()
                assertEquals(8659700L, model.state.value.workspace!!.versions.single().total)
                assertEquals("PENDING", model.state.value.workspace!!.purchase.syncState)
                click("Riwayat pembelian")
                compose.onNodeWithText("Pembelian asli").performScrollTo().assertIsDisplayed()
                screenshot("history-offline")
            }
            "sync" -> {
                openPurchase(); click("Kirim ulang antrean")
                compose.waitUntil(150_000) { model.state.value.workspace?.purchase?.syncState == "SYNCED" }
                compose.onNodeWithText("Pembelian diterima server").performScrollTo().assertIsDisplayed()
                assertEquals(model.state.value.workspace!!.purchase.revision, model.state.value.workspace!!.purchase.acceptedRevision)
                click("Riwayat pembelian")
                compose.onNodeWithText("Pembelian asli").performScrollTo().assertIsDisplayed()
                screenshot("history")
            }
            "adjust" -> {
                openPurchase(); click("Buat penyesuaian")
                input("Alasan", "Kesepakatan harga susulan")
                click("Mulai usulan penyesuaian"); settled()
                waitText("Usulan penyesuaian")
                price("Kelompok Grade", "9000", true, "Koreksi kesepakatan pemasok")
                click("Tinjau pembelian")
                assertEquals(1082400L, model.state.value.workspace!!.delta)
                click("Periksa dan simpan tinjauan"); settled()
                click("Saya menyetujui pembelian Supplier sebesar Rp 9.742.100")
                click("Terapkan penyesuaian"); settled()
                click("Kembali ke rincian"); click("Kirim ulang antrean")
                compose.waitUntil(150_000) { model.state.value.workspace?.purchase?.syncState == "SYNCED" }
                assertEquals(listOf(8659700L, 9742100L), model.state.value.workspace!!.versions.map { it.total })
                click("Riwayat pembelian")
                compose.onNodeWithText("Penyesuaian 1").performScrollTo().assertIsDisplayed()
                screenshot("history-adjustment", "Penyesuaian 1")
            }
            "remote" -> {
                waitText("Tentang"); compose.onNodeWithText("Tentang").performClick()
                click("Hubungkan pemilik/admin")
                input("Kredensial pembelian", fixture.getValue("token").jsonPrimitive.content)
                click("Hubungkan akses pembelian"); settled()
                click("Perbarui daftar dari server"); settled()
                assertTrue(model.state.value.purchases.isEmpty())
                compose.onNodeWithTag("create-$session").assertDoesNotExist()
                val purchase = fixture.getValue("purchase").jsonPrimitive.content
                click("Lihat pembelian server ${purchase.take(8)}"); settled()
                compose.onNodeWithText("Pembelian asli").assertExists()
                compose.onNodeWithText("Rp 9.742.100").performScrollTo().assertIsDisplayed()
                compose.onNodeWithText("Buat penyesuaian").assertDoesNotExist()
                assertEquals(2, model.state.value.remoteVersions.size)
                return // This reader device deliberately has no local writable purchase.
            }
            else -> fail("Unknown UI stage")
        }
        runBlocking {
            val dao = app.container.database.purchaseDao()
            val p = dao.forSession(b, session)!!
            val operations = dao.outbox(b).filter { it.purchaseId == p.id }
            File(app.filesDir, "purchase-ui-result.json").writeText(buildJsonObject {
                put("purchase", p.id); put("revision", p.revision); put("state", p.state)
                put("operations", JsonArray(operations.map { op -> buildJsonObject { put("id", op.operationId); put("hash", op.requestHash) } }))
            }.toString())
        }
    }
}
