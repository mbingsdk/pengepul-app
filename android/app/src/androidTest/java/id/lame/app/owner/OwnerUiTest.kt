package id.lame.app.owner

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
import androidx.lifecycle.ViewModelStore
import androidx.test.core.app.ApplicationProvider
import id.lame.app.finance.openFinanceDb
import id.lame.app.ui.designsystem.LameTheme
import id.lame.app.ui.ownerStartMode
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import java.util.UUID

class OwnerUiTest {
    @get:Rule val compose=createAndroidComposeRule<ComponentActivity>()
    private fun scroll(text:String)=compose.onNode(hasScrollToNodeAction()).performScrollToNode(hasText(text))
    @Test fun accountBoundNavigationNeverFallsBackToLegacyIdentity() {
        val context=ApplicationProvider.getApplicationContext<Context>();val name="owner-auth-${UUID.randomUUID()}.db"
        val db=openFinanceDb(context,name);val f=OwnerFixture();val store=ViewModelStore()
        lateinit var denied:OwnerViewModel;lateinit var allowed:OwnerViewModel
        try {
            runBlocking {f.seed(db)}
            compose.runOnUiThread {
                denied=OwnerViewModel(OwnerRepository(db,f.transport),f.identity.copy(actor=UUID.randomUUID().toString()))
                allowed=OwnerViewModel(OwnerRepository(db,f.transport),f.identity)
                store.put("denied",denied);store.put("allowed",allowed)
            }
            compose.waitUntil(15000){denied.state.value.ready&&allowed.state.value.ready}
            assertTrue(denied.state.value.identities.isEmpty());assertNull(denied.state.value.identity)
            assertNull(denied.state.value.view.overview)
            assertEquals(listOf(f.identity),allowed.state.value.identities)
            compose.runOnUiThread {denied.select(f.identity)}
            assertNull(denied.state.value.identity)
        } finally {compose.runOnUiThread{store.clear()};db.close();context.deleteDatabase(name)}
    }
    @Test fun viewModelFiltersOriginalNavigationRefreshAndRevocationAtLargeFont() {
        val context=ApplicationProvider.getApplicationContext<Context>();val name="owner-ui-${UUID.randomUUID()}.db"
        val db=openFinanceDb(context,name);val f=OwnerFixture();val store=ViewModelStore();lateinit var model:OwnerViewModel
        var opened:Pair<String,OwnerRow?>?=null
        try {
            runBlocking { f.seed(db) }
            compose.runOnUiThread { model=OwnerViewModel(OwnerRepository(db,f.transport));store.put("owner",model) }
            compose.setContent { val s by model.state.collectAsState()
                CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density,1.6f)) {
                    LameTheme { Box(Modifier.width(360.dp).fillMaxHeight()) { OwnerScreen(s,model::refresh,model::filter,model::select) { section,row -> if(model.canOpen(section,row))opened=section to row } } }
                }
            }
            compose.waitUntil(15000){model.state.value.view.overview!=null&&!model.state.value.busy}
            assertEquals("owner",ownerStartMode(true));assertEquals("field",ownerStartMode(false))
            assertFalse(model.canOpen("sales",identity=f.identity.copy(actor="other")))
            assertFalse(model.canOpen("sales",identity=f.identity.copy(business="other")))
            compose.onNode(hasScrollToNodeAction()).performScrollToNode(hasContentDescription("Periksa Penjualan"));compose.onNodeWithContentDescription("Periksa Penjualan").performClick();compose.waitForIdle()
            assertEquals("SALE",model.state.value.source)
            scroll("Buka transaksi");compose.onNodeWithText("Buka transaksi").assertIsDisplayed().performClick()
            assertEquals("sales",opened!!.first);assertEquals(decodeOwner(f.raw,f.identity.business).attention.last().id,opened!!.second!!.id)
            scroll("Lihat detail Piutang Pelanggan");compose.onNodeWithText("Lihat detail Piutang Pelanggan").assertIsDisplayed().performClick()
            assertEquals("customer_receivables",opened!!.first)
            // No IDs regenerated or operations sent: refresh is a GET-only transport.
            f.offline=true;compose.runOnUiThread { model.refresh();model.refresh() }
            compose.waitUntil(10000){!model.state.value.busy&&model.state.value.view.problem=="OFFLINE"}
            assertEquals("LAST_KNOWN",model.state.value.view.knowledge)
            runBlocking { db.salesDao().block(f.identity.business) }
            compose.waitUntil(10000){model.state.value.view.overview==null}
            assertFalse(model.canOpen("sales",opened?.second));compose.onNodeWithText("Buka transaksi").assertDoesNotExist()
        } finally { compose.runOnUiThread{store.clear()};db.close();context.deleteDatabase(name) }
    }
    @Test fun emptyInactiveAccessLoadingAndErrorNeverRenderZeroFallback() {
        val f=OwnerFixture();val raw=f.hidden("purchases","sales","supplier_finance","inventory","customer_receivables",status="INACTIVE")
        var s by mutableStateOf(OwnerUiState(ready=true,identity=f.identity,identities=listOf(f.identity),view=OwnerView(decodeOwner(raw,f.identity.business),"LAST_KNOWN")))
        compose.setContent { CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density,1.6f)) {
            LameTheme { Box(Modifier.width(360.dp).fillMaxHeight()){OwnerScreen(s,{}, { _,_-> },{}, open={ _,_-> })} }
        } }
        scroll("Perlu Diperiksa");compose.onNodeWithText("Perlu Diperiksa").assertIsDisplayed()
        scroll("Tidak ada item pada sumber yang dapat diakses.")
        compose.onNodeWithText("Rp 0",substring=true).assertDoesNotExist()
        compose.onAllNodes(hasText("Stok") and hasClickAction()).onLast().performScrollTo().performClick()
        compose.waitForIdle()
        scroll("Belum diaktifkan");compose.onNodeWithText("Belum diaktifkan").assertIsDisplayed()
        compose.runOnUiThread { s=s.copy(busy=true,view=OwnerView()) }
        scroll("Memuat ringkasan...");compose.onNodeWithText("Memuat ringkasan...").assertIsDisplayed()
        compose.runOnUiThread { s=s.copy(busy=false,view=OwnerView(problem="INVALID_RESPONSE")) }
        compose.onNodeWithText(ownerProblem("INVALID_RESPONSE")).assertExists()
        compose.runOnUiThread { s=s.copy(identity=null,view=OwnerView(knowledge="ACCESS_REQUIRED")) }
        scroll("Akses diperlukan");compose.onNodeWithText("Akses diperlukan").assertIsDisplayed()
        compose.onNodeWithText("Perlu Diperiksa").assertDoesNotExist()
    }
}
