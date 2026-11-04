package id.lame.app.owner

import android.os.Build
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import id.lame.app.LameApplication
import id.lame.app.MainActivity
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.delay
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.first
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.rules.TestName
import org.junit.Rule
import org.junit.Test
import java.io.File
import java.security.KeyStore
import java.security.MessageDigest

/** Opt-in physical acceptance. Old installation is audited only; all enrollment
 * and UI writes require a distinct Android UID and the authorized fixture ID.
 * Credentials arrive in runner memory, never in evidence or failure messages. */
class PhysicalOwnerPilotTest {
    @get:Rule val compose = createEmptyComposeRule()
    @get:Rule val testName = TestName()
    private val phase get() = if (args.getString("a3.physical") == "true") "a3" else if (args.getString("a26.physical") == "true") "a26" else "a25"
    private val pilotPackage get() = if (phase=="a3") "id.lame.app.a3owner.debug" else "id.lame.app.$phase.debug"
    private val initialPayable get() = if(phase=="a3") 1004L else 1000L
    private fun argument(key: String) = args.getString("$phase.$key")
    private fun label(value: String) = value.replace("A25", phase.uppercase())
    @Before fun restrictA26ToAuthorizedStages() {
        if (phase == "a3") check(testName.methodName in setOf(
            "enrollIndependentDisposableOwnerGrants", "purchaseFromAcceptedWeighingThroughRealCompose",
            "recoverOriginalPurchaseAfterRestartAndReplay", "financeIntentThroughRealComposeWhileOffline",
            "committedPaymentWithResponseLostRemainsUnacknowledged", "recoverOriginalFinanceOperationAfterRestart",
            "advanceAndApplicationThroughRealCompose", "foreignTenantRejectedByRealApi",
            "integratedOwnerOverviewAndDailyThroughCompose", "largeFontPopupBackAndNavigation",
            "offlineDailyNeverClaimsLoadedOrClosed", "primeIntegratedFinanceAndOwnerCache"
        )) { "A3 stage not authorized" }
        if (phase == "a26") check(testName.methodName in setOf(
            "enrollA26ReadAndPurchaseGrants", "weighingSourceThroughRealOwnerCompose",
            "resumeExistingWeighingThroughCompose", "purchaseFromAcceptedWeighingThroughRealCompose",
            "recoverOriginalPurchaseAfterRestartAndReplay", "largeFontPopupBackAndNavigation",
            "offlineDailyNeverClaimsLoadedOrClosed"
        )) { "A26 does not authorize Finance/Inventory writes or Sales" }
    }
    private val instrumentation get() = InstrumentationRegistry.getInstrumentation()
    private val args get() = InstrumentationRegistry.getArguments()
    private val context get() = instrumentation.targetContext
    private val container get() = (context.applicationContext as LameApplication).container
    private lateinit var activity: MainActivity
    private fun physical() {
        assumeTrue(argument("physical") == "true")
        check(Build.HARDWARE !in setOf("ranchu", "goldfish") && !Build.FINGERPRINT.contains("generic"))
    }
    private fun isolated(): String {
        physical()
        check(context.packageName == pilotPackage) { "Separate disposable UID required" }
        return requireNotNull(argument("business")).also { check(it.length == 36) }
    }
    private fun evidence(name: String, result: JSONObject) {
        File(context.filesDir, "$phase-evidence").also { it.mkdirs() }
            .resolve("$name.json").writeText(result.toString(2))
    }
    @Test fun auditExistingInstallationWithoutChangingEnrollment() = runBlocking {
        physical(); check(context.packageName == "id.lame.app.debug")
        val db = container.database
        val w = db.weighingDao().workspace()
        val grants = OwnerAccess(db).all()
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        val aliases = listOf("weighing", "purchase", "finance", "inventory", "sales")
        val keys = JSONObject()
        aliases.forEach { keys.put(it, store.containsAlias("lame_${it}_device")) }
        val canReadWeighing = if (keys.getBoolean("weighing")) container.deviceCredentials.read() != null else false
        val tables = JSONObject()
        val sql = db.openHelper.readableDatabase
        sql.query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name").use { rows ->
            while (rows.moveToNext()) {
                val table = rows.getString(0)
                check(table.matches(Regex("[A-Za-z0-9_]+")))
                sql.query("SELECT COUNT(*) FROM \"$table\"").use { count -> count.moveToFirst(); tables.put(table, count.getLong(0)) }
            }
        }
        fun hash(value: String) = MessageDigest.getInstance("SHA-256").digest(value.toByteArray())
            .joinToString("") { "%02x".format(it) }
        evidence("original-audit", JSONObject().put("model", Build.MODEL).put("api", Build.VERSION.SDK_INT)
            .put("workspace_present", w != null).put("workspace_identity_sha256", w?.let { hash("${it.businessId}|${it.userId}|${it.deviceId}") })
            .put("keystore_aliases", keys).put("weighing_decryptable", canReadWeighing)
            .put("module_grant_count", grants.size).put("eligible_owner_grant_count", grants.count { it.remaining(System.currentTimeMillis()) > 0 })
            .put("table_counts", tables))
    }
    @Test fun enrollIndependentDisposableOwnerGrants() = runBlocking {
        val b = isolated()
        // Production enrollment verifies each independent capability response
        // before caching metadata and encrypting its own bearer in Keystore.
        check(container.database.weighingDao().workspace() == null)
        check(OwnerAccess(container.database).all().isEmpty()) { "Never replace enrollment" }
        assertEquals(b, container.enrollPurchase(requireNotNull(argument("purchase"))))
        assertEquals(b, container.enrollFinance(requireNotNull(argument("finance"))))
        assertEquals(b, container.enrollInventory(requireNotNull(argument("inventory"))))
        assertEquals(b, container.enrollSales(requireNotNull(argument("sales"))))
        val grants = OwnerAccess(container.database).all()
        check(grants.size == 4 && grants.all { it.identity.business == b && it.role == "OWNER" })
        check(grants.map { it.device }.distinct().size == 4)
        check(grants.map { it.identity.actor }.distinct().size == 1)
        check(grants.all { it.remaining(System.currentTimeMillis()) in 1..7_200_000 })
        evidence("disposable-enrollment", JSONObject().put("independent_grants", 4).put("role", "OWNER")
            .put("same_actor_tenant", true).put("maximum_hours", 2).put("weighing_workspace_created", false))
    }
    @Test fun enrollA26ReadAndPurchaseGrants() = runBlocking {
        assumeTrue(phase == "a26")
        val b = isolated()
        check(container.database.weighingDao().workspace() == null)
        check(OwnerAccess(container.database).all().isEmpty()) { "Never replace enrollment" }
        assertEquals(b, container.enrollPurchase(requireNotNull(argument("purchase"))))
        assertEquals(b, container.enrollFinance(requireNotNull(argument("finance"))))
        assertEquals(b, container.enrollInventory(requireNotNull(argument("inventory"))))
        val grants = OwnerAccess(container.database).all()
        check(grants.size == 3 && grants.all { it.identity.business == b && it.role == "OWNER" })
        check(grants.map { it.device }.distinct().size == 3 && grants.map { it.identity.actor }.distinct().size == 1)
        check(grants.all { it.remaining(System.currentTimeMillis()) in 1..7_200_000 })
        check(grants.single { it.module == "finance" }.scopes == setOf("finance.read"))
        check(grants.single { it.module == "inventory" }.scopes == setOf("inventory.read"))
        check(container.database.salesDao().contexts().isEmpty())
        evidence("disposable-enrollment", JSONObject().put("independent_grants",3).put("role","OWNER")
            .put("finance_scope","finance.read").put("inventory_scope","inventory.read")
            .put("sales_grants",0).put("maximum_hours",2).put("same_actor_tenant",true))
    }
    private fun launchActivityOnly() {
        isolated()
        instrumentation.uiAutomation.executeShellCommand("am start -a android.intent.action.MAIN -c android.intent.category.LAUNCHER -n ${context.packageName}/id.lame.app.MainActivity")
            .use { java.io.FileInputStream(it.fileDescriptor).readBytes() }
        compose.waitUntil(30_000) {
            var resumed = false
            instrumentation.runOnMainSync {
                ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).filterIsInstance<MainActivity>()
                    .firstOrNull()?.let { activity=it;resumed=true }
            }
            resumed
        }
    }
    private fun launch() {
        launchActivityOnly()
        waitText("Perbarui ringkasan")
        val owner=androidx.lifecycle.ViewModelProvider(activity)[OwnerViewModel::class.java]
        repeat(8) {
            compose.waitUntil(30_000){!owner.state.value.busy}
            if(owner.state.value.view.overview==null) click("Perbarui ringkasan")
        }
        compose.waitUntil(30_000){!owner.state.value.busy}
        check(owner.state.value.view.overview!=null) { "No verified owner snapshot after explicit UI refresh" }
    }
    private fun waitText(text: String) {
        if(runCatching { compose.onAllNodesWithText(text).fetchSemanticsNodes().isEmpty() }.getOrDefault(false) &&
            runCatching { compose.onAllNodes(hasScrollToNodeAction()).fetchSemanticsNodes().size }.getOrDefault(0)==1) {
            // Lazy items beyond the viewport have no semantics node yet. This
            // is normal at 160% fonts; find them through the list's scroll API.
            runCatching { compose.onNode(hasScrollToNodeAction()).performScrollToNode(hasText(text)) }
        }
        try { compose.waitUntil(30_000) { runCatching { compose.onAllNodesWithText(text).fetchSemanticsNodes().isNotEmpty() }.getOrDefault(false) } }
        catch(e: Throwable) {
            if(context.packageName == pilotPackage) {
                evidence("ui-timeout",JSONObject().put("expected",text).put("semantics",compose.onRoot(useUnmergedTree=true).printToString()))
                shot("timeout")
            }
            throw e
        }
    }
    private fun click(text: String) {
        if(context.packageName == pilotPackage) evidence("ui-step",JSONObject().put("click",text))
        waitText(text)
        compose.onNodeWithText(text).let { if (!it.isDisplayed()) it.performScrollTo(); it.assertIsEnabled().performClick() }
        compose.waitForIdle()
    }
    private fun nav(text: String) {
        compose.onAllNodes(hasText(text) and hasClickAction()).onLast().let { if(!it.isDisplayed()) it.performScrollTo();it.performClick() };compose.waitForIdle()
    }
    private fun financeModel(b:String) = androidx.lifecycle.ViewModelProvider(activity)["finance-$b",id.lame.app.finance.ui.FinanceViewModel::class.java]
    private fun shot(name: String) {
        compose.waitForIdle()
        captureA2("$phase-$name") // Existing focused-window/nonblank-frame guard.
    }
    @Test fun realOwnerReadNavigation() = runBlocking {
        val b = isolated()
        val identity = container.ownerRepository.identities().single()
        check(identity.business == b)
        // Application startup schedules real workers, which refresh capability
        // metadata. Wait for those writes, never waive the repository's binding
        // recheck when a grant changes during an HTTP request.
        var previous = OwnerAccess(container.database).all()
        var stable = 0
        repeat(30) {
            if(stable < 3) {
                delay(500)
                val next = OwnerAccess(container.database).all()
                stable = if(next == previous) stable + 1 else 0
                previous = next
            }
        }
        check(stable >= 3) { "Workers did not settle capability metadata" }
        check(previous.none { it.blocked }) { "Server rejected an independent grant" }
        val initial = container.ownerRepository.cached(identity)
        var online = container.ownerRepository.refresh(identity)
        val firstKnowledge=online.knowledge
        // A background capability refresh is allowed to invalidate an in-flight
        // snapshot. Explicitly retry the read, retaining every access check.
        repeat(8) {
            if(online.knowledge != "AVAILABLE") {
                check(online.overview==null)
                check(OwnerAccess(container.database).all().none { it.blocked }) { "Server rejected an independent grant" }
                delay(500);online=container.ownerRepository.refresh(identity)
            }
        }
        evidence("read-probe",JSONObject().put("knowledge",online.knowledge).put("initial_knowledge",firstKnowledge).put("problem",online.problem))
        check(online.knowledge == "AVAILABLE" && online.overview != null) { "Owner read: ${online.knowledge}/${online.problem}" }
        check(online.overview!!.sections.size == 6)
        check(online.overview!!.sections.values.all { it.status in setOf("AVAILABLE", "INACTIVE") })
        // Fetch with the real independently authorized transport as a diagnostic;
        // the screen's refresh is still exercised below, not replaced by a fake.
        container.financeRepository.refreshSuppliers(b,container.financeTransport)
        launch(); waitText("Ringkasan Operasional"); shot("owner-home")
        nav("Transaksi"); waitText("Pembelian"); shot("transactions")
        nav("Saldo"); waitText("Keuangan Pemasok"); shot("balances")
        click("Lihat detail Keuangan Pemasok"); waitText("Keuangan pemasok")
        val fm=financeModel(b)
        compose.waitUntil(15_000) { !fm.state.value.busy }
        click("Perbarui pemasok dan saldo")
        compose.waitUntil(30_000) { !fm.state.value.busy && fm.state.value.message!=null }
        waitText(label("Pemasok A25 Uji"))
        click(label("Pemasok A25 Uji"))
        compose.waitUntil(15_000) { !fm.state.value.busy }
        evidence("finance-navigation",JSONObject().put("route",fm.state.value.route).put("detail",fm.state.value.workspace?.detail!=null)
            .put("position",fm.state.value.workspace?.detail?.position!=null).put("error",fm.state.value.error))
        shot("finance-navigation");waitText("Posisi bersih"); shot("supplier-detail")
        instrumentation.uiAutomation.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_BACK)
        compose.waitForIdle()
        instrumentation.uiAutomation.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_BACK)
        compose.waitForIdle()
        nav("Stok"); waitText("Stok terakhir diketahui"); shot("stock")
        click("Lihat detail Stok"); waitText("Perbarui stok dan katalog")
        click("Perbarui stok dan katalog");waitText("Wortel A25 Uji · Campur A25 Uji");shot("stock-module")
        instrumentation.uiAutomation.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_BACK)
        compose.waitForIdle()
        nav("Transaksi");click("Lihat detail Penjualan");waitText("Penjualan dan Piutang");shot("sales-inactive")
        instrumentation.uiAutomation.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_BACK);compose.waitForIdle()
        nav("Laporan"); click("Laporan Harian"); click("Muat laporan"); waitText("Laporan berhasil dimuat"); shot("daily")
        click("Pemeriksaan Akhir Hari");waitText("Kembali ke laporan");shot("closing-readonly")
        evidence("read-navigation", JSONObject().put("initial_knowledge", initial.knowledge)
            .put("observed_at", online.overview!!.observed).put("sections", JSONArray(online.overview!!.sections.keys))
            .put("real_http_postgresql", true))
    }
    @Test fun financeIntentThroughRealComposeWhileOffline() = runBlocking {
        val b = isolated()
        launch(); waitText("Ringkasan Operasional"); nav("Saldo")
        click("Lihat detail Keuangan Pemasok"); waitText("Keuangan pemasok")
        val fm=financeModel(b);compose.waitUntil(15_000){!fm.state.value.busy}
        click(label("Pemasok A25 Uji")); waitText("Posisi bersih")
        compose.waitUntil(15_000){!fm.state.value.busy}
        click("Catat pembayaran")
        compose.waitUntil(15_000){fm.state.value.form!=null && !fm.state.value.busy}
        compose.onNodeWithContentDescription("Nominal Rupiah").performScrollTo().performClick().performTextReplacement("200")
        compose.waitUntil(15_000){fm.state.value.form?.amount=="200" && !fm.state.value.busy}
        compose.onNodeWithContentDescription("Alasan pencatatan").performScrollTo().performTextReplacement("Pembayaran sebagian disposable A25")
        compose.waitUntil(15_000){fm.state.value.form?.reason=="Pembayaran sebagian disposable A25" && !fm.state.value.busy}
        click("Review catatan"); waitText("Periksa sebelum menyimpan"); shot("payment-review")
        compose.onNodeWithText("Konfirmasi dan simpan").performScrollTo().performTouchInput { doubleClick() }
        waitText("Menunggu pengiriman"); shot("payment-offline")
        val rows = container.database.financeDao().operations(b)
        check(rows.size == 1)
        check(rows.single().amount == 200L)
        val q = container.database.financeDao().outbox(b).single()
        check(q.state != "ACKNOWLEDGED")
        check(container.database.financeDao().receipt(b, q.operationId) == null)
        check(container.financeRepository.position(b, rows.single().supplierId)!!.payable == initialPayable)
        evidence("offline-payment", JSONObject().put("operation_id",rows.single().operationId)
            .put("source_id",rows.single().sourceId).put("amount",200).put("state",q.state)
            .put("receipt_present",false).put("last_known_payable",initialPayable))
    }
    @Test fun recoverOriginalFinanceOperationAfterRestart() = runBlocking {
        val b = isolated()
        val dao = container.database.financeDao()
        val original = dao.operations(b).single()
        val saved = JSONObject(File(context.filesDir,"$phase-evidence/offline-payment.json").readText())
        check(saved.getString("operation_id") == original.operationId && saved.getString("source_id") == original.sourceId)
        kotlinx.coroutines.coroutineScope {
            val first=asyncFlush(); val second=asyncFlush();first.await();second.await()
        }
        val after = dao.operations(b).single()
        check(original == after)
        check(dao.outbox(b).single().state == "ACKNOWLEDGED")
        check(dao.receipt(b,original.operationId) != null)
        container.financeRepository.refresh(b,original.supplierId,container.financeTransport)
        check(container.financeRepository.position(b,original.supplierId)!!.payable == initialPayable-200L)
        evidence("recovered-payment",JSONObject().put("operation_id",original.operationId)
            .put("source_id",original.sourceId).put("same_intent",true).put("receipt_present",true).put("payable",initialPayable-200L))
    }
    private fun kotlinx.coroutines.CoroutineScope.asyncFlush() = async { container.financeSync.flush() }
    @Test fun committedPaymentWithResponseLostRemainsUnacknowledged() = runBlocking {
        val b = isolated()
        container.financeSync.flush()
        val dao = container.database.financeDao()
        val original = dao.operations(b).single()
        check(dao.outbox(b).single().state != "ACKNOWLEDGED")
        check(dao.receipt(b,original.operationId) == null)
        check(container.financeRepository.position(b,original.supplierId)!!.payable == initialPayable)
        evidence("response-lost",JSONObject().put("operation_id",original.operationId)
            .put("receipt_present",false).put("cached_payable",initialPayable))
    }
    @Test fun advanceAndApplicationThroughRealCompose() = runBlocking {
        val b=isolated();launch();waitText("Ringkasan Operasional");nav("Saldo")
        click("Lihat detail Keuangan Pemasok");waitText("Keuangan pemasok")
        val fm=financeModel(b);compose.waitUntil(15_000){!fm.state.value.busy}
        click(label("Pemasok A25 Uji"));waitText("Posisi bersih")
        compose.waitUntil(15_000){!fm.state.value.busy}
        click("Lanjutkan catatan tersimpan");click("Selesai melihat catatan")
        compose.waitUntil(15_000){fm.state.value.form==null && !fm.state.value.busy}
        fun fill(amount:String,reason:String) {
            compose.onNodeWithContentDescription("Nominal Rupiah").performScrollTo().performTextReplacement(amount)
            compose.waitUntil(15_000){fm.state.value.form?.amount==amount && !fm.state.value.busy}
            compose.onNodeWithContentDescription("Alasan pencatatan").performScrollTo().performClick().performTextReplacement(reason)
            compose.waitUntil(15_000){fm.state.value.form?.reason==reason && !fm.state.value.busy}
            compose.onNodeWithText("Review catatan").performScrollTo().assertIsDisplayed();shot("finance-keyboard-large")
            click("Review catatan");waitText("Periksa sebelum menyimpan");click("Konfirmasi dan simpan")
            compose.waitUntil(15_000){fm.state.value.form?.stage=="SAVED"}
        }
        click("Catat kasbon");compose.waitUntil(15_000){fm.state.value.form?.kind=="ADVANCE" && !fm.state.value.busy}
        fill("150","Kasbon disposable A25")
        container.financeSync.flush()
        check(container.database.financeDao().outbox(b).all{it.state=="ACKNOWLEDGED"})
        click("Selesai melihat catatan");compose.waitUntil(15_000){!fm.state.value.busy && fm.state.value.form==null}
        click("Perbarui rincian");compose.waitUntil(30_000){!fm.state.value.busy && fm.state.value.workspace?.detail?.position?.advance==150L}
        click("Gunakan kasbon");compose.waitUntil(15_000){fm.state.value.form?.kind=="ADVANCE_APPLICATION" && !fm.state.value.busy}
        compose.onNode(hasText("Kasbon baru ",substring=true) and hasClickAction()).performScrollTo().performClick()
        compose.waitUntil(15_000){!fm.state.value.form?.advanceSource.isNullOrBlank()}
        fill("100","Penerapan kasbon disposable A25");container.financeSync.flush()
        val dao=container.database.financeDao();val rows=dao.operations(b)
        check(rows.size==3 && dao.outbox(b).all{it.state=="ACKNOWLEDGED"})
        container.financeRepository.refresh(b,rows.first().supplierId,container.financeTransport)
        val position=container.financeRepository.position(b,rows.first().supplierId)!!
        check(position.payable==initialPayable-300L && position.advance==50L && position.net==initialPayable-350L)
        shot("advance-accepted")
        evidence("advance-application",JSONObject().put("operations",3).put("payable",initialPayable-300L).put("advance",50).put("net",initialPayable-350L))
    }
    @Test fun shrinkageThroughRealCompose() = runBlocking {
        val b=isolated();launch();waitText("Ringkasan Operasional");nav("Stok")
        click("Lihat detail Stok");waitText("Perbarui stok dan katalog")
        val model=androidx.lifecycle.ViewModelProvider(activity)["inventory-$b",id.lame.app.inventory.ui.InventoryViewModel::class.java]
        compose.waitUntil(15_000){!model.state.value.busy}
        click("Perbarui stok dan katalog");compose.waitUntil(30_000){!model.state.value.busy && model.state.value.workspace?.snapshot!=null}
        click("Wortel A25 Uji · Campur A25 Uji");waitText("Riwayat perubahan stok")
        click("Catat susut");compose.waitUntil(15_000){model.state.value.form!=null && !model.state.value.busy}
        click("Pilih Komoditas");click(label("Wortel A25 Uji"));compose.waitUntil(15_000){model.state.value.form?.commodityId?.isNotBlank()==true && !model.state.value.busy}
        click("Pilih Grade sumber");click(label("Campur A25 Uji"));compose.waitUntil(15_000){model.state.value.form?.sourceGradeId?.isNotBlank()==true && !model.state.value.busy}
        compose.onNodeWithContentDescription("Berat hilang (kg)").performScrollTo().performClick().performTextReplacement("0,123")
        compose.waitUntil(15_000){model.state.value.form?.inputKg=="0,123"}
        compose.onNodeWithContentDescription("Alasan").performScrollTo().performTextReplacement("Rusak disposable A25")
        compose.waitUntil(15_000){model.state.value.form?.reason=="Rusak disposable A25"}
        click("Review catatan");waitText("Periksa sebelum menyimpan");shot("shrinkage-review")
        click("Konfirmasi dan simpan");compose.waitUntil(15_000){model.state.value.form?.stage=="SAVED"}
        container.inventorySync.flush()
        val dao=container.database.inventoryDao()
        check(dao.outbox(b).size==1 && dao.outbox(b).single().state=="ACKNOWLEDGED")
        check(dao.receipt(b,dao.outbox(b).single().operationId)!=null)
        shot("shrinkage-accepted")
        evidence("shrinkage",JSONObject().put("grams",123).put("operations",1).put("receipt_present",true))
    }
    @Test fun weighingSourceThroughRealOwnerCompose() = runBlocking {
        val b=isolated();val dao=container.database.weighingDao()
        check(dao.workspace()==null && dao.sessionsFlow(b).first().isEmpty()) { "Never replace a source or workspace" }
        // The real bootstrap authorizes this newly provisioned OWNER device.
        // Enrollment uses production boundaries, not raw Room fixture inserts.
        val auth=container.purchaseCredentials.authorization(b)
        val workspace=container.weighingApi.bootstrap(auth)
        check(workspace.businessId==b)
        container.weighingRepository.enroll(workspace)
        container.deviceCredentials.save(auth.removePrefix("Bearer "))
        container.weighingSync.flush()
        launch();waitText("Ringkasan Operasional");nav("Transaksi");nav("Timbang");click("Lihat detail Timbang")
        waitText("Selamat bekerja")
        val model=androidx.lifecycle.ViewModelProvider(activity)[id.lame.app.weighing.ui.WeighingViewModel::class.java]
        compose.waitUntil(15_000){model.state.value.ready}
        click("Mulai sesi baru");click(label("Pemasok A25 Uji"))
        click("Pilih Komoditas");click(label("Wortel A25 Uji"));click("Pilih Grade");click(label("Campur A25 Uji"))
        click("Mulai timbang");waitText("Simpan")
        listOf("0,500","0,503","0,010").forEachIndexed { index,kg ->
            compose.waitUntil(15_000){!model.busy.value}
            compose.onNodeWithContentDescription("Berat bruto (kg)").performScrollTo().performTextReplacement(kg)
            click("Simpan");compose.waitUntil(15_000){model.state.value.entries.size==index+1 && !model.busy.value}
        }
        finishExistingWeighingSource(b,model)
    }
    private suspend fun finishExistingWeighingSource(b:String,model:id.lame.app.weighing.ui.WeighingViewModel) {
        check(model.state.value.entries.size==3 && model.state.value.corrections.isEmpty())
        if(Build.VERSION.SDK_INT>=30 && activity.window.decorView.rootWindowInsets.isVisible(android.view.WindowInsets.Type.ime())) {
            instrumentation.uiAutomation.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_BACK)
            compose.waitUntil(15_000){!activity.window.decorView.rootWindowInsets.isVisible(android.view.WindowInsets.Type.ime())}
        }
        // At large fonts a partly visible node can have its tap center clipped.
        // Scroll the complete Undo control into view before injecting the tap.
        compose.onNodeWithText("Undo").performScrollTo().assertIsDisplayed()
        shot("undo-control-large");compose.onNodeWithText("Undo").performClick()
        compose.waitUntil(15_000){!model.busy.value && (model.state.value.corrections.size==1 || model.error.value!=null)}
        check(model.error.value==null) { model.error.value.orEmpty() }
        check(model.state.value.corrections.size==1)
        check(id.lame.app.weighing.domain.totals(model.state.value.entries(model.state.value.sessions.single().id)).net==1003L)
        click("Review");click("Selesaikan timbang");click("Ya, selesai")
        compose.waitUntil(15_000){model.state.value.sessions.single().state=="FINALIZED" && !model.busy.value}
        check(model.error.value==null)
        container.weighingSync.flush()
        check(container.database.weighingDao().outbox(b).all{it.state=="ACKNOWLEDGED"})
        check(container.database.purchaseDao().purchases(b).isEmpty())
        shot("weighing-finalized")
        evidence("weighing-source",JSONObject().put("session",model.state.value.sessions.single().id)
            .put("original_entries",3).put("cancellations",1).put("effective_grams",1003).put("purchase_automatically_created",false))
    }
    @Test fun resumeExistingWeighingThroughCompose() = runBlocking {
        val b=isolated();val dao=container.database.weighingDao()
        check(dao.workspace()?.businessId==b)
        val s=dao.sessionsFlow(b).first().single()
        check(s.state=="IN_PROGRESS" && dao.entries(b,s.id).map{it.netWeightGrams}==listOf(500L,503L,10L))
        check(dao.corrections(b,s.id).isEmpty()) { "Do not repeat an existing correction" }
        launch();waitText("Ringkasan Operasional");nav("Transaksi");nav("Timbang");click("Lihat detail Timbang")
        waitText("Selamat bekerja");click("Lanjutkan sesi terakhir");waitText("Simpan")
        val model=androidx.lifecycle.ViewModelProvider(activity)[id.lame.app.weighing.ui.WeighingViewModel::class.java]
        compose.waitUntil(15_000){model.state.value.sessions.size==1 && model.state.value.entries.size==3 && !model.busy.value}
        check(model.state.value.sessions.single().id==s.id)
        finishExistingWeighingSource(b,model)
    }
    @Test fun purchaseFromAcceptedWeighingThroughRealCompose() = runBlocking {
        val b=isolated();check(container.database.purchaseDao().purchases(b).isEmpty())
        launch();waitText("Ringkasan Operasional");nav("Transaksi");click("Lihat detail Pembelian")
        waitText("Perbarui daftar dari server")
        val model=androidx.lifecycle.ViewModelProvider(activity)["purchase-$b",id.lame.app.purchase.ui.PurchaseViewModel::class.java]
        compose.waitUntil(15_000){!model.state.value.busy}
        click("Perbarui daftar dari server");compose.waitUntil(30_000){!model.state.value.busy && model.state.value.sources.size==1}
        click(label("Unduh rincian Pemasok A25 Uji"));compose.waitUntil(30_000){!model.state.value.busy && model.state.value.sources.single().cached!=null}
        click(label("Buat pembelian Pemasok A25 Uji"));compose.waitUntil(15_000){!model.state.value.busy && model.state.value.workspace!=null}
        click("Kelompokkan kemasan menurut komoditas dan grade")
        compose.waitUntil(15_000){!model.state.value.busy && model.state.value.workspace!!.lines.size==1}
        val label=model.state.value.workspace!!.lines.single().segment.label
        click("Atur harga $label")
        compose.onNodeWithContentDescription("Harga Rupiah per kg").performScrollTo().performTextReplacement("1001")
        compose.onNodeWithContentDescription("Alasan harga / perubahan").performScrollTo().performTextReplacement("Kesepakatan disposable A25")
        compose.onNode(hasText("Harga sementara dipilih",substring=true) and hasClickAction()).performScrollTo().performClick()
        click("Simpan harga");compose.waitUntil(15_000){!model.state.value.busy && model.state.value.workspace!!.lines.single().price?.status=="FINAL"}
        click("Kembali ke rincian");click("Tinjau pembelian");click("Periksa dan simpan tinjauan")
        compose.waitUntil(15_000){!model.state.value.busy && model.state.value.workspace!!.reviewed}
        compose.onNode(hasText("Saya menyetujui pembelian",substring=true) and hasClickAction()).performScrollTo().performClick()
        shot("purchase-review");click("Finalkan pembelian")
        compose.waitUntil(15_000){!model.state.value.busy && model.state.value.workspace!!.finalized}
        container.purchaseSync.flush()
        if (phase in setOf("a26","a3") && argument("expect_post_loss") == "true") {
            val dao=container.database.purchaseDao()
            val w=model.state.value.workspace!!
            val final=dao.outbox(b).single { JSONObject(it.payload).getString("kind")=="purchase.finalize" }
            check(w.net==1003L && w.total==1004L && w.lines.single().entries.size==2)
            check(dao.operation(b,final.operationId)!!.state!="ACKNOWLEDGED")
            check(dao.receipt(b,final.operationId)==null)
            check(dao.purchase(b,w.purchase.id)!!.acceptedRevision<final.revision)
            evidence("purchase-response-lost",JSONObject().put("purchase",w.purchase.id).put("session",w.purchase.sessionId)
                .put("operation_id",final.operationId).put("request_hash",final.requestHash)
                .put("intent_hash",final.intentHash).put("grams",1003).put("total_rupiah",1004)
                .put("receipt_present",false))
            shot("purchase-awaiting-receipt")
            return@runBlocking
        }
        compose.waitUntil(30_000){model.state.value.workspace!!.purchase.syncState=="SYNCED"}
        val w=model.state.value.workspace!!
        check(w.net==1003L && w.total==1004L && w.lines.single().entries.size==2)
        check(model.state.value.error==null)
        shot("purchase-accepted")
        evidence("purchase-final",JSONObject().put("purchase",w.purchase.id).put("session",w.purchase.sessionId)
            .put("grams",1003).put("total_rupiah",1004).put("accepted_revision",w.purchase.acceptedRevision))
    }
    @Test fun recoverOriginalPurchaseAfterRestartAndReplay() = runBlocking {
        assumeTrue(phase in setOf("a26","a3"))
        val b=isolated();val dao=container.database.purchaseDao()
        val saved=JSONObject(File(context.filesDir,"$phase-evidence/purchase-response-lost.json").readText())
        val original=dao.operation(b,saved.getString("operation_id"))!!
        check(original.requestHash==saved.getString("request_hash") && original.intentHash==saved.getString("intent_hash"))
        val before=dao.outbox(b).map { it.operationId to it.payload }
        kotlinx.coroutines.coroutineScope {
            val first=async { container.purchaseSync.flush() };val second=async { container.purchaseSync.flush() }
            first.await();second.await()
        }
        check(dao.outbox(b).all { it.state=="ACKNOWLEDGED" })
        check(dao.outbox(b).map { it.operationId to it.payload }==before)
        val receipt=id.lame.app.purchase.sync.purchaseJson.decodeFromString<id.lame.app.purchase.sync.PurchaseReceipt>(dao.receipt(b,original.operationId)!!.receipt)
        check(receipt.operationId==original.operationId && receipt.state=="FINALIZED" && receipt.grandTotalRupiah==1004L)
        check(receipt==container.purchaseTransport.send(b,original.payload))
        val purchase=dao.purchase(b,original.purchaseId)!!
        check(purchase.syncState=="SYNCED" && purchase.acceptedRevision==purchase.revision)
        val versions=dao.history(b,purchase.id)
        check(versions.size==1 && versions.single().total==1004L && versions.single().operationId==original.operationId)
        evidence("purchase-recovered",JSONObject().put("operation_id",original.operationId)
            .put("commercial_version_id",receipt.commercialVersionId).put("receipt_revision",receipt.revision)
            .put("accepted_at",receipt.acceptedAt).put("same_exact_intent",true).put("same_replayed_receipt",true)
            .put("total_rupiah",1004).put("local_versions",1))
        launch();nav("Transaksi");click("Lihat detail Pembelian");waitText("Pembelian")
        shot("purchase-recovered-list")
    }
    @Test fun foreignTenantRejectedByRealApi() = runBlocking {
        val b=isolated();val foreign=requireNotNull(argument("foreign"))
        check(foreign!=b && foreign.length==36)
        val dao=container.database.financeDao();val before=dao.operations(b)
        val original=before.first { it.kind=="PAYMENT" }
        val forged=JSONObject(original.payload).put("business_id",foreign).toString()
        try { container.financeTransport.send(b,forged);fail("Foreign tenant write must be rejected") }
        catch(e:retrofit2.HttpException) {
            check(e.code()==403)
            val body=e.response()?.errorBody()?.string().orEmpty()
            check(!body.contains(foreign) && !body.contains(original.supplierId))
        }
        check(dao.operations(b)==before)
        evidence("tenant-isolation",JSONObject().put("foreign_write_http",403).put("response_sanitized",true).put("local_intents_unchanged",true))
    }
    @Test fun largeFontPopupBackAndNavigation() = runBlocking {
        isolated();launch();waitText("Beranda Pemilik");shot("owner-large")
        compose.onNodeWithContentDescription("Tentang").performClick();waitText("Tentang ringkasan")
        val identity=container.ownerRepository.identities().single()
        compose.onNodeWithText("Usaha ${identity.business}\nPengguna ${identity.actor}").performScrollTo().assertIsDisplayed()
        compose.onNodeWithText("Tutup").assertIsDisplayed();shot("popup-large")
        check(instrumentation.uiAutomation.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_BACK))
        compose.waitUntil(10_000){compose.onAllNodesWithText("Tentang ringkasan").fetchSemanticsNodes().isEmpty()}
        compose.onNodeWithText("Tentang ringkasan").assertDoesNotExist()
        nav("Stok");waitText("Stok terakhir diketahui");shot("stock-large")
        nav("Laporan");click("Laporan Harian")
        // Exercise a real IME without changing the date or creating an intent.
        compose.onNodeWithContentDescription("Tanggal (YYYY-MM-DD)").performScrollTo().performClick()
        compose.waitUntil(15_000){activity.window.decorView.rootWindowInsets.isVisible(android.view.WindowInsets.Type.ime())}
        compose.onNodeWithText("Muat laporan").performScrollTo().assertIsDisplayed();shot("daily-keyboard-large")
        check(instrumentation.uiAutomation.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_BACK))
        compose.waitUntil(15_000){!activity.window.decorView.rootWindowInsets.isVisible(android.view.WindowInsets.Type.ime())}
        click("Muat laporan");waitText("Laporan berhasil dimuat");shot("daily-large")
    }
    @Test fun offlineDailyNeverClaimsLoadedOrClosed() = runBlocking {
        isolated();launch();waitText("Data terakhir diketahui")
        nav("Laporan");click("Laporan Harian");click("Muat laporan")
        waitText("Laporan memerlukan koneksi. Tidak ada laporan lama yang ditampilkan.")
        compose.onNodeWithText("Laporan berhasil dimuat").assertDoesNotExist()
        compose.onNodeWithText("Kembali ke laporan").assertDoesNotExist();shot("daily-offline-large")
        evidence("daily-offline",JSONObject().put("cached_report_shown",false).put("financial_close",false))
    }
    @Test fun expiredOwnerGrantsHideCachedFinancialData() = runBlocking {
        val b=isolated();val grants=OwnerAccess(container.database).all()
        check(grants.size==4 && grants.all { it.identity.business==b && it.remaining(System.currentTimeMillis())==0L })
        check(container.ownerRepository.identities().isEmpty())
        val cached=container.ownerRepository.cached(grants.first().identity)
        check(cached.knowledge=="ACCESS_REQUIRED" && cached.overview==null)
        launchActivityOnly()
        waitText("Selamat bekerja")
        compose.onNodeWithText("Beranda Pemilik").assertDoesNotExist()
        compose.onNodeWithText("Saldo").assertDoesNotExist();shot("expired-owner-hidden")
        evidence("expired-access",JSONObject().put("expired_independent_grants",4)
            .put("owner_identities",0).put("cached_financial_overview_shown",false).put("server_expiry_retested",false))
    }
    @Test fun primeIntegratedFinanceAndOwnerCache() = runBlocking {
        assumeTrue(phase=="a3"); val b=isolated()
        container.financeRepository.refreshSuppliers(b,container.financeTransport)
        container.financeRepository.refresh(b,requireNotNull(argument("supplier")),container.financeTransport)
        check(container.financeRepository.position(b,requireNotNull(argument("supplier")))!!.payable==1004L)
        launch();nav("Saldo");click("Lihat detail Keuangan Pemasok");waitText("Keuangan pemasok")
        click(label("Pemasok A25 Uji"));waitText("Posisi bersih");shot("base-purchase-payable")
    }
    @Test fun integratedOwnerOverviewAndDailyThroughCompose() = runBlocking {
        assumeTrue(phase=="a3");val b=isolated();launch()
        val owner=androidx.lifecycle.ViewModelProvider(activity)[OwnerViewModel::class.java]
        val before=owner.state.value.view.overview!!.observed
        click("Perbarui ringkasan")
        // Room invalidation may immediately relabel a successfully fetched
        // snapshot LAST_KNOWN. Prove a new server observation instead of
        // depending on the transient AVAILABLE presentation state.
        compose.waitUntil(30_000){!owner.state.value.busy && owner.state.value.view.overview?.observed?.let{
            id.lame.app.purchase.sync.timestampMillis(it)>id.lame.app.purchase.sync.timestampMillis(before)
        }==true}
        val view=owner.state.value.view.overview!!
        check(view.business==b && view.sections.values.all{it.status=="AVAILABLE"} && view.attention.isEmpty())
        check(view.sections.getValue("supplier_finance").rows!!.single().numbers==mapOf("payable_rupiah" to 704L,"advance_rupiah" to 50L,"net_rupiah" to 654L))
        check(view.sections.getValue("inventory").rows!!.single().numbers.getValue("grams")==500L)
        check(view.sections.getValue("customer_receivables").rows!!.single().numbers.getValue("rupiah")==0L)
        check(view.sections.getValue("purchases").rows!!.single().numbers.getValue("final_rupiah")==1004L)
        check(view.sections.getValue("sales").rows!!.single().numbers.getValue("final_rupiah")==1005L)
        shot("integrated-owner-overview");nav("Saldo");shot("integrated-owner-balances")
        nav("Stok");shot("integrated-owner-stock")
        click("Lihat detail Stok");waitText("Perbarui stok dan katalog")
        val inventory=androidx.lifecycle.ViewModelProvider(activity)["inventory-$b",id.lame.app.inventory.ui.InventoryViewModel::class.java]
        compose.waitUntil(15_000){!inventory.state.value.busy}
        click("Perbarui stok dan katalog")
        compose.waitUntil(30_000){!inventory.state.value.busy && inventory.state.value.workspace?.snapshot!=null}
        val stock=inventory.state.value.workspace!!
        check(stock.stocks.single().grams==500L)
        check(stock.history.associate{it.kind to it.quantityGrams}==mapOf("PURCHASE_IN" to 1003L,"SALE_OUT" to -503L))
        check(stock.scopes==setOf("inventory.read") && stock.operations.isEmpty())
        click("Komoditas A3 A · Grade A3 A");waitText("Riwayat perubahan stok");shot("integrated-inventory-negative-sale-out")
        repeat(2){instrumentation.uiAutomation.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_BACK);compose.waitForIdle()}
        nav("Transaksi");shot("integrated-owner-transactions")
        nav("Laporan");click("Laporan Harian")
        compose.onNodeWithContentDescription("Tanggal (YYYY-MM-DD)").performScrollTo().performTextReplacement(requireNotNull(argument("date")))
        click("Muat laporan");waitText("Laporan berhasil dimuat")
        val identity=container.ownerRepository.identities().single()
        val daily=androidx.lifecycle.ViewModelProvider(activity)["daily-${identity.business}-${identity.actor}",DailyViewModel::class.java]
        val report=requireNotNull(daily.state.value.view.report)
        check(report.business==b && report.timezone=="Asia/Makassar" && report.date==argument("date"))
        check(report.sections.values.all{it.status=="AVAILABLE"} && report.attention.isEmpty())
        fun total(section:String,event:String,amount:Long?,grams:Long?,count:Long=1){
            val t=report.sections.getValue(section).totals.single{it.event==event}
            check(t.rupiah==amount && t.grams==grams && t.count==count){"Unexpected $section/$event: $t"}
        }
        total("purchases","BASE_FINAL",1004,null);total("sales","FINAL",1005,null)
        total("supplier_finance","PAYMENT",200,null);total("supplier_finance","ADVANCE",150,null)
        total("supplier_finance","ADVANCE_APPLICATION",100,null);total("customer_receivables","PAYMENT",1005,null,2)
        total("inventory","PURCHASE_IN",null,1003);total("inventory","SALE_OUT",null,-503)
        check(report.sections.getValue("weighing").events.size==7)
        check(report.sections.getValue("purchases").events.size==6)
        check(report.sections.getValue("inventory").events.size==2)
        check(report.sections.values.flatMap{it.events}.all{it.reference.id.length==36 && it.actor.length==36})
        shot("integrated-daily");click("Pemeriksaan Akhir Hari");waitText("Kembali ke laporan")
        check(daily.state.value.closing && daily.state.value.view.report==report)
        shot("integrated-closing-readonly")
        evidence("integrated-report",JSONObject().put("business",b).put("date",report.date).put("observed_at",report.observed)
            .put("snapshot",report.snapshot).put("overview_observed_at",view.observed).put("overview_snapshot",view.snapshot)
            .put("supplier_payable",704).put("advance",50).put("net_not_cash",654).put("stock_grams",500).put("customer_receivable",0)
            .put("sections",JSONArray().also{list->report.sections.forEach{(key,v)->list.put(JSONObject().put("module",key).put("status",v.status)
                .put("events",JSONArray().also{ev->v.events.forEach{e->ev.put(JSONObject().put("id",e.reference.id).put("source",e.reference.source).put("operation",e.reference.operation).put("actor",e.actor).put("posted",e.posted).put("kind",e.event).put("rupiah",e.rupiah).put("grams",e.grams))}}))}})
            .put("closing_read_only",true).put("offline_other_devices_may_be_missing",true))
    }

}
