package id.lame.app.weighing

import android.graphics.Bitmap
import android.view.WindowInsets
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.lifecycle.ViewModelProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.LameApplication
import id.lame.app.MainActivity
import id.lame.app.weighing.data.*
import id.lame.app.weighing.domain.*
import id.lame.app.weighing.ui.WeighingViewModel
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import java.io.File
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

/** Real activity/navigation + Room/outbox. Run only on a clean disposable AVD;
 * fixture names and random tenant IDs are never enrollment for a real business. */
class FieldRedesignAcceptanceTest {
    @get:Rule val compose = createAndroidComposeRule<MainActivity>()
    private val app get() = compose.activity.application as LameApplication
    private val model get() = ViewModelProvider(compose.activity)[WeighingViewModel::class.java]
    private val args get() = InstrumentationRegistry.getArguments()
    private fun waitText(text: String) {
        compose.waitUntil(15_000) { compose.onAllNodesWithText(text).fetchSemanticsNodes().isNotEmpty() }
    }
    private fun settle() {
        compose.waitForIdle()
        compose.waitUntil(10_000) { !model.busy.value }
        compose.waitForIdle()
        assertNull(model.error.value)
    }
    private fun click(text: String) {
        waitText(text)
        val node = compose.onNodeWithText(text)
        if (!node.isDisplayed()) node.performScrollTo()
        node.assertIsEnabled().performClick()
        settle()
    }
    private fun select(current: String, next: String) {
        click(current)
        val node = compose.onNodeWithText(next)
        if (!node.isDisplayed()) node.performScrollTo()
        node.performClick(); settle()
    }
    private fun screenshot(name: String) {
        compose.waitForIdle()
        val frames = CountDownLatch(1)
        compose.runOnUiThread {
            val view = compose.activity.window.decorView
            view.postOnAnimation { view.postOnAnimation { frames.countDown() } }
        }
        assertTrue("Rendered frames must complete before capture", frames.await(5, TimeUnit.SECONDS))
        InstrumentationRegistry.getInstrumentation().uiAutomation.waitForIdle(300, 3000)
        val bitmap = InstrumentationRegistry.getInstrumentation().uiAutomation.takeScreenshot()
        val folder = compose.activity.getExternalFilesDir("a1-evidence")!!
        folder.mkdirs()
        File(folder, "${args.getString("a1.width")}-${app.resources.configuration.fontScale}-$name.png")
            .outputStream().use { assertTrue(bitmap.compress(Bitmap.CompressFormat.PNG, 100, it)) }
        bitmap.recycle()
    }
    @Test fun nativeFieldJourneyOfflineUndoAndRestart() {
        assumeTrue("Explicit disposable emulator opt-in required", args.getString("a1.disposable") == "true")
        val repo = app.container.weighingRepository
        val w = Workspace(newId(), newId(), newId())
        var supplier = ""; var commodity = ""; var grade40 = ""; var grade1 = ""
        runBlocking {
            check(repo.dao.workspace() == null) { "Use a clean disposable app, never an enrolled pilot device" }
            repo.enroll(w)
            supplier = repo.saveCatalog("SUPPLIER", "Pemasok Uji A1")
            repo.saveCatalog("SUPPLIER", "Pemasok Kedua Uji")
            commodity = repo.saveCatalog("COMMODITY", "Wortel uji")
            repo.saveCatalog("COMMODITY", "Kentang uji")
            for (n in 1..40) {
                val id = repo.saveCatalog("GRADE", "Grade ${n.toString().padStart(2, '0')} uji", commodity)
                if (n == 40) grade40 = id
                if (n == 1) grade1 = id
            }
            repo.saveCatalog("PRESET", "Karung uji", tare = 2000)
        }
        compose.activityRule.scenario.recreate()
        waitText("Selamat bekerja")
        assertEquals(args.getString("a1.width")!!.toInt(), compose.activity.resources.configuration.screenWidthDp)
        screenshot("home")
        click("Mulai sesi baru"); waitText("Pilih pemasok"); screenshot("suppliers")
        click("Pemasok Uji A1"); waitText("Siapkan sesi")
        compose.onNodeWithText("Pemasok sesi ini · tetap").assertExists()
        compose.onNodeWithText("Pemasok Uji A1").assertHasNoClickAction()
        select("Pilih Komoditas", "Wortel uji")
        // A long bottom sheet must scroll and retain distinct commodity/grade choices.
        click("Pilih Grade"); compose.onNodeWithText("Grade 40 uji").performScrollTo().assertIsDisplayed()
        screenshot("grade-sheet")
        click("Grade 40 uji")
        compose.onNodeWithContentDescription("Perkiraan jumlah kemasan (opsional)").performScrollTo().performTextReplacement("20")
        select("Tanpa wadah / tara", "Karung uji")
        screenshot("setup")
        click("Mulai timbang")
        waitText("Timbang")
        val session = model.state.value.sessions.single()
        assertEquals(supplier, session.supplierId)
        compose.onNodeWithText("Pilih pemasok").assertDoesNotExist()
        val input = compose.onNodeWithContentDescription("Berat bruto (kg)")
        // Native keypad edits the same text field; it must not summon the IME.
        click("1"); click(","); click("2"); compose.onNodeWithContentDescription("Hapus").performScrollTo().performClick(); click("3")
        input.assertTextEquals("1,3")
        compose.onNodeWithText("Bruto harus lebih besar dari tara", substring = true).assertExists()
        assertFalse(compose.activity.window.decorView.rootWindowInsets?.isVisible(WindowInsets.Type.ime()) == true)
        val erase = compose.onNodeWithContentDescription("Hapus").performScrollTo().assertIsDisplayed().fetchSemanticsNode().boundsInWindow
        val save = compose.onNodeWithText("Simpan").assertIsDisplayed().fetchSemanticsNode().boundsInWindow
        assertTrue("Keypad must remain above the fixed Save action", erase.bottom <= save.top)
        screenshot("weigh-keypad")
        compose.onNodeWithContentDescription("Gunakan keyboard HP").performScrollTo().performClick()
        input.performScrollTo().performClick()
        compose.waitUntil(10_000) { compose.activity.window.decorView.rootWindowInsets?.isVisible(WindowInsets.Type.ime()) == true }
        input.performTextReplacement("12,345")
        compose.onNodeWithText("Simpan").assertIsDisplayed().assertIsEnabled()
        val saveBounds = compose.onNodeWithText("Simpan").fetchSemanticsNode().boundsInWindow
        compose.runOnIdle {
            val view = compose.activity.window.decorView
            val keyboardTop = view.height - view.rootWindowInsets.getInsets(WindowInsets.Type.ime()).bottom
            assertTrue("Simpan must stay above the IME: $saveBounds / $keyboardTop", saveBounds.bottom <= keyboardTop)
        }
        screenshot("weigh-keyboard")
        // Two taps may save one intent only; equal weights on subsequent actions
        // are separate real packages and must not be deduplicated by value.
        compose.onNodeWithText("Simpan").performTouchInput { doubleClick() }
        settle(); compose.waitUntil(10_000) { model.state.value.entries.size == 1 }
        for (n in 2..20) {
            compose.onNodeWithContentDescription("Berat bruto (kg)").performScrollTo().performTextReplacement("10")
            click("Simpan")
            compose.waitUntil(10_000) { model.state.value.entries.size == n }
        }
        click("Undo")
        compose.waitUntil(10_000) { model.state.value.corrections.size == 1 }
        assertEquals(20, model.state.value.entries.size)
        assertEquals(19, totals(model.state.value.entries(session.id)).count)
        compose.onNodeWithText("Kemasan #21").performScrollTo().assertIsDisplayed()
        screenshot("undo")
        click("Grade 40 uji")
        compose.onNodeWithText("Pemasok Uji A1").assertHasNoClickAction()
        compose.onNodeWithText("Pilih pemasok").assertDoesNotExist()
        select("Grade 40 uji", "Grade 01 uji"); click("Gunakan pilihan")
        compose.onNodeWithContentDescription("Berat bruto (kg)").performScrollTo().performTextReplacement("11,111")
        click("Simpan"); compose.waitUntil(10_000) { model.state.value.entries.size == 21 }
        val before = model.state.value
        assertTrue(before.entries.take(20).all { it.gradeId == grade40 })
        assertEquals(grade1, before.entries.last().gradeId)
        assertEquals(WeighingTotals(20, 203456, 40000, 163456), totals(before.entries(session.id)))
        assertTrue(before.outbox.all { it.state == "PENDING" })
        click("Review"); waitText("Review timbang")
        compose.onNodeWithText("163,456 kg").assertExists()
        screenshot("review")
        click("Buka audit lengkap"); screenshot("full-audit")
        click("Selesaikan timbang"); click("Periksa lagi")
        assertEquals("REVIEW", model.state.value.sessions.single().state)
        click("Selesaikan timbang"); click("Ya, selesai")
        compose.waitUntil(10_000) { model.state.value.sessions.single().state == "FINALIZED" }
        compose.onNodeWithText("Nota timbang belum tersedia.", substring = true).performScrollTo().assertIsDisplayed()
        screenshot("note-unavailable")
        click("Kembali ke beranda"); click("Riwayat")
        waitText("Riwayat timbang"); screenshot("history")
        // Activity recreation exercises the real navigation/data wiring. Separate
        // process restart is performed by the disposable-emulator verifier.
        compose.activityRule.scenario.recreate(); waitText("Riwayat timbang")
        compose.waitUntil(10_000) { model.state.value.entries.size == 21 }
        assertEquals(supplier, model.state.value.sessions.single().supplierId)
        assertEquals(WeighingTotals(20, 203456, 40000, 163456), totals(model.state.value.entries(session.id)))
        assertEquals(1, model.state.value.corrections.size)
        assertTrue(model.state.value.outbox.all { it.state == "PENDING" })
        screenshot("restart")
    }
}
