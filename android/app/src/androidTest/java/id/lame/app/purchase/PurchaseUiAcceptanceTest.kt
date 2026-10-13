package id.lame.app.purchase

import android.graphics.Bitmap
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.lifecycle.ViewModelProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.LameApplication
import id.lame.app.MainActivity
import id.lame.app.purchase.ui.PurchaseViewModel
import id.lame.app.weighing.ui.WeighingViewModel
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
    private val field get() = ViewModelProvider(compose.activity)[WeighingViewModel::class.java]
    private var supplier = "Supplier"
    private var mainGrade = "Grade"
    private var commodity = "Commodity"
    private var reliability = false
    private fun waitText(text: String) {
        try { compose.waitUntil(90_000) { compose.onAllNodesWithText(text).fetchSemanticsNodes().isNotEmpty() } }
        catch (e: androidx.compose.ui.test.ComposeTimeoutException) { throw AssertionError("Missing UI label: $text", e) }
    }
    private fun click(text: String) {
        hideKeyboard()
        waitText(text)
        compose.waitUntil(30_000) { compose.onAllNodes(hasText(text) and isEnabled()).fetchSemanticsNodes().isNotEmpty() }
        val node = compose.onNodeWithText(text)
        if (!node.isDisplayed()) node.performScrollTo()
        compose.waitForIdle()
        node.assertIsEnabled().performClick(); compose.waitForIdle()
    }
    private fun input(label: String, value: String) { compose.onNodeWithContentDescription(label).performScrollTo().performTextReplacement(value) }
    private fun settled() { compose.waitForIdle(); compose.waitUntil(30_000) { !model.state.value.busy }; compose.waitForIdle() }
    private fun hideKeyboard() {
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
    }
    private fun screenshot(name: String, anchor: String? = null) {
        hideKeyboard()
        if (anchor != null) compose.onNodeWithText(anchor).performScrollTo()
        compose.waitForIdle()
        val image = InstrumentationRegistry.getInstrumentation().uiAutomation.takeScreenshot()
        File(app.filesDir, "purchase-ui-$name.png").outputStream().use { image.compress(Bitmap.CompressFormat.PNG, 100, it) }
        image.recycle()
    }
    private fun openPurchase() { click("Buka pembelian $supplier"); settled(); waitText("Rincian pembelian") }
    private fun fieldSettled() {
        compose.waitForIdle(); compose.waitUntil(30_000) { !field.busy.value }; compose.waitForIdle()
        assertNull(field.error.value)
    }
    private fun fieldClick(text: String) { click(text); fieldSettled() }
    private fun choice(current: String, next: String) {
        click(current)
        compose.onAllNodesWithText(next).onLast().performClick(); compose.waitForIdle()
    }
    private fun fieldStage(stage: String, fixture: JsonObject) {
        if (stage == "field-enroll") {
            waitText("Hubungkan perangkat")
            input("Kode perangkat", fixture.getValue("field_token").jsonPrimitive.content)
            fieldClick("Hubungkan"); waitText("Mulai sesi baru")
            return
        }
        if (stage == "field-offline") {
            fieldClick("Atur komoditas dan wadah")
            for (name in listOf(commodity, "Komoditas kedua")) {
                fieldClick("Tambah komoditas"); input("Nama komoditas", name); fieldClick("Simpan komoditas")
            }
            for ((name, parent) in listOf(mainGrade to commodity, "Grade kedua" to commodity, "Grade lain" to "Komoditas kedua")) {
                fieldClick("Tambah kategori"); input("Nama kategori", name)
                choice("Pilih Komoditas", parent); fieldClick("Simpan kategori")
            }
            fieldClick("Tambah wadah"); input("Nama wadah", "Karung UI"); input("Tara kg (opsional)", "2,2"); fieldClick("Simpan wadah")
            fieldClick("Kembali"); fieldClick("Mulai sesi baru"); fieldClick("Tambah pemasok")
            input("Nama pemasok", supplier); fieldClick("Simpan pemasok")
            waitText("Pilih pemasok"); fieldClick(supplier)
            choice("Pilih Komoditas", commodity); choice("Pilih Kategori", mainGrade); choice("Tanpa wadah / tara", "Karung UI")
            input("Perkiraan jumlah kemasan (opsional)", "23"); fieldClick("Mulai timbang")
            for (n in 1..23) {
                if (n in listOf(21, 22, 23)) {
                    val s = field.state.value.sessions.single()
                    fieldClick("${field.state.value.name(s.selectedCommodityId)} · ${field.state.value.name(s.selectedGradeId)} · Ganti")
                    when (n) {
                        21 -> choice(mainGrade, "Grade kedua")
                        22 -> { choice(commodity, "Komoditas kedua"); choice("Pilih Kategori", "Grade lain") }
                        23 -> {
                            choice("Komoditas kedua", commodity); choice("Pilih Kategori", mainGrade)
                            choice("Karung UI", "Tanpa wadah / tara")
                        }
                    }
                    fieldClick("Gunakan pilihan")
                }
                input("Kemasan #$n · Bruto (kg)", if (n == 23) "1" else if (n == 1) "52,4" else "51,4")
                fieldClick("SIMPAN")
                compose.waitUntil(10_000) { field.state.value.entries.size == n }
            }
            fieldClick("Periksa sesi"); fieldClick("Koreksi #1")
            input("Bruto baru (kg)", "51,4"); input("Alasan koreksi", "Salah baca timbangan awal")
            fieldClick("Simpan koreksi")
            // A correction invalidates the previous weighing review.
            fieldClick("Lanjutkan timbang"); fieldClick("Periksa sesi"); fieldClick("Selesaikan timbang")
            // Dialog actions have no scroll parent.
            compose.onNodeWithText("Ya, selesai").performClick(); fieldSettled()
            compose.waitUntil(10_000) { field.state.value.sessions.single().state == "FINALIZED" }
            assertEquals(23, field.state.value.entries.size)
            assertEquals(1, field.state.value.corrections.size)
            assertTrue(field.state.value.outbox.all { it.state == "PENDING" })
        } else {
            fieldClick("Kirim saat ada jaringan")
            compose.waitUntil(150_000) { field.state.value.outbox.isNotEmpty() && field.state.value.outbox.all { it.state == "ACKNOWLEDGED" } }
        }
        val state = field.state.value
        File(app.filesDir, "weighing-ui-result.json").writeText(buildJsonObject {
            put("session", state.sessions.single().id)
            put("entries", JsonArray(state.entries.sortedBy { it.sequenceNumber }.map { e -> buildJsonObject {
                put("id", e.id); put("gross", e.grossWeightGrams); put("tare", e.tareWeightGrams); put("net", e.netWeightGrams)
            } }))
            put("operations", JsonArray(state.outbox.map { JsonPrimitive(it.operationId) }))
        }.toString())
    }
    private fun price(label: String, value: String, makeFinal: Boolean, reason: String = "") {
        click("Atur harga $label")
        input("Harga Rupiah per kg", value)
        if (makeFinal) {
            hideKeyboard()
            if (compose.onAllNodesWithText("Harga sementara dipilih — ubah ke final").fetchSemanticsNodes().isNotEmpty()) click("Harga sementara dipilih — ubah ke final")
            waitText("Harga final dipilih — ubah ke sementara")
        }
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
        reliability = fixture["reliability"]?.jsonPrimitive?.content == "1"
        if (reliability) { supplier = "Supplier UI"; mainGrade = "Grade UI"; commodity = "Commodity UI" }
        if (stage.startsWith("field-")) { fieldStage(stage, fixture); return }
        val b = fixture.getValue("business").jsonPrimitive.content
        val session = fixture.getValue("session").jsonPrimitive.content
        val metrics = mutableMapOf<String, Long>()
        when (stage) {
            "volume" -> {
                val count = fixture.getValue("count").jsonPrimitive.int
                val expected = (count - 1) * 49200L + 1000L
                fun timed(name: String, action: () -> Unit) {
                    val start = android.os.SystemClock.elapsedRealtime()
                    action(); metrics[name] = android.os.SystemClock.elapsedRealtime() - start
                }
                waitText("Tentang"); compose.onNodeWithText("Tentang").performClick(); click("Hubungkan pemilik/admin")
                input("Kredensial pembelian", fixture.getValue("token").jsonPrimitive.content)
                click("Hubungkan akses pembelian"); settled(); click("Perbarui daftar dari server"); settled()
                timed("import_ui_ms") { compose.onNodeWithTag("download-$session").performScrollTo().performClick(); settled() }
                assertEquals(count, model.state.value.sources.single { it.id == session }.cached!!.entryCount)
                timed("create_ui_ms") { compose.onNodeWithTag("create-$session").performScrollTo().performClick(); settled(); waitText("Rincian pembelian") }
                timed("group_ui_ms") { click("Kelompokkan kemasan menurut komoditas dan grade"); settled() }
                assertEquals(count, model.state.value.workspace!!.lines.single().entries.size)
                price("Kelompok Grade", "1000", true)
                timed("review_ui_ms") { click("Tinjau pembelian"); click("Periksa dan simpan tinjauan"); settled() }
                assertEquals(expected, model.state.value.workspace!!.total)
                click("Saya menyetujui pembelian Supplier sebesar ${id.lame.app.ui.designsystem.formatMoney(expected)}")
                timed("finalize_ui_ms") { click("Finalkan pembelian"); settled() }
                click("Kembali ke rincian")
                timed("sync_ui_ms") {
                    click("Kirim ulang antrean")
                    compose.waitUntil(150_000) { model.state.value.workspace?.purchase?.syncState == "SYNCED" }
                }
                timed("retry_ui_ms") { click("Kirim ulang antrean"); settled() }
                val reader = id.lame.app.purchase.data.PurchaseWorkspaceReader(app.container.database, app.container.purchaseRepository)
                timed("read_calculate_10_ms") { runBlocking { repeat(10) { assertEquals(expected, reader.read(b, model.state.value.workspace!!.purchase.id).total) } } }
                metrics["pss_kb"] = android.os.Debug.MemoryInfo().also { android.os.Debug.getMemoryInfo(it) }.totalPss.toLong()
                assertEquals(1, model.state.value.workspace!!.versions.size)
            }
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
                price("Kelompok $mainGrade", "8000", false)
                if (reliability) {
                    price("Kelompok Grade kedua", "8000", true)
                    price("Kelompok Grade lain", "8000", true)
                }
                input("Nama segmen baru", "Kesepakatan kedua")
                click("Tambah segmen $commodity / $mainGrade"); settled()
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
                price("Kelompok $mainGrade", "8000", true, "Harga disepakati pemasok")
                click("Tinjau pembelian")
                compose.onNodeWithTag("purchase-total").assertTextEquals("Rp 8.659.700")
                click("Periksa dan simpan tinjauan"); settled()
                assertTrue(model.state.value.workspace!!.reviewed)
                compose.onNodeWithText("Finalkan pembelian").performScrollTo().assertIsNotEnabled()
                screenshot("review")
            }
            "offline-final" -> {
                openPurchase(); click("Tinjau pembelian")
                click("Saya menyetujui pembelian $supplier sebesar Rp 8.659.700")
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
                // Exercise two actual worker instances, not just two calls to a
                // fake transport. Neither request mutates domain data directly.
                val duplicateWorkers = if (reliability) List(2) {
                    androidx.work.OneTimeWorkRequestBuilder<id.lame.app.purchase.sync.PurchaseWorker>().build()
                } else emptyList()
                val manager = androidx.work.WorkManager.getInstance(app)
                if (duplicateWorkers.isNotEmpty()) manager.enqueue(duplicateWorkers).result.get()
                openPurchase(); click("Kirim ulang antrean")
                compose.waitUntil(150_000) { model.state.value.workspace?.purchase?.syncState == "SYNCED" }
                for (request in duplicateWorkers) compose.waitUntil(150_000) {
                    manager.getWorkInfoById(request.id).get()?.state == androidx.work.WorkInfo.State.SUCCEEDED
                }
                compose.onNodeWithText("Pembelian diterima server").performScrollTo().assertIsDisplayed()
                assertEquals(model.state.value.workspace!!.purchase.revision, model.state.value.workspace!!.purchase.acceptedRevision)
                click("Riwayat pembelian")
                compose.onNodeWithText("Pembelian asli").performScrollTo().assertIsDisplayed()
                screenshot("history")
            }
            "sync-lost" -> {
                openPurchase(); click("Kirim ulang antrean")
                // Go withholds the committed finalization receipt and kills this
                // process. It must never be labeled server-accepted locally.
                compose.waitUntil(90_000) {
                    model.state.value.workspace?.purchase?.let { it.acceptedRevision == it.revision - 1 } == true
                }
                assertEquals("PENDING", model.state.value.workspace!!.purchase.syncState)
            }
            "adjust" -> {
                openPurchase(); click("Buat penyesuaian")
                input("Alasan", "Kesepakatan harga susulan")
                click("Mulai usulan penyesuaian"); settled()
                waitText("Usulan penyesuaian")
                price("Kelompok $mainGrade", "9000", true, "Koreksi kesepakatan pemasok")
                if (reliability) {
                    price("Kelompok Grade kedua", "9000", true, "Koreksi kesepakatan pemasok")
                    price("Kelompok Grade lain", "9000", true, "Koreksi kesepakatan pemasok")
                }
                click("Tinjau pembelian")
                assertEquals(1082400L, model.state.value.workspace!!.delta)
                click("Periksa dan simpan tinjauan"); settled()
                click("Saya menyetujui pembelian $supplier sebesar Rp 9.742.100")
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
                put("metrics", buildJsonObject { metrics.forEach { (key, value) -> put(key, value) } })
                put("versions", JsonArray(dao.history(b, p.id).map { version -> buildJsonObject {
                    put("id", version.id); put("total", version.total); put("delta", version.delta); put("digest", version.digest)
                    put("canonical", version.canonical)
                } }))
                put("operations", JsonArray(operations.map { op -> buildJsonObject { put("id", op.operationId); put("hash", op.requestHash) } }))
            }.toString())
        }
    }
}
