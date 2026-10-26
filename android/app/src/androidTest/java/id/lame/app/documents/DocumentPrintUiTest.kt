package id.lame.app.documents

import android.accessibilityservice.AccessibilityService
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
import androidx.test.core.app.ApplicationProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.finance.openFinanceDb
import id.lame.app.owner.OwnerFixture
import id.lame.app.ui.designsystem.LameTheme
import kotlinx.coroutines.*
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import java.io.File
import java.util.UUID

class DocumentPrintUiTest {
    @get:Rule val compose=createAndroidComposeRule<ComponentActivity>()
    @Test fun printLoadingErrorAndHandoffAt360dpLargeFont() {
        val context=ApplicationProvider.getApplicationContext<Context>()
        val file=documentFixture(File(context.cacheDir,"print-ui-${UUID.randomUUID()}.pdf"))
        val f=OwnerFixture()
        val ref=DocumentRef(DocumentKind.SALE_FINAL,f.identity.business,f.identity.actor,UUID.randomUUID().toString())
        val bitmap=runBlocking { renderDocumentPage(file,0).first }
        val state=mutableStateOf(DocumentState(bitmap=bitmap,pages=3))
        var prints=0;var saves=0;var shares=0;var opens=0
        try {
            compose.setContent {
                CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density,1.6f)) {
                    LameTheme { Box(Modifier.width(360.dp).fillMaxHeight()) {
                        DocumentScreen(ref,state.value,{}, {}, {}, {saves++}, {if(it)shares++ else opens++}, {
                            prints++;state.value=state.value.copy(busy=true)
                        })
                    } }
                }
            }
            fun click(text:String)=compose.onNodeWithText(text).performScrollTo().assertIsDisplayed().performClick()
            click("Cetak PDF")
            compose.onNodeWithText("Cetak PDF").assertIsNotEnabled();assertEquals(1,prints)
            compose.runOnUiThread{state.value=state.value.copy(busy=false,printing=true,message=DocumentHandoff.PRINT.message)}
            compose.onNodeWithText("Cetak PDF").performScrollTo().assertIsNotEnabled()
            compose.onNodeWithText(DocumentHandoff.PRINT.message).performScrollTo().assertIsDisplayed()
            compose.runOnUiThread{state.value=state.value.copy(printing=false,error="NO_PRINT_SERVICE",message=null)}
            compose.onNodeWithText(documentProblem("NO_PRINT_SERVICE")).performScrollTo().assertIsDisplayed()
            click("Simpan PDF");click("Bagikan PDF");click("Buka dengan aplikasi PDF")
            assertEquals(1,saves);assertEquals(1,shares);assertEquals(1,opens)
            compose.runOnUiThread{state.value=DocumentState(error="ACCESS_REQUIRED")}
            compose.onNodeWithText("Cetak PDF").assertDoesNotExist()
        }finally{file.delete()}
    }

    @Test fun realSystemPrintDialogCallsAdapterAndCancelHasNoDeliveryClaim() = runBlocking<Unit> {
        val context=ApplicationProvider.getApplicationContext<Context>()
        val name="print-system-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name)
        val dir=File(context.cacheDir,"print-system-${UUID.randomUUID()}").apply{mkdirs()}
        val f=OwnerFixture();val completed=CompletableDeferred<String?>()
        var adapter:DocumentPrintAdapter?=null
        try {
            f.seed(db)
            val transport=ControlledDocumentTransport(documentFixture(File(dir,"source.pdf")))
            val repo=DocumentRepository(DocumentAccess(db),transport,File(dir,"private")){_,_->"Bearer fixture"}
            val ref=DocumentRef(DocumentKind.SALE_FINAL,f.identity.business,f.identity.actor,UUID.randomUUID().toString())
            val d=repo.fetch(ref)
            adapter=prepareDocumentPrint(repo,d){completed.complete(it)}
            d.file.delete() // Must not be used by onWrite after the dialog opens.
            compose.runOnUiThread{handoffDocumentPrint(compose.activity,requireNotNull(adapter))}
            compose.waitUntil(20000){transport.calls>=2&&File(dir,"private/preview").listFiles().orEmpty().isEmpty()}
            val automation=InstrumentationRegistry.getInstrumentation().uiAutomation
            withTimeout(15000) {
                while(automation.rootInActiveWindow?.packageName?.toString()!="com.android.printspooler") delay(100)
            }
            assertEquals("com.android.printspooler",automation.rootInActiveWindow?.packageName?.toString())
            assertEquals(ref,transport.requests.last())
            automation.performGlobalAction(AccessibilityService.GLOBAL_ACTION_BACK)
            assertNull(withTimeout(15000){completed.await()})
            assertTrue(File(dir,"private/preview").listFiles().orEmpty().isEmpty())
            assertTrue(DocumentHandoff.PRINT.message.contains("belum dikonfirmasi"))
            // A second dialog cancels while onWrite is still downloading. The
            // framework supplies the real CancellationSignal/callback objects.
            val cancelled=CompletableDeferred<String?>()
            val next=repo.fetch(ref)
            adapter=prepareDocumentPrint(repo,next){cancelled.complete(it)}
            next.file.delete()
            transport.entered=CompletableDeferred();transport.release=CompletableDeferred()
            compose.runOnUiThread{handoffDocumentPrint(compose.activity,requireNotNull(adapter))}
            withTimeout(15000){transport.entered!!.await()}
            assertTrue(File(dir,"private/preview").listFiles().orEmpty().any{it.extension=="part"})
            withTimeout(15000) {
                while(automation.rootInActiveWindow?.packageName?.toString()!="com.android.printspooler") delay(100)
            }
            automation.performGlobalAction(AccessibilityService.GLOBAL_ACTION_BACK)
            assertNull(withTimeout(15000){cancelled.await()})
            withTimeout(15000) {
                while(File(dir,"private/preview").listFiles().orEmpty().isNotEmpty()) delay(50)
            }
        }finally{
            compose.runOnUiThread{adapter?.onFinish()}
            db.close();context.deleteDatabase(name);dir.deleteRecursively()
        }
    }
}
