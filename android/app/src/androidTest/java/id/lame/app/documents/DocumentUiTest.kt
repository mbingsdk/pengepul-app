package id.lame.app.documents

import android.content.Context
import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModelStore
import androidx.test.core.app.ApplicationProvider
import id.lame.app.finance.openFinanceDb
import id.lame.app.owner.OwnerFixture
import id.lame.app.ui.designsystem.LameTheme
import kotlinx.coroutines.*
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import java.io.File
import java.util.UUID

class DocumentUiTest {
    @get:Rule val compose = createAndroidComposeRule<ComponentActivity>()
    @Test fun activityRecreationPreservesSourceAndBackReturnsToOriginalScreen() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        val ref = DocumentRef(DocumentKind.PURCHASE_FINAL, UUID.randomUUID().toString(),
            UUID.randomUUID().toString(), UUID.randomUUID().toString(), UUID.randomUUID().toString())
        compose.setContent {
            val selection = remember { "Transaksi asal: kemasan 17" }
            androidx.compose.material3.Text(selection)
        }
        // Launch from the existing screen, as production does. A second
        // ActivityScenario would clear its task and invalidate the back assertion.
        compose.runOnUiThread { compose.activity.startActivity(documentPreviewIntent(context, ref)) }
        try {
            compose.waitUntil(15000) { compose.onAllNodesWithText(documentProblem("ACCESS_REQUIRED")).fetchSemanticsNodes(atLeastOneRootRequired = false).isNotEmpty() }
            var original: DocumentActivity? = null
            compose.runOnUiThread {
                val it = androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry.getInstance()
                    .getActivitiesInStage(androidx.test.runner.lifecycle.Stage.RESUMED).filterIsInstance<DocumentActivity>().single()
                assertEquals(ref.source, it.intent.getStringExtra("source"))
                assertEquals(ref.version, it.intent.getStringExtra("version"))
                assertEquals(ref.actor, it.intent.getStringExtra("actor"))
                original = it
                it.recreate()
            }
            compose.waitUntil(15000) {
                var replaced = false
                compose.runOnUiThread {
                    replaced = androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry.getInstance()
                        .getActivitiesInStage(androidx.test.runner.lifecycle.Stage.RESUMED)
                        .any { it is DocumentActivity && it !== original }
                }
                replaced && compose.onAllNodesWithText(documentProblem("ACCESS_REQUIRED")).fetchSemanticsNodes(atLeastOneRootRequired = false).isNotEmpty()
            }
            compose.onNodeWithText("Simpan PDF").assertDoesNotExist()
            compose.onNodeWithContentDescription("Kembali").assertIsDisplayed().performClick()
            compose.waitUntil(15000) { compose.onAllNodesWithText("Transaksi asal: kemasan 17").fetchSemanticsNodes(atLeastOneRootRequired = false).isNotEmpty() }
            compose.onNodeWithText("Transaksi asal: kemasan 17").assertIsDisplayed()
        } finally {
            compose.runOnUiThread {
                androidx.test.runner.lifecycle.ActivityLifecycleMonitorRegistry.getInstance()
                    .getActivitiesInStage(androidx.test.runner.lifecycle.Stage.RESUMED).filterIsInstance<DocumentActivity>().forEach { it.finish() }
            }
        }
    }
    private fun click(text: String) {
        compose.onNodeWithText(text).performScrollTo().assertIsDisplayed().performClick()
    }
    @Test fun systemCreateDocumentSavesAuthorizedBytesAndExternalCopySurvivesRevocation() = runBlocking<Unit> {
        val context=ApplicationProvider.getApplicationContext<Context>()
        val name="document-saf-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name)
        val dir=File(context.cacheDir,"document-saf-${UUID.randomUUID()}").apply{mkdirs()}
        val f=OwnerFixture();val transport=ControlledDocumentTransport(documentFixture(File(dir,"source.pdf")))
        val repository=DocumentRepository(DocumentAccess(db),transport,File(dir,"private")){_,_->"Bearer fixture"}
        val ref=DocumentRef(DocumentKind.SALE_FINAL,f.identity.business,f.identity.actor,UUID.randomUUID().toString())
        val result=CompletableDeferred<android.net.Uri?>()
        var launcher:androidx.activity.result.ActivityResultLauncher<android.content.Intent>?=null
        var destination:android.net.Uri?=null
        try {
            f.seed(db)
            compose.runOnUiThread {
                launcher=compose.activity.activityResultRegistry.register("document-saf",androidx.activity.result.contract.ActivityResultContracts.StartActivityForResult()) {
                    result.complete(if(it.resultCode==android.app.Activity.RESULT_OK)it.data?.data else null)
                }
                launcher!!.launch(documentSaveIntent(ref))
            }
            val automation=androidx.test.platform.app.InstrumentationRegistry.getInstrumentation().uiAutomation
            withTimeout(20000) {
                while(true) {
                    val root=automation.rootInActiveWindow
                    val node=root?.findAccessibilityNodeInfosByViewId("com.android.documentsui:id/action_menu_save")?.firstOrNull{it.isEnabled}
                        ?: root?.findAccessibilityNodeInfosByText("SAVE")?.firstOrNull{it.isEnabled&&it.isClickable}
                        ?: root?.findAccessibilityNodeInfosByText("Save")?.firstOrNull{it.isEnabled&&it.isClickable}
                    if(node?.performAction(android.view.accessibility.AccessibilityNodeInfo.ACTION_CLICK)==true)break
                    delay(100)
                }
            }
            destination=withTimeout(15000){result.await()}
            assertNotNull(destination)
            val d=repository.fetch(ref) // Fresh authorization after the picker result.
            saveDocument(context,repository,d,destination!!)
            assertArrayEquals(d.file.readBytes(),context.contentResolver.openInputStream(destination!!)!!.use{it.readBytes()})
            db.salesDao().block(ref.business)
            // External copies already exported legitimately cannot be retracted.
            assertTrue(context.contentResolver.openInputStream(destination!!)!!.use{it.readBytes()}.isNotEmpty())
            try{repository.fetch(ref);fail()}catch(e:DocumentFault){assertEquals("ACCESS_REQUIRED",e.code)}
            assertEquals(1,transport.calls)
        } finally {
            destination?.let{android.provider.DocumentsContract.deleteDocument(context.contentResolver,it)}
            compose.runOnUiThread{launcher?.unregister()}
            db.close();context.deleteDatabase(name);dir.deleteRecursively()
        }
    }
    @Test fun nativePagesZoomFreshExportRestoredPageAndRevocationAtLargeFont() {
        val context=ApplicationProvider.getApplicationContext<Context>()
        val name="document-ui-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name)
        val dir=File(context.cacheDir,"document-ui-${UUID.randomUUID()}").apply{mkdirs()}
        val f=OwnerFixture();val store=ViewModelStore()
        val ref=DocumentRef(DocumentKind.SALE_FINAL,f.identity.business,f.identity.actor,UUID.randomUUID().toString())
        val transport=ControlledDocumentTransport(documentFixture(File(dir,"source.pdf")))
        val repository=DocumentRepository(DocumentAccess(db),transport,File(dir,"private")){_,_->"Bearer fixture"}
        lateinit var model:DocumentViewModel
        var saved=0;var shares=0;var views=0;var backs=0
        try {
            runBlocking{f.seed(db)}
            compose.runOnUiThread {model=DocumentViewModel(ref,repository,SavedStateHandle());store.put("document",model)}
            compose.setContent {
                val s by model.state.collectAsState()
                CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density,1.6f)) {
                    LameTheme { Box(Modifier.width(360.dp).fillMaxHeight()) {
                        DocumentScreen(ref,s,model::reload,model::page,{backs++},
                            {model.export{saved++}},{share->model.export{if(share)shares++ else views++}})
                    } }
                }
            }
            click("Coba lagi")
            compose.waitUntil(15000){model.state.value.bitmap!=null&&!model.state.value.busy}
            assertEquals(3,model.state.value.pages)
            compose.onNodeWithTag("document-page").performScrollTo().assertIsDisplayed()
            compose.waitForIdle(); id.lame.app.owner.captureA2("document-preview")
            click("Halaman berikutnya")
            compose.waitUntil(15000){model.state.value.page==1&&!model.state.value.busy}
            click("Perbesar")
            compose.onNodeWithText("Zoom 150%. Cubit untuk memperbesar, geser untuk melihat rincian.").performScrollTo()
            compose.onNodeWithText("Zoom 150%. Cubit untuk memperbesar, geser untuk melihat rincian.").assertIsDisplayed()
            click("Ukuran awal")
            click("Simpan PDF");compose.waitUntil(15000){saved==1&&!model.state.value.busy}
            click("Bagikan PDF");compose.waitUntil(15000){shares==1&&!model.state.value.busy}
            click("Buka dengan aplikasi PDF");compose.waitUntil(15000){views==1&&!model.state.value.busy}
            assertEquals(4,transport.calls) // Preview + one fresh GET for each export.
            // Process recreation carries only source identity and page, no PDF or bearer.
            lateinit var restored:DocumentViewModel
            compose.runOnUiThread {
                model.background()
                restored=DocumentViewModel(ref,repository,SavedStateHandle(mapOf("page" to 1)))
                store.put("restored",restored);restored.reload()
            }
            compose.waitUntil(15000){restored.state.value.bitmap!=null&&!restored.state.value.busy}
            assertEquals(1,restored.state.value.page);assertEquals(5,transport.calls)
            runBlocking{db.salesDao().block(ref.business)}
            compose.waitUntil(15000){model.state.value.error=="ACCESS_REQUIRED"&&restored.state.value.error=="ACCESS_REQUIRED"}
            assertNull(restored.state.value.bitmap)
            compose.onNodeWithText("Simpan PDF").assertDoesNotExist()
            compose.runOnUiThread{model.export{saved++}}
            compose.waitUntil(15000){!model.state.value.busy}
            assertEquals(1,saved);assertEquals(5,transport.calls)
            compose.onNodeWithContentDescription("Kembali").assertIsDisplayed().performClick();assertEquals(1,backs)
        }finally{compose.runOnUiThread{store.clear()};db.close();context.deleteDatabase(name);dir.deleteRecursively()}
    }
    @Test fun loadingErrorRetryAndAccessChangeDuringDownloadNeverShowPartial() {
        val context=ApplicationProvider.getApplicationContext<Context>()
        val name="document-busy-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name)
        val dir=File(context.cacheDir,"document-busy-${UUID.randomUUID()}").apply{mkdirs()}
        val f=OwnerFixture();val store=ViewModelStore()
        val ref=DocumentRef(DocumentKind.SUPPLIER_PAYMENT,f.identity.business,f.identity.actor,UUID.randomUUID().toString())
        val transport=ControlledDocumentTransport(documentFixture(File(dir,"source.pdf"))).apply{entered=CompletableDeferred();release=CompletableDeferred()}
        val repository=DocumentRepository(DocumentAccess(db),transport,File(dir,"private")){_,_->"Bearer fixture"}
        lateinit var model:DocumentViewModel
        try {
            runBlocking{f.seed(db)}
            compose.runOnUiThread{model=DocumentViewModel(ref,repository,SavedStateHandle());store.put("document",model)}
            compose.setContent{val s by model.state.collectAsState();LameTheme{DocumentScreen(ref,s,model::reload,model::page,{}, {}, {})}}
            click("Coba lagi")
            runBlocking{transport.entered!!.await()}
            compose.onNodeWithText("Memuat dokumen terotorisasi…").assertIsDisplayed()
            compose.onNodeWithTag("document-page").assertDoesNotExist()
            compose.onNodeWithText("Coba lagi").assertIsNotEnabled()
            runBlocking{db.financeDao().block(ref.business)}
            compose.waitUntil(15000){model.state.value.error=="ACCESS_REQUIRED"}
            transport.release!!.complete(Unit)
            assertNull(model.state.value.bitmap)
            compose.onNodeWithText("Bagikan PDF").assertDoesNotExist()
            assertTrue(File(dir,"private/preview").listFiles().orEmpty().none{it.extension=="pdf"})
        }finally{compose.runOnUiThread{store.clear()};db.close();context.deleteDatabase(name);dir.deleteRecursively()}
    }
}
