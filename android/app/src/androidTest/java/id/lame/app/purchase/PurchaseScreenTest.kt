package id.lame.app.purchase

import android.content.Context
import androidx.compose.foundation.layout.*
import androidx.compose.material3.Scaffold
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.test.core.app.ApplicationProvider
import id.lame.app.purchase.data.*
import id.lame.app.purchase.ui.*
import id.lame.app.ui.designsystem.*
import id.lame.app.weighing.domain.newId
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test

class PurchaseScreenTest {
    @get:Rule val compose = createComposeRule()
    @Composable private fun VisualHost(content: @Composable () -> Unit) {
        LameTheme { Scaffold(containerColor = LameColors.canvas,
            topBar = { LameModuleBar("Pembelian", {}) }) { insets ->
            androidx.compose.foundation.layout.Box(Modifier.fillMaxSize().padding(insets)) { content() }
        } }
    }
    private fun workspace(provisional: Boolean = false): PurchaseWorkspace = runBlocking {
        val context = ApplicationProvider.getApplicationContext<Context>()
        val name = "purchase-ui-${newId()}.db"
        val db = openPurchaseDatabase(context, name)
        try {
            val b = newId(); val repo = PurchaseRepository(db); val source = manifest(b)
            val row = repo.sources.download(b, source.sessionId, FixtureTransport(db, capabilities(b), source))
            var r = repo.createPurchase(b, row.id, newId())
            r = repo.createSegment(b, r.purchaseId, r.revision, newId(), source.entries[0].commodityId, source.entries[0].gradeId, "Segmen A")
            val segment = r.entityId
            r = repo.assignPackages(b, r.purchaseId, r.revision, newId(), segment, source.entries.map { it.entryId })
            repo.setPrice(b, r.purchaseId, r.revision, newId(), segment, if (provisional) "PROVISIONAL" else "FINAL", 8000)
            PurchaseWorkspaceReader(db, repo).read(b, r.purchaseId)
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun receiptLayoutKeepsExactSegmentAndTotalVisible() {
        val w = workspace()
        compose.setContent { VisualHost { PurchasePage {
            PurchaseSummary(w)
            w.lines.forEach { PurchaseLine(w, it) }
        } } }
        compose.onNodeWithText("Rincian pembelian").assertIsDisplayed()
        compose.waitForIdle(); id.lame.app.owner.captureA2("purchase-detail")
        compose.onNodeWithText("Subtotal").performScrollTo().assertIsDisplayed()
        compose.onNodeWithText("Harga final / kg").assertExists()
    }
    @Test fun provisionalPriceBlocksReviewWithoutHidingReason() {
        val w = workspace(true)
        compose.setContent { VisualHost { LameSheet("Review pembelian", {}) { PurchaseReviewScreen(w, false, { fail("provisional review") }, { fail("provisional finalization") }) } } }
        compose.waitForIdle(); id.lame.app.owner.captureA2("purchase-review")
        compose.onNodeWithText(purchaseProblem("PROVISIONAL_PRICE")).assertExists()
        compose.onNodeWithText("Periksa dan simpan tinjauan").performScrollTo().assertIsNotEnabled()
        compose.onNodeWithText("Finalkan pembelian").assertDoesNotExist()
    }
    @Test fun staleSourceBlocksFinalizationAndShowsRecovery() {
        val w = workspace().copy(blocker = "SOURCE_CHANGED")
        compose.setContent { LameTheme { PurchasePage { PurchaseReviewScreen(w, false, {}, {}) } } }
        compose.onNodeWithText(purchaseProblem("SOURCE_CHANGED")).assertExists()
        compose.onNodeWithText("Periksa dan simpan tinjauan").performScrollTo().assertIsNotEnabled()
    }
    @Test fun zeroPriceNeedsSpecificConsentAndHistoryIsVisible() {
        val w = workspace()
        compose.setContent { VisualHost { LameSheet("Harga pembelian", {}) { PriceEditor(w, w.lines[0].segment.id, false) { _, _, _, _ -> } } } }
        compose.onNodeWithContentDescription("Harga Rupiah per kg").performScrollTo().performTextReplacement("0")
        compose.onNodeWithText("Saya menyetujui harga nol untuk segmen ini").performScrollTo().assertIsDisplayed()
        compose.waitForIdle(); id.lame.app.owner.captureA2("purchase-price-zero")
        compose.onNodeWithText("Riwayat harga segmen").performScrollTo().assertIsDisplayed()
    }
    @Test fun largeTextSmallWidthKeepsActionsReachable() {
        val w = workspace()
        compose.setContent {
            val density = LocalDensity.current.density
            CompositionLocalProvider(LocalDensity provides Density(density, 2f)) {
                LameTheme { androidx.compose.foundation.layout.Box(Modifier.width(320.dp)) { PurchasePage { PurchaseReviewScreen(w, false, {}, {}) } } }
            }
        }
        compose.onNodeWithText("Periksa dan simpan tinjauan").performScrollTo().assertIsDisplayed().assertIsEnabled()
    }
    @Test fun enrollmentNeverShowsFinancialOperationsWithoutAccess() {
        compose.setContent { LameTheme { PurchasePage { OwnerEnrollment(false, true, {}, {}) } } }
        compose.onNodeWithText("Akses perlu diperbarui. Data pembelian tetap tersimpan di HP.").assertExists()
        compose.onNodeWithText("Finalkan pembelian").assertDoesNotExist()
        compose.onNodeWithText("Hubungkan akses pembelian").performScrollTo().assertIsNotEnabled()
    }
    @Test fun lateRoomRevisionPreservesTypedPriceButInvalidatesConfirmation() {
        val original = workspace()
        val displayed = mutableStateOf(original)
        val review = mutableStateOf(false)
        var saved: String? = null
        compose.setContent { LameTheme { PurchasePage {
            val w = displayed.value
            PurchaseScreenIntent(w, if (review.value) "review" else "price", w.lines[0].segment.id) {
                if (review.value) PurchaseReviewScreen(w, false, {}, {})
                else PriceEditor(w, w.lines[0].segment.id, false) { value, _, _, _ -> saved = value }
            }
        } } }
        compose.onNodeWithContentDescription("Harga Rupiah per kg").performScrollTo().performTextReplacement("12345")
        compose.runOnIdle { displayed.value = original.copy(purchase = original.purchase.copy(revision = original.purchase.revision + 1)) }
        compose.onNodeWithText("Simpan harga").performScrollTo().performClick()
        compose.runOnIdle { assertEquals("12345", saved) }
        compose.runOnIdle {
            displayed.value = original.copy(purchase = original.purchase.copy(state = "REVIEW"))
            review.value = true
        }
        compose.onNodeWithText("Saya menyetujui pembelian ${original.supplier} sebesar ${id.lame.app.ui.designsystem.formatMoney(original.total!!)}").performScrollTo().performClick()
        compose.onNodeWithText("Finalkan pembelian").performScrollTo().assertIsEnabled()
        compose.runOnIdle { displayed.value = displayed.value.copy(purchase = displayed.value.purchase.copy(revision = original.purchase.revision + 1)) }
        compose.onNodeWithText("Finalkan pembelian").performScrollTo().assertIsNotEnabled()
    }
}
