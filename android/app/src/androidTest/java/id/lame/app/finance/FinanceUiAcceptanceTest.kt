package id.lame.app.finance

import android.content.Context
import androidx.activity.ComponentActivity
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.lifecycle.ViewModelStore
import androidx.test.core.app.ApplicationProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.finance.data.*
import id.lame.app.finance.sync.*
import id.lame.app.finance.ui.*
import id.lame.app.ui.designsystem.LameTheme
import id.lame.app.weighing.domain.newId
import kotlinx.coroutines.*
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import java.io.File

/** Real Compose mutations against the same disposable server used by M3. */
class FinanceUiAcceptanceTest {
    @get:Rule val compose = createAndroidComposeRule<ComponentActivity>()
    private lateinit var model: FinanceViewModel
    private fun settled() { compose.waitForIdle(); compose.waitUntil(20000) { !model.state.value.busy }; compose.waitForIdle() }
    private fun click(text: String) {
        compose.waitUntil(20000) { compose.onAllNodesWithText(text).fetchSemanticsNodes().isNotEmpty() }
        compose.onNodeWithText(text).performScrollTo().assertIsEnabled().performClick(); settled()
    }
    private fun input(label: String, value: String) { compose.onNodeWithContentDescription(label).performScrollTo().performTextReplacement(value); settled() }
    private fun record(action: String, amount: String, source: String? = null) {
        click(action)
        source?.let { compose.onNode(hasText(it, substring = true) and hasClickAction()).performScrollTo().performClick(); settled() }
        input("Nominal Rupiah", amount); input("Alasan pencatatan", "Tunai telah dikonfirmasi")
        click("Review catatan")
        if (compose.onAllNodesWithText("Saya memahami dan menyetujui potensi kelebihan pembayaran").fetchSemanticsNodes().isNotEmpty()) click("Saya memahami dan menyetujui potensi kelebihan pembayaran")
        click("Konfirmasi dan simpan"); click("Selesai melihat catatan")
    }
    @Test fun realFinanceScreens() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        val stage = InstrumentationRegistry.getArguments().getString("financeStage")
        val input = if (stage == null) null else financeJson.parseToJsonElement(File(context.filesDir, "finance-acceptance-input.json").readText()).jsonObject
        fun value(key: String) = input!!.getValue(key).jsonPrimitive.content
        val f = FinanceFixture(); val b = input?.getValue("business")?.jsonPrimitive?.content ?: f.b
        val name = input?.getValue("database")?.jsonPrimitive?.content ?: "finance-ui-acceptance-${newId()}.db"
        val db = openFinanceDb(context, name); val repo = FinanceRepository(db); val store = ViewModelStore()
        val credentials = FinanceCredentials(context)
        val transport: FinanceTransport = if (input == null) f else HttpFinanceTransport(financeApi(value("url"))) { credentials.authorization(it) }
        try {
            model = FinanceViewModel(repo, transport) { token ->
                if (input == null) repo.verify(b, f) else {
                    val verified = HttpFinanceTransport(financeApi(value("url"))) { "Bearer $token" }.capabilities(b)
                    repo.access.cache(verified); credentials.save(b, token)
                }
                b
            }; store.put("finance", model)
            compose.setContent { LameTheme { FinanceScreen(model, offline = stage == "prepare", onExit = {}) } }
            compose.waitUntil(10000) { model.state.value.ready }
            if (stage == null || stage == "import") {
                input("Kredensial keuangan", input?.let { value("token") } ?: "synthetic-owner")
                click("Hubungkan akses keuangan"); click("Perbarui pemasok dan saldo")
                assertEquals(1, model.state.value.workspace!!.suppliers.count { it.id == (input?.let { value("supplier") } ?: f.supplier) })
            }
            fun supplier() { click(model.state.value.workspace!!.suppliers.first { it.id == (input?.let { value("supplier") } ?: f.supplier) }.name) }
            if (stage == null || stage == "prepare") {
                supplier(); record("Catat pembayaran", if (input == null) "200" else "2000000")
                record("Catat kasbon", if (input == null) "100" else "1000000")
                assertEquals(2, runBlocking { db.financeDao().operations(b).size })
            }
            if (stage == "lost") {
                assertEquals(FinanceSyncResult.Retry, runBlocking { FinanceSync(db, transport).flush() })
                click("Status operasi")
                compose.waitUntil(10000) { compose.onAllNodesWithText("Menunggu kepastian server").fetchSemanticsNodes().isNotEmpty() }
            }
            if (stage == null || stage == "sync") {
                runBlocking { coroutineScope { repeat(4) { launch { FinanceSync(db, transport).flush() } } } }
                click("Status operasi")
                compose.waitUntil(10000) { model.state.value.workspace!!.operations.all { it.outbox.state == "ACKNOWLEDGED" } }
                assertEquals(2, compose.onAllNodesWithText("Diterima server").fetchSemanticsNodes().size)
            }
            if (stage in setOf("apply", "credit", "prepare-conflict")) {
                supplier(); click("Perbarui rincian")
                when (stage) {
                    "apply" -> record("Gunakan kasbon", "600000", value("advance_source").takeLast(8))
                    "credit" -> record("Catat pembayaran", "7000000")
                    else -> record("Gunakan kasbon", "142100", value("advance_source").takeLast(8))
                }
                if (stage != "prepare-conflict") assertEquals(FinanceSyncResult.Complete, runBlocking { FinanceSync(db, transport).flush() })
            }
            if (stage == "conflict") {
                assertEquals(FinanceSyncResult.Examination, runBlocking { FinanceSync(db, transport).flush() })
                click("Status operasi")
                compose.waitUntil(10000) { compose.onAllNodesWithText("Perlu pemeriksaan").fetchSemanticsNodes().isNotEmpty() }
                click("Daftar pemasok"); supplier(); record("Catat pembayaran", "1")
            }
            if (stage == "revoked") {
                assertEquals(FinanceSyncResult.AccessRequired, runBlocking { FinanceSync(db, transport).flush() })
                compose.waitUntil(10000) { model.state.value.workspace == null }
                compose.onNodeWithText("Akses keuangan terpisah").assertExists()
            }
            if (input != null) runBlocking {
                File(context.filesDir, "finance-acceptance-result.json").writeText(buildJsonObject {
                    put("operations", buildJsonArray { db.financeDao().operations(b).forEach { op -> add(buildJsonObject {
                        put("id", op.operationId); put("source", op.sourceId); put("kind", op.kind); put("hash", op.requestHash); put("receipt", db.financeDao().receipt(b, op.operationId)?.payload ?: "")
                    }) } })
                }.toString())
            }
        } finally { compose.runOnUiThread { store.clear() }; db.close(); if (input == null) context.deleteDatabase(name) }
    }
}
