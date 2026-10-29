package id.lame.app.weighing

import android.graphics.Bitmap
import android.os.Build
import android.view.WindowInsets
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.lifecycle.ViewModelProvider
import android.accessibilityservice.AccessibilityService
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import id.lame.app.LameApplication
import id.lame.app.MainActivity
import id.lame.app.weighing.domain.*
import id.lame.app.weighing.ui.WeighingViewModel
import id.lame.app.weighing.sync.WeighingOperation
import id.lame.app.weighing.sync.weighingJson
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.Before
import org.json.JSONObject
import java.io.File

/** Normal UI writes in an explicitly authorized disposable business. Enrollment
 * uses the real UI/API only; never seeds Room, replaces enrollment, or clears data. */
class PhysicalFieldPilotTest {
    @get:Rule val compose = createEmptyComposeRule()
    private lateinit var activity: MainActivity
    private val args get() = InstrumentationRegistry.getArguments()
    private val model get() = ViewModelProvider(activity)[WeighingViewModel::class.java]
    private val app get() = activity.application as LameApplication
    @Before fun launchNormalActivity() {
        assumeTrue("Physical pilot requires explicit opt-in", args.getString("physical.allowed") == "true")
        check(!Build.FINGERPRINT.contains("generic") && Build.HARDWARE !in listOf("ranchu", "goldfish"))
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val pilotPackage = instrumentation.targetContext.packageName
        check(pilotPackage == "id.lame.app.debug")
        // MIUI can reject ActivityScenario's background launch. Start the same
        // normal launcher activity through the authorized shell; no data reset,
        // custom app content, or new production permission is involved.
        instrumentation.uiAutomation.executeShellCommand(
            "am start -a android.intent.action.MAIN -c android.intent.category.LAUNCHER -n $pilotPackage/id.lame.app.MainActivity"
        ).use { java.io.FileInputStream(it.fileDescriptor).readBytes() }
        compose.waitUntil(30_000) {
            var found: MainActivity? = null
            instrumentation.runOnMainSync {
                found = ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED)
                    .filterIsInstance<MainActivity>().firstOrNull()
            }
            found?.also { activity = it } != null
        }
    }
    private fun waitText(text: String) = compose.waitUntil(30_000) {
        compose.onAllNodesWithText(text).fetchSemanticsNodes().isNotEmpty()
    }
    private fun guard() {
        assumeTrue("Physical pilot requires explicit opt-in", args.getString("physical.allowed") == "true")
        check(!Build.FINGERPRINT.contains("generic") && Build.HARDWARE !in listOf("ranchu", "goldfish"))
        waitText("Selamat bekerja")
        compose.waitUntil(30_000) { model.state.value.ready }
        assertEquals("Only the explicitly approved disposable business may be used",
            args.getString("physical.business"), model.state.value.workspace?.businessId)
        check(args.getString("physical.business")?.let { it.length == 36 } == true)
    }
    private fun settle() {
        compose.waitForIdle(); compose.waitUntil(30_000) { !model.busy.value }; compose.waitForIdle()
        assertNull(model.error.value)
    }
    private fun click(text: String) {
        waitText(text)
        val node = compose.onNodeWithText(text)
        if (!node.isDisplayed()) node.performScrollTo()
        node.assertIsEnabled().performClick(); settle()
    }
    private fun input(label: String, value: String) {
        compose.onNodeWithContentDescription(label).performScrollTo().performTextReplacement(value)
    }
    private fun choice(current: String, value: String) { click(current); click(value) }
    private fun back() {
        assertTrue(InstrumentationRegistry.getInstrumentation().uiAutomation.performGlobalAction(AccessibilityService.GLOBAL_ACTION_BACK))
        settle()
    }
    private fun shot(name: String) {
        compose.waitForIdle()
        InstrumentationRegistry.getInstrumentation().uiAutomation.waitForIdle(500, 5000)
        val bitmap = InstrumentationRegistry.getInstrumentation().uiAutomation.takeScreenshot()
        val dir = app.getExternalFilesDir("a15-evidence")!!.also { it.mkdirs() }
        File(dir, "$name.png").outputStream().use { assertTrue(bitmap.compress(Bitmap.CompressFormat.PNG, 100, it)) }
        bitmap.recycle()
    }
    private fun assertData() {
        val s = model.state.value; val session = testSession()
        assertEquals("FINALIZED", session.state)
        assertEquals("Pemasok Uji Fisik A15", s.name(session.supplierId))
        assertEquals(21, s.entries.count { it.sessionId == session.id })
        assertEquals(1, s.corrections.count { it.sessionId == session.id })
        assertEquals(WeighingTotals(20, 203456, 40000, 163456), totals(s.entries(session.id)))
        val grades = s.entries.filter { it.sessionId == session.id }.sortedBy { it.sequenceNumber }.map { s.name(it.gradeId) }
        assertTrue(grades.take(20).all { it == "Grade 12 uji fisik" })
        assertEquals("Grade 01 uji fisik", grades.last())
    }
    private fun testSession() = model.state.value.let { s ->
        val record = File(app.filesDir, "a15-result.json")
        if (record.exists()) {
            val id = JSONObject(record.readText()).getString("session")
            s.sessions.single { it.id == id }
        } else s.sessions.single { s.name(it.supplierId) == "Pemasok Uji Fisik A15" }
    }
    private fun testEntries() = model.state.value.entries.filter { it.sessionId == testSession().id }
    private fun testOutbox() = model.state.value.outbox.filter { it.aggregateId == testSession().id }
    @Test fun enrollThroughAuthorizedUI() {
        assumeTrue("Physical pilot requires explicit opt-in", args.getString("physical.allowed") == "true")
        check(!Build.FINGERPRINT.contains("generic") && Build.HARDWARE !in listOf("ranchu", "goldfish"))
        compose.waitUntil(30_000) {
            compose.onAllNodesWithText("Hubungkan perangkat").fetchSemanticsNodes().isNotEmpty() ||
                compose.onAllNodesWithText("Selamat bekerja").fetchSemanticsNodes().isNotEmpty()
        }
        compose.waitUntil(30_000) { model.state.value.ready }
        if (model.state.value.workspace != null) {
            assertEquals("Never replace an existing enrollment", args.getString("physical.business"), model.state.value.workspace?.businessId)
            shot("authorized-existing-home")
            return
        }
        val enrollment = requireNotNull(args.getString("physical.enrollment"))
        // Supplied in memory by the local operator; never write it or include it
        // in assertions/screenshots. Normal UI stores it in Android Keystore.
        waitText("Hubungkan perangkat"); input("Kode perangkat", enrollment); click("Hubungkan")
        compose.waitUntil(30_000) { model.state.value.workspace != null }
        assertEquals(args.getString("physical.business"), model.state.value.workspace?.businessId)
        waitText("Selamat bekerja"); shot("enrolled-home")
    }
    @Test fun offlineJourney() {
        guard()
        check(model.state.value.catalog.none { it.name.contains("uji fisik", ignoreCase = true) })
        val preservedEntries = model.state.value.entries.toList()
        val preservedCorrections = model.state.value.corrections.toList()
        waitText("Selamat bekerja"); shot("home")
        click("Data komoditas dan wadah")
        click("Tambah komoditas"); input("Nama komoditas", "Wortel uji fisik"); click("Simpan komoditas")
        for (n in 1..12) {
            click("Tambah kategori"); input("Nama kategori", "Grade ${n.toString().padStart(2, '0')} uji fisik")
            choice("Pilih Komoditas", "Wortel uji fisik"); click("Simpan kategori")
        }
        click("Tambah wadah"); input("Nama wadah", "Karung uji fisik")
        input("Tara kg (opsional)", "2"); click("Simpan wadah"); click("Kembali")
        click("Mulai sesi baru"); click("Tambah pemasok")
        input("Nama pemasok", "Pemasok Uji Fisik A15"); click("Simpan pemasok")
        waitText("Pilih pemasok"); shot("suppliers"); click("Pemasok Uji Fisik A15")
        compose.onNodeWithText("Pemasok Uji Fisik A15").assertHasNoClickAction()
        choice("Pilih Komoditas", "Wortel uji fisik")
        click("Pilih Grade"); compose.onNodeWithText("Grade 12 uji fisik").performScrollTo()
        shot("long-grade-sheet"); back(); click("Pilih Grade"); click("Grade 12 uji fisik")
        choice("Tanpa wadah / tara", "Karung uji fisik")
        input("Perkiraan jumlah kemasan (opsional)", "20"); back(); shot("setup")
        click("Mulai timbang")
        val weight = compose.onNodeWithContentDescription("Berat bruto (kg)")
        weight.performScrollTo().performClick()
        compose.waitUntil(10_000) { activity.window.decorView.rootWindowInsets.isVisible(WindowInsets.Type.ime()) }
        weight.performTextReplacement("12,345")
        val bounds = compose.onNodeWithText("Simpan").assertIsDisplayed().fetchSemanticsNode().boundsInWindow
        compose.runOnIdle {
            val v = activity.window.decorView
            assertTrue("Simpan must remain above keyboard", bounds.bottom <= v.height - v.rootWindowInsets.getInsets(WindowInsets.Type.ime()).bottom)
        }
        shot("weigh-keyboard")
        compose.onNodeWithText("Simpan").performTouchInput { doubleClick() }; settle()
        compose.waitUntil(10_000) { testEntries().size == 1 }
        for (n in 2..20) { input("Berat bruto (kg)", "10"); click("Simpan"); compose.waitUntil(10_000) { testEntries().size == n } }
        click("Undo"); compose.waitUntil(10_000) { model.state.value.corrections.count { it.sessionId == testSession().id } == 1 }
        assertEquals(19, totals(model.state.value.entries(testSession().id)).count)
        shot("undo")
        click("Ubah pilihan kemasan berikutnya")
        compose.onNodeWithText("Pemasok Uji Fisik A15").assertHasNoClickAction()
        choice("Grade 12 uji fisik", "Grade 01 uji fisik"); click("Gunakan pilihan")
        input("Berat bruto (kg)", "11,111"); click("Simpan")
        compose.waitUntil(10_000) { testEntries().size == 21 }
        shot("twenty-effective-packages"); click("Review"); shot("review")
        click("Selesaikan timbang"); click("Periksa lagi")
        assertEquals("REVIEW", testSession().state)
        click("Selesaikan timbang"); click("Ya, selesai")
        compose.waitUntil(10_000) { testSession().state == "FINALIZED" }
        assertData(); assertTrue(testOutbox().all { it.state == "PENDING" })
        assertTrue(model.state.value.entries.containsAll(preservedEntries))
        assertTrue(model.state.value.corrections.containsAll(preservedCorrections))
        click("Kembali ke beranda"); click("Riwayat"); shot("history-offline")
        File(app.filesDir, "a15-result.json").writeText(JSONObject().put("session", testSession().id)
            .put("original_entries", 21).put("corrections", 1).put("effective_entries", 20).put("net_grams", 163456)
            .put("outbox", testOutbox().size).put("preserved_previous_entries", preservedEntries.size).toString())
    }
    @Test fun restartPreservesRoomAndOutbox() {
        guard(); waitText("Selamat bekerja"); assertData()
        assertTrue(testOutbox().all { it.state == "PENDING" })
        click("Riwayat"); shot("restart-offline")
    }
    @Test fun recoverOnlineReceipts() {
        guard(); waitText("Selamat bekerja"); assertData()
        click("Riwayat"); click("Pemasok Uji Fisik A15")
        click("Coba kirim ulang")
        compose.waitUntil(150_000) { model.state.value.outbox.isNotEmpty() && model.state.value.outbox.all { it.state == "ACKNOWLEDGED" } }
        assertData(); shot("online-acknowledged")
    }
    @Test fun replayExactSessionReceipts() {
        guard(); assertData()
        val rows = testOutbox()
        assertEquals(25, rows.size)
        assertTrue(rows.all { it.state == "ACKNOWLEDGED" })
        runBlocking {
            val authorization = "Bearer " + requireNotNull(app.container.deviceCredentials.read())
            for (row in rows) {
                val operation = weighingJson.decodeFromString<WeighingOperation>(row.payload)
                val receipt = app.container.weighingApi.send(authorization, operation)
                assertEquals(operation.operationId, receipt.operationId)
                assertEquals(operation.entityId, receipt.entityId)
                assertEquals(operation.baseRevision + 1, receipt.revision)
            }
        }
        assertData()
        assertEquals(rows, testOutbox())
        File(app.filesDir, "a15-replay.json").writeText(JSONObject().put("session", testSession().id)
            .put("replayed_operations", rows.size).put("same_receipt_identity_and_revision", true).toString())
    }
}
