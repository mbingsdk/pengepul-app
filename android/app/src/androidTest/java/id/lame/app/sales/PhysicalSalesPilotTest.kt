package id.lame.app.sales

import android.os.Build
import androidx.activity.compose.setContent
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.ViewModelStore
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import id.lame.app.LameApplication
import id.lame.app.MainActivity
import id.lame.app.finance.openFinanceDb
import id.lame.app.owner.OwnerViewModel
import id.lame.app.owner.captureA2
import id.lame.app.sales.data.*
import id.lame.app.sales.sync.*
import id.lame.app.sales.ui.*
import id.lame.app.ui.designsystem.LameTheme
import kotlinx.coroutines.*
import kotlinx.serialization.json.*
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import java.io.File

/** Explicit opt-in, real physical UID, real application/HTTP/Room only.
 * Runner secrets stay in memory. Never runs the emulator fixture's cleanup. */
class PhysicalSalesPilotTest {
    @get:Rule val compose = createEmptyComposeRule()
    private val instrumentation get() = InstrumentationRegistry.getInstrumentation()
    private val args get() = InstrumentationRegistry.getArguments()
    private val context get() = instrumentation.targetContext
    private val container get() = (context.applicationContext as LameApplication).container
    private val repo get() = container.salesRepository
    private val dao get() = container.database.salesDao()
    private lateinit var activity: MainActivity
    private lateinit var model: SalesViewModel
    private val phase get() = if(args.getString("a3.physical")=="true") "a3" else "a27"
    private val opening get() = if(phase=="a3") 0L else 700L
    private val remaining get() = if(phase=="a3") 300L else 1000L
    private val expectedGrams get() = if(phase=="a3") 503L else 1003L
    private fun label(text:String) = text.replace("A27",phase.uppercase())
    private fun arg(key: String) = requireNotNull(args.getString("$phase.$key"))
    private fun isolated(): String {
        assumeTrue(args.getString("$phase.physical") == "true")
        check(if(phase=="a3") context.packageName=="id.lame.app.a3owner.debug" else context.packageName in setOf("id.lame.app.a27.debug","id.lame.app.a27b.debug")) { "Separate A27 UID required" }
        check(Build.HARDWARE !in setOf("ranchu", "goldfish") && !Build.FINGERPRINT.contains("generic"))
        return arg("business").also { check(java.util.UUID.fromString(it).toString() == it) }
    }
    private fun evidence(name: String, value: JSONObject) {
        File(context.filesDir, "$phase-evidence").also { it.mkdirs() }.resolve("$name.json").writeText(value.toString(2))
    }
    private fun shot(name: String) { compose.waitForIdle(); captureA2("$phase-$name") }
    private fun waitText(value: String) {
        val text=label(value)
        if (runCatching { compose.onAllNodesWithText(text).fetchSemanticsNodes().isEmpty() }.getOrDefault(false)) {
            runCatching { compose.onNode(hasScrollToNodeAction()).performScrollToNode(hasText(text)) }
        }
        try { compose.waitUntil(30_000) { runCatching { compose.onAllNodesWithText(text).fetchSemanticsNodes().isNotEmpty() }.getOrDefault(false) } }
        catch (e: Throwable) {
            evidence("timeout", JSONObject().put("expected",text).put("semantics",compose.onRoot(true).printToString()))
            shot("timeout"); throw e
        }
    }
    private fun settled() { compose.waitForIdle(); compose.waitUntil(20_000) { !model.state.value.busy }; compose.waitForIdle() }
    private fun click(value: String) {
        val text=label(value)
        waitText(text)
        compose.onNodeWithText(text).let { if (!it.isDisplayed()) it.performScrollTo(); it.assertIsEnabled().performClick() }
        settled()
    }
    private fun input(label: String, value: String) {
        compose.onNodeWithContentDescription(label).performScrollTo().performClick().performTextReplacement(this.label(value)); settled()
    }
    private fun back() {
        check(instrumentation.uiAutomation.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_BACK))
    }
    private fun hideIme() {
        if (activity.window.decorView.rootWindowInsets.isVisible(android.view.WindowInsets.Type.ime())) {
            back(); compose.waitUntil(15_000) { !activity.window.decorView.rootWindowInsets.isVisible(android.view.WindowInsets.Type.ime()) }
        }
    }
    private fun launchActivity() {
        instrumentation.uiAutomation.executeShellCommand("am start -a android.intent.action.MAIN -c android.intent.category.LAUNCHER -n ${context.packageName}/id.lame.app.MainActivity")
            .use { java.io.FileInputStream(it.fileDescriptor).readBytes() }
        compose.waitUntil(30_000) {
            var found = false
            instrumentation.runOnMainSync {
                ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).filterIsInstance<MainActivity>()
                    .firstOrNull()?.let { activity=it; found=true }
            }; found
        }
    }
    private fun launchSales(b: String, popup: Boolean = false) {
        launchActivity(); waitText("Perbarui ringkasan")
        val owner=ViewModelProvider(activity)[OwnerViewModel::class.java]
        repeat(8) {
            compose.waitUntil(30_000) { !owner.state.value.busy }
            if (owner.state.value.view.overview == null) {
                compose.onNodeWithText("Perbarui ringkasan").performScrollTo().performClick(); compose.waitForIdle()
            }
        }
        compose.waitUntil(30_000) { !owner.state.value.busy }
        check(owner.state.value.view.overview != null) { "No authorized owner snapshot" }
        if (popup) {
            compose.onNodeWithText("Tentang").assertIsDisplayed().performClick();waitText("Tentang ringkasan")
            // The popup's actual identity text remains scrollable at 160%.
            compose.onNodeWithText("Tutup").assertIsDisplayed();shot("owner-popup-160")
            back();compose.waitUntil(10_000) { compose.onAllNodesWithText("Tentang ringkasan").fetchSemanticsNodes().isEmpty() }
        }
        compose.onNode(hasText("Transaksi") and hasClickAction()).performScrollTo().performClick()
        waitText("Lihat detail Penjualan")
        compose.onNodeWithText("Lihat detail Penjualan").performScrollTo().performClick()
        waitText("Penjualan dan Piutang")
        model=ViewModelProvider(activity)["sales-$b",SalesViewModel::class.java]
        compose.waitUntil(20_000) { model.state.value.ready && model.state.value.workspace != null }; settled()
    }
    private suspend fun primeOwnerSnapshot() {
        val identity=container.ownerRepository.identities().single()
        var view=container.ownerRepository.refresh(identity)
        repeat(5) { if (view.overview==null) { delay(200); view=container.ownerRepository.refresh(identity) } }
        check(view.overview!=null)
    }
    private fun confirmDouble() {
        click("Review catatan"); waitText("Periksa sebelum menyimpan")
        compose.onNodeWithText("Konfirmasi dan simpan").performScrollTo().assertIsDisplayed()
            .performTouchInput { doubleClick() }
        settled(); compose.waitUntil(15_000) { model.state.value.form?.stage=="SAVED" }
    }
    private suspend fun dump(name: String, b: String) {
        evidence(name, JSONObject().put("operations",JSONArray().also { list ->
            dao.operations(b).forEach { i -> list.put(JSONObject().put("kind",i.kind).put("operation_id",i.operationId)
                .put("source_id",i.sourceId).put("payload",i.payload).put("request_hash",i.requestHash)
                .put("receipt",dao.receipt(b,i.kind,i.operationId)?.payload)
                .put("state",dao.outbox(b).single { it.kind==i.kind && it.operationId==i.operationId }.state)) }
        }))
    }
    private suspend fun position(b: String) = dao.positions(b).single().rupiah
    private suspend fun customer(b: String) = dao.operations(b).single { it.kind=="CUSTOMER" }.entityId
    private suspend fun sale(b: String) = dao.operations(b).single { it.kind=="DRAFT" }.entityId
    private suspend fun awaitNetwork(name: String) {
        val allow=File(context.filesDir,"$phase-control-$name")
        check(!allow.exists()) { "Do not reuse a completed fault stage" }
        evidence("$name-ready",JSONObject().put("ready",true))
        withTimeout(60_000) { while(!allow.exists()) delay(100) }
    }

    @Test fun enrollIndependentSalesOnly() = runBlocking {
        val b=isolated()
        check(dao.contexts().isEmpty() && container.database.weighingDao().workspace()==null)
        check(container.enrollSales(arg("sales"))==b)
        val access=repo.access.require(b)
        check(access.role=="OWNER" && salesJson.decodeFromString<Set<String>>(access.scopes)==salesScopes)
        check(access.expiresAt-access.serverTime in 1..7_200_000)
        check(container.database.purchaseDao().contexts().isEmpty() && container.database.financeDao().contexts().isEmpty() && container.database.inventoryDao().contexts().isEmpty())
        check(access.inventoryState=="DISABLED" && access.receivableState=="DISABLED")
        evidence("enrollment",JSONObject().put("sales_scopes",JSONArray(salesScopes.toList())).put("other_module_grants",0)
            .put("role","OWNER").put("cutovers_initially_disabled",true).put("unknown_balance_not_zero",true))
    }
    @Test fun inactiveModulePopupAndUnknownBalance() = runBlocking {
        val b=isolated();launchSales(b,popup=true);click("Perbarui pelanggan dan saldo")
        check(model.state.value.workspace!!.positions.isEmpty())
        compose.onNodeWithText("Catat pembayaran pelanggan").performScrollTo().assertIsNotEnabled()
        shot("inactive-sales-only");primeOwnerSnapshot()
    }
    @Test fun prepareIntegratedSalesOffline() = runBlocking {
        assumeTrue(phase=="a3");val b=isolated();launchSales(b)
        click("Perbarui pelanggan dan saldo")
        check(model.state.value.workspace!!.positions.isEmpty())
        check(repo.access.require(b).inventoryState=="ACTIVE" && repo.access.require(b).receivableState=="ACTIVE")
        // Bind the last-known overview to the current independently refreshed
        // module grants before disconnecting; never bypass cache invalidation.
        primeOwnerSnapshot();shot("prepared-empty-customers")
    }
    @Test fun offlineCustomerAndMultiSegmentDraftThroughCompose() = runBlocking {
        val b=isolated();check(dao.operations(b).isEmpty());launchSales(b)
        click("Tambah pelanggan");input("Nama pelanggan","Pelanggan A27 Uji");input("Alamat","Alamat disposable A27")
        input("Alasan","Pelanggan pengujian A27");confirmDouble()
        check(dao.operations(b).size==1);click("Selesai melihat catatan")
        click("Siapkan penjualan Pelanggan A27 Uji")
        (if(phase=="a3") listOf(Triple("A","0,001","500"),Triple("A","0,001","1500"),Triple("A","0,501","2000")) else listOf(Triple("A","0,001","500"),Triple("A","0,001","1500"),Triple("B","1,001","1001"))).forEachIndexed { n,v ->
            if(n>0)click("Tambah segmen")
            click("Pilih Komoditas segmen ${n+1}")
            compose.onAllNodesWithText(label("Komoditas A27 ${v.first}")).onLast().performScrollTo().performClick();settled()
            click("Pilih Grade segmen ${n+1}")
            compose.onAllNodesWithText(label("Grade A27 ${v.first}")).onLast().performScrollTo().performClick();settled()
            input("Berat segmen ${n+1} (kg)",v.second);input("Harga segmen ${n+1} (Rp/kg)",v.third)
        }
        input("Alasan","Penjualan tiga segmen A27")
        compose.onNodeWithText("Review catatan").performScrollTo().assertIsDisplayed();shot("draft-keyboard-160")
        confirmDouble()
        val rows=dao.operations(b);check(rows.size==2 && dao.outbox(b).all { it.state=="PENDING" })
        val draft=rows.single { it.kind=="DRAFT" };val c=salesJson.decodeFromString<SalesCommand>(draft.payload)
        check(c.draft!!.total()==1005L && c.draft.segments.sumOf { it.grams }==expectedGrams)
        check(salesJson.decodeFromString<List<SalesDependency>>(draft.dependencies)==listOf(SalesDependency("CUSTOMER",rows.single { it.kind=="CUSTOMER" }.operationId)))
        check(rows.none { dao.receipt(b,it.kind,it.operationId)!=null })
        shot("offline-draft-saved");dump("offline-draft",b)
    }
    @Test fun synchronizeDraftAndReviewThroughCompose() = runBlocking {
        val b=isolated();container.salesSync.flush();check(dao.outbox(b).all { it.state=="ACKNOWLEDGED" })
        launchSales(b);click("Lanjutkan formulir tersimpan");click("Selesai melihat catatan");click("Perbarui pelanggan dan saldo")
        click("Penjualan ${sale(b).takeLast(8)}");click("Perbarui penjualan")
        check(model.state.value.detail!!.draft.total()==1005L)
        click("Siapkan review server");confirmDouble();container.salesSync.flush()
        compose.waitUntil(15_000) { model.state.value.workspace!!.operations.single { it.intent.kind=="REVIEW" }.receipt!=null }
        val review=dao.operations(b).single { it.kind=="REVIEW" }.let { salesJson.decodeFromString<SalesCommand>(it.payload).review!! }
        val snapshot=salesJson.decodeFromString<SalesReview>(dao.snapshot(b,"REVIEW",review.reviewId)!!.payload)
        check(snapshot.actorId==repo.access.require(b).userId && snapshot.grandTotalRupiah==1005L)
        check(dao.operations(b).size==3 && dao.operations(b).none { it.kind=="FINALIZE" })
        shot("review-accepted-no-final");dump("review-accepted",b)
    }
    @Test fun refreshActivatedFixtureWithoutFinalizing() = runBlocking {
        val b=isolated();launchSales(b);click("Lanjutkan formulir tersimpan");click("Selesai melihat catatan");click("Perbarui pelanggan dan saldo")
        check(position(b)==opening && repo.access.require(b).inventoryState=="ACTIVE" && repo.access.require(b).receivableState=="ACTIVE")
        check(dao.operations(b).none { it.kind=="FINALIZE" });shot("opening-last-known");primeOwnerSnapshot()
    }
    @Test fun offlineFinalConfirmationThroughCompose() = runBlocking {
        val b=isolated();launchSales(b);click("Penjualan ${sale(b).takeLast(8)}")
        click("Siapkan finalisasi");confirmDouble()
        check(position(b)==opening && dao.operations(b).count { it.kind=="FINALIZE" }==1)
        check(dao.outbox(b).single { it.kind=="FINALIZE" }.state=="PENDING")
        shot("offline-final-intent");dump("offline-final",b)
    }
    @Test fun committedFinalResponseLostShowsUnknown() = runBlocking {
        val b=isolated();launchSales(b);click("Lanjutkan formulir tersimpan")
        awaitNetwork("final-loss")
        container.salesSync.flush()
        check(dao.outbox(b).single { it.kind=="FINALIZE" }.state=="UNKNOWN")
        check(dao.receipt(b,"FINALIZE",dao.operations(b).single { it.kind=="FINALIZE" }.operationId)==null)
        check(position(b)==opening);waitText("Menunggu kepastian server");shot("final-unknown");dump("final-response-lost",b)
    }
    private suspend fun recover(b: String, kind: String, cached: Long, name: String) {
        val before=dao.operations(b);val old=dao.history(b,customer(b));
        coroutineScope { List(2) { async(Dispatchers.IO) { SalesSync(container.database,container.salesTransport).flush() } }.awaitAll() }
        check(before==dao.operations(b) && dao.outbox(b).all { it.state=="ACKNOWLEDGED" })
        check(position(b)==cached && dao.history(b,customer(b))==old)
        val operation=before.single { it.kind==kind }
        val receipt=salesJson.decodeFromString<SalesReceipt>(dao.receipt(b,kind,operation.operationId)!!.payload)
        coroutineScope { List(2) { async(Dispatchers.IO) { check(container.salesTransport.send(b,kind,operation.payload)==receipt) } }.awaitAll() }
        launchSales(b);click("Lanjutkan formulir tersimpan");waitText("Diterima server");shot(name)
        dump(name,b)
    }
    @Test fun recoverOriginalFinalAndConcurrentReplay() = runBlocking {
        val b=isolated();recover(b,"FINALIZE",opening,"final-recovered")
        click("Selesai melihat catatan");click("Piutang Pelanggan A27 Uji");click("Perbarui piutang")
        check(position(b)==opening+1005L && dao.history(b,customer(b)).size==(if(phase=="a3") 1 else 2))
        shot("receivable-1705");primeOwnerSnapshot()
    }
    @Test fun offlinePartialPaymentThroughCompose() = runBlocking {
        val b=isolated();launchSales(b);click("Catat pembayaran pelanggan");click("Pelanggan A27 Uji")
        input("Nominal pembayaran (Rp)","705");input("Alasan","Pembayaran sebagian diterima A27")
        compose.onNode(isToggleable()).performScrollTo().performClick();settled();confirmDouble()
        check(position(b)==opening+1005L && dao.operations(b).count { it.kind=="PAYMENT" }==1)
        check(dao.outbox(b).single { it.kind=="PAYMENT" }.state=="PENDING")
        shot("partial-offline");dump("partial-offline",b)
    }
    @Test fun committedPaymentResponseLostShowsUnknown() = runBlocking {
        val b=isolated();launchSales(b);click("Lanjutkan formulir tersimpan");awaitNetwork("payment-loss");container.salesSync.flush()
        check(dao.outbox(b).single { it.kind=="PAYMENT" }.state=="UNKNOWN")
        check(position(b)==opening+1005L);waitText("Menunggu kepastian server");shot("payment-unknown");dump("payment-response-lost",b)
    }
    @Test fun recoverOriginalPartialAndRefreshBalance() = runBlocking {
        val b=isolated();recover(b,"PAYMENT",opening+1005L,"payment-recovered")
        click("Selesai melihat catatan");click("Piutang Pelanggan A27 Uji");click("Perbarui piutang")
        check(position(b)==remaining && dao.history(b,customer(b)).size==(if(phase=="a3") 2 else 3))
        shot("partial-balance-1000");primeOwnerSnapshot()
    }
    @Test fun overpaymentRejectedAndFullPaymentThroughCompose() = runBlocking {
        val b=isolated();launchSales(b);val before=dao.operations(b)
        click("Catat pembayaran pelanggan");click("Pelanggan A27 Uji");input("Nominal pembayaran (Rp)",(remaining+1L).toString())
        input("Alasan","Probe penolakan kelebihan A27");compose.onNode(isToggleable()).performScrollTo().performClick();settled()
        click("Review catatan");click("Konfirmasi dan simpan")
        check(model.state.value.error==salesProblem("INSUFFICIENT_OUTSTANDING") && before==dao.operations(b))
        val excessive=SalesCommand(b,repo.access.require(b).deviceId,salesId(),"Rejected excess payment probe A27",
            payment=SalesPayment(salesId(),customer(b),remaining+1L,salesNow()))
        try { container.salesTransport.send(b,"PAYMENT",excessive.wire());error("Server accepted excess payment") }
        catch(e:retrofit2.HttpException) { check(e.code()==409 && e.response()?.errorBody()?.string().orEmpty().contains("INSUFFICIENT_OUTSTANDING")) }
        shot("overpayment-blocked");hideIme();back();compose.waitUntil(10_000) { model.state.value.route=="home" }
        // Reopen the original unsaved form, correct it explicitly; no new cash ID.
        click("Lanjutkan formulir tersimpan");click("Ubah formulir")
        click("Gunakan nominal pelunasan terakhir");input("Alasan","Pelunasan benar-benar diterima A27")
        compose.onNode(isToggleable()).performScrollTo().performClick();settled();confirmDouble()
        container.salesSync.flush();check(position(b)==remaining)
        check(dao.operations(b).count { it.kind=="PAYMENT" }==2 && dao.outbox(b).all { it.state=="ACKNOWLEDGED" })
        click("Selesai melihat catatan");click("Piutang Pelanggan A27 Uji");click("Perbarui piutang")
        check(position(b)==0L && dao.history(b,customer(b)).size==(if(phase=="a3") 3 else 4))
        val history=dao.history(b,customer(b));check(repo.history(b,customer(b)).sumOf { it.amountRupiah }==0L)
        for(i in dao.operations(b)) {
            val receipt=salesJson.decodeFromString<SalesReceipt>(dao.receipt(b,i.kind,i.operationId)!!.payload)
            check(container.salesTransport.send(b,i.kind,i.payload)==receipt)
        }
        check(dao.history(b,customer(b))==history && position(b)==0L)
        shot("paid-in-full");dump("all-accepted",b)
    }
    @Test fun physicalHttpAuthorizationIsolationAndExpiry() = runBlocking {
        val b=isolated();val id=customer(b);val intent=dao.operations(b).first { it.kind=="PAYMENT" }
        suspend fun denied(code: Int, action: suspend()->Unit) {
            try { action(); error("Unauthorized read/write accepted") }
            catch(e:retrofit2.HttpException) { check(e.code()==code);val body=e.response()?.errorBody()?.string().orEmpty();check(!body.contains("Pelanggan A27 Uji")) }
        }
        val writer=HttpSalesTransport(container.salesApi) { "Bearer ${arg("writer")}" }
        denied(403) { writer.position(b,id) };denied(403) { writer.customers(b,null) }
        val foreign=HttpSalesTransport(container.salesApi) { "Bearer ${arg("foreign")}" }
        denied(404) { foreign.customer(arg("foreign_business"),id) }
        denied(404) { foreign.receipt(arg("foreign_business"),"PAYMENT",intent.operationId) }
        val raw=salesJson.decodeFromString<SalesCommand>(intent.payload).copy(businessId=arg("foreign_business"))
        denied(403) { container.salesTransport.send(b,"PAYMENT",raw.wire()) }
        val excessive=salesJson.decodeFromString<SalesCommand>(intent.payload).copy(operationId=salesId(),reason="Rejected payment against settled fixture",payment=SalesPayment(salesId(),id,1,salesNow()))
        denied(409) { container.salesTransport.send(b,"PAYMENT",excessive.wire()) }
        // Dedicated Room + real HTTP read grant, without replacing main enrollment.
        val db=openFinanceDb(context,"a27-expiry-${salesId()}.db");val store=ViewModelStore()
        try {
            val t=HttpSalesTransport(container.salesApi) { "Bearer ${arg("probe")}" };val r=SalesRepository(db)
            r.refresh(b,t);check(r.workspace(b).positions.single().rupiah==0L)
            launchActivity()
            val m=SalesViewModel(r,t) { error("No enrollment replacement") };store.put("expiry",m)
            instrumentation.runOnMainSync { activity.setContent { LameTheme { SalesScreen(m,false,{}) } } }
            waitText("Saldo terakhir diketahui");shot("expiry-before")
            compose.waitUntil(30_000) { m.state.value.ready && m.state.value.workspace==null }
            waitText("Akses penjualan terpisah");compose.onNodeWithText("Saldo terakhir diketahui").assertDoesNotExist()
            // Local cache expiry is deliberately conservative by up to a
            // server Date precision window. Wait for actual server expiry too.
            withTimeout(5_000) {
                while(true) {
                    try { t.position(b,id);delay(200) }
                    catch(e:retrofit2.HttpException) { check(e.code()==403);break }
                }
            }
            shot("expiry-hidden")
        } finally { instrumentation.runOnMainSync { store.clear() };db.close() }
        evidence("authorization",JSONObject().put("write_only_reads",403).put("foreign_reads",404).put("foreign_write",403)
            .put("payment_against_zero",409).put("server_expiry",403).put("physical_expiry_cache_hidden",true))
    }
    @Test fun revokedMainGrantHidesCacheWithoutDeletingIntents() = runBlocking {
        val b=isolated();val before=dao.operations(b);check(before.size==6)
        check(container.salesSync.flush()==SalesSyncResult.AccessRequired)
        check(dao.operations(b)==before && dao.outbox(b).all { it.state=="ACKNOWLEDGED" })
        try { repo.workspace(b);error("Revoked workspace visible") } catch(e:SalesFault) { check(e.code=="ACCESS_REQUIRED") }
        check(container.ownerRepository.identities().isEmpty())
        launchActivity();waitText("Hubungkan perangkat")
        compose.onNodeWithText("Saldo terakhir diketahui").assertDoesNotExist();shot("revoked-access-hidden")
        dump("revoked-preserved",b)
    }
}
