package id.lame.app.weighing

import android.os.Build
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createEmptyComposeRule
import androidx.lifecycle.ViewModelProvider
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry
import androidx.test.runner.lifecycle.Stage
import id.lame.app.LameApplication
import id.lame.app.MainActivity
import id.lame.app.owner.captureA2
import id.lame.app.weighing.domain.totals
import id.lame.app.weighing.sync.*
import id.lame.app.weighing.ui.WeighingViewModel
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.first
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import java.io.File

/** Opt-in, real launcher/Compose and HTTP; never installs the destructive emulator fixture. */
class IntegratedFieldPilotTest {
    @get:Rule val compose=createEmptyComposeRule()
    private val i get()=InstrumentationRegistry.getInstrumentation()
    private val args get()=InstrumentationRegistry.getArguments()
    private val context get()=i.targetContext
    private val app get()=(context.applicationContext as LameApplication).container
    private val dao get()=app.database.weighingDao()
    private lateinit var activity:MainActivity
    private val model get()=ViewModelProvider(activity)[WeighingViewModel::class.java]
    private fun arg(key:String)=requireNotNull(args.getString("a3.$key"))
    private fun guard():String {
        assumeTrue(args.getString("a3.physical")=="true")
        check(context.packageName=="id.lame.app.a3field.debug")
        check(Build.HARDWARE !in setOf("ranchu","goldfish") && !Build.FINGERPRINT.contains("generic"))
        return arg("business").also{check(java.util.UUID.fromString(it).toString()==it)}
    }
    private fun evidence(name:String,o:JSONObject){File(context.filesDir,"a3-evidence").also{it.mkdirs()}.resolve("$name.json").writeText(o.toString(2))}
    private fun shot(name:String){compose.waitForIdle();captureA2("a3-field-$name")}
    private fun launch(){
        i.uiAutomation.executeShellCommand("am start -a android.intent.action.MAIN -c android.intent.category.LAUNCHER -n ${context.packageName}/id.lame.app.MainActivity")
            .use{java.io.FileInputStream(it.fileDescriptor).readBytes()}
        compose.waitUntil(30_000){var found=false;i.runOnMainSync{
            ActivityLifecycleMonitorRegistry.getInstance().getActivitiesInStage(Stage.RESUMED).filterIsInstance<MainActivity>().firstOrNull()?.let{activity=it;found=true}
        };found}
        waitText("Selamat bekerja");compose.waitUntil(15_000){model.state.value.ready}
    }
    private fun waitText(text:String){
        if(compose.onAllNodesWithText(text).fetchSemanticsNodes().isEmpty())runCatching{compose.onNode(hasScrollToNodeAction()).performScrollToNode(hasText(text))}
        compose.waitUntil(30_000){compose.onAllNodesWithText(text).fetchSemanticsNodes().isNotEmpty()}
    }
    private fun click(text:String){waitText(text);compose.onNodeWithText(text).let{if(!it.isDisplayed())it.performScrollTo();it.assertIsEnabled().performClick()};settle()}
    private fun settle(){compose.waitForIdle();compose.waitUntil(15_000){!model.busy.value};check(model.error.value==null){model.error.value.orEmpty()}}
    private suspend fun dump(name:String,b:String){evidence(name,JSONObject().put("operations",JSONArray().also{list->dao.outbox(b).forEach{row->list.put(JSONObject().put("operation_id",row.operationId).put("payload",row.payload).put("state",row.state))}}))}
    @Test fun enrollOfficialFieldCredential()=runBlocking{
        val b=guard();check(dao.workspace()==null)
        val token=arg("field");val workspace=app.weighingApi.bootstrap("Bearer $token")
        check(workspace.businessId==b && workspace.userId==arg("field_actor"))
        app.weighingRepository.enroll(workspace);app.deviceCredentials.save(token);app.weighingSync.flush()
        check(app.ownerRepository.identities().isEmpty() && app.database.purchaseDao().contexts().isEmpty() && app.database.financeDao().contexts().isEmpty() && app.database.salesDao().contexts().isEmpty() && app.database.inventoryDao().contexts().isEmpty())
        val client=okhttp3.OkHttpClient()
        for(module in listOf("purchases","supplier-finance","inventory","sales")){
            withContext(Dispatchers.IO){client.newCall(okhttp3.Request.Builder().url("http://127.0.0.1:18088/v1/$module/capabilities").header("Authorization","Bearer $token").build()).execute().use{check(it.code==403)}}
        }
        launch();shot("home");evidence("enrollment",JSONObject().put("business",b).put("field_actor",workspace.userId).put("device",workspace.deviceId).put("financial_grants",0).put("four_module_denials",403))
    }
    @Test fun offlineComposeWeighUndoAndFinalize()=runBlocking{
        val b=guard();val existing=dao.sessionsFlow(b).first();check(existing.size<=1);launch()
        if(existing.isEmpty()){
            click("Mulai sesi baru");click("Pemasok A3 Uji")
            compose.onNodeWithText("Pemasok A3 Uji").assertHasNoClickAction()
            click("Pilih Komoditas");click("Komoditas A3 A");click("Pilih Grade");click("Grade A3 A")
            click("Mulai timbang")
        }else{
            // Resume only the empty session created before a selector failure;
            // never replace its original identity, intent, or enrollment.
            val s=existing.single();check(s.supplierId==arg("supplier") && s.state in setOf("DRAFT","IN_PROGRESS"))
            check(dao.entries(b,s.id).isEmpty() && dao.corrections(b,s.id).isEmpty())
            check(dao.outbox(b).size==1 && dao.outbox(b).single().aggregateId==s.id && dao.outbox(b).single().state=="PENDING")
            click("Lanjutkan sesi terakhir");waitText("Simpan")
            check(model.state.value.sessions.single().id==s.id)
        }
        listOf("0,500","0,503","0,010").forEachIndexed{n,v->
            compose.onNodeWithContentDescription("Berat bruto (kg)").let{if(!it.isDisplayed())it.performScrollTo();it.performClick().performTextReplacement(v)}
            compose.onNodeWithText("Simpan").assertIsDisplayed()
            if(n==0){shot("keyboard");compose.onNodeWithText("Simpan").performTouchInput{doubleClick()};settle()}else click("Simpan")
            compose.waitUntil(15_000){model.state.value.entries.size==n+1 && !model.busy.value}
        }
        if(activity.window.decorView.rootWindowInsets.isVisible(android.view.WindowInsets.Type.ime())){
            i.uiAutomation.performGlobalAction(android.accessibilityservice.AccessibilityService.GLOBAL_ACTION_BACK)
            compose.waitUntil(15_000){!activity.window.decorView.rootWindowInsets.isVisible(android.view.WindowInsets.Type.ime())}
        }
        val originals=model.state.value.entries.toList()
        compose.onNodeWithText("Undo").performScrollTo().assertIsDisplayed();click("Undo")
        compose.waitUntil(15_000){model.state.value.corrections.size==1}
        check(model.state.value.entries==originals && model.state.value.sessions.single().supplierId==arg("supplier"))
        check(totals(model.state.value.entries(model.state.value.sessions.single().id)).net==1003L)
        shot("undo");click("Review");shot("review");click("Selesaikan timbang");click("Ya, selesai")
        compose.waitUntil(15_000){model.state.value.sessions.single().state=="FINALIZED"}
        check(dao.outbox(b).size==7 && dao.outbox(b).all{it.state=="PENDING"})
        shot("final-offline");dump("offline-weighing",b)
    }
    @Test fun lostResponseKeepsOriginalWeighingIntent()=runBlocking{
        val b=guard();val before=dao.outbox(b).map{it.operationId to it.payload}
        check(before.size==7);app.weighingSync.flush()
        check(dao.outbox(b).map{it.operationId to it.payload}==before && dao.outbox(b).all{it.state=="PENDING"})
        check(dao.sessionsFlow(b).first().single().state=="FINALIZED")
        dump("weighing-response-lost",b)
    }
    @Test fun recoverAndReplayOriginalWeighingReceipts()=runBlocking{
        val b=guard();val before=dao.outbox(b).map{it.operationId to it.payload}
        app.weighingSync.flush();check(dao.outbox(b).size==7 && dao.outbox(b).all{it.state=="ACKNOWLEDGED"})
        check(dao.outbox(b).map{it.operationId to it.payload}==before)
        val receipts=JSONArray()
        for(row in dao.outbox(b)){
            val op=weighingJson.decodeFromString<WeighingOperation>(row.payload)
            val receipt=app.weighingApi.send("Bearer ${app.deviceCredentials.read()}",op)
            check(receipt.operationId==op.operationId && receipt.entityId==op.entityId && receipt.revision==op.baseRevision+1)
            check(receipt==app.weighingApi.send("Bearer ${app.deviceCredentials.read()}",op))
            receipts.put(JSONObject().put("operation_id",receipt.operationId).put("entity",receipt.entityId).put("revision",receipt.revision).put("state",receipt.state))
        }
        launch();click("Riwayat");shot("accepted-history")
        evidence("weighing-receipts",JSONObject().put("receipts",receipts).put("same_intents",true));dump("weighing-accepted",b)
    }
}
