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
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModelStore
import androidx.test.core.app.ApplicationProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.finance.openFinanceDb
import id.lame.app.finance.financeHttpError
import id.lame.app.ui.designsystem.LameTheme
import kotlinx.coroutines.*
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import java.io.IOException
import java.util.UUID

internal fun dailyFixture()=InstrumentationRegistry.getInstrumentation().context.assets.open("daily.json").bufferedReader().use {it.readText()}
class DailyUiTest {
    @get:Rule val compose=createAndroidComposeRule<ComponentActivity>()
    private fun scroll(text:String)=compose.onNode(hasScrollToNodeAction()).performScrollToNode(hasText(text))
    @Test fun dateReviewNavigationLargeFontKeyboardOfflineAndAccessLoss(){
        val context=ApplicationProvider.getApplicationContext<Context>();val name="daily-ui-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name);val f=OwnerFixture();val store=ViewModelStore()
        lateinit var vm:DailyViewModel;var offline=false;var calls=0;var selected:OwnerRow?=null
        try{
            runBlocking{f.seed(db)}
            compose.runOnUiThread{vm=DailyViewModel(DailyRepository(db,DailyTransport{_,_->calls++;if(offline)throw IOException();dailyFixture()}),f.identity,SavedStateHandle(mapOf("date" to "2026-10-19")));store.put("daily",vm)}
            compose.setContent{val s by vm.state.collectAsState();CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density,1.6f)){LameTheme{Box(Modifier.width(360.dp).fillMaxHeight()){DailyScreen(s,vm::date,vm::refresh,vm::closing,{}, {key,row->if(vm.canOpen(key,row))selected=row})}}}}
            scroll("Muat laporan");compose.onNodeWithText("Muat laporan").performClick()
            compose.waitUntil(15000){vm.state.value.view.report!=null && !vm.state.value.busy}
            scroll("Pemeriksaan Akhir Hari");compose.onNodeWithText("Pemeriksaan Akhir Hari").performClick();assertTrue(vm.state.value.closing)
            scroll("Rekonstruksi kejadian server, bukan saldo historis akhir hari. Hari belum ditutup.")
            compose.onNodeWithText("Rekonstruksi kejadian server, bukan saldo historis akhir hari. Hari belum ditutup.").assertIsDisplayed()
            scroll("Rincian Pembelian");compose.onNodeWithText("Rincian Pembelian").performClick();scroll("Buka rujukan");compose.onNodeWithText("Buka rujukan").performClick()
            assertEquals(decodeDaily(dailyFixture(),f.identity.business,"2026-10-19").sections.getValue("purchases").events.single().reference,selected)
            scroll("Piutang Pelanggan");scroll("Akses diperlukan");compose.onNodeWithText("Akses diperlukan").assertIsDisplayed()
            scroll("Tanggal (YYYY-MM-DD)");compose.onNodeWithContentDescription("Tanggal (YYYY-MM-DD)").performTextReplacement("2026-02-30")
            assertNull(vm.state.value.view.report);scroll("Muat laporan");compose.onNodeWithText("Muat laporan").assertIsNotEnabled()
            compose.runOnUiThread{vm.date("2026-10-19");offline=true;vm.refresh();vm.refresh()}
            compose.waitUntil(10000){!vm.state.value.busy && vm.state.value.view.problem=="OFFLINE"};assertNull(vm.state.value.view.report);assertEquals(2,calls)
            compose.runOnUiThread{offline=false;vm.refresh()};compose.waitUntil(10000){vm.state.value.view.report!=null}
            runBlocking{db.financeDao().block(f.identity.business)};compose.waitUntil(10000){vm.state.value.view.report==null}
            assertFalse(vm.canOpen("purchases",selected!!));assertFalse(vm.state.value.closing)
        }finally{compose.runOnUiThread{store.clear()};db.close();context.deleteDatabase(name)}
    }
    @Test fun emptyLoadingInactiveAndErrorDoNotBecomeZeroOrClosed(){
        val f=OwnerFixture();val o=decodeDaily(dailyFixture(),f.identity.business,"2026-10-19")
        var state by mutableStateOf(DailyUiState("2026-10-19",view=DailyView(o)))
        compose.setContent{CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density,1.6f)){LameTheme{Box(Modifier.width(360.dp).fillMaxHeight()){DailyScreen(state,{}, {}, {}, {}, {_,_->})}}}}
        scroll("Timbang");scroll("Tidak ada kejadian server pada tanggal ini.");compose.onNodeWithText("Tidak ada kejadian server pada tanggal ini.").assertIsDisplayed()
        scroll("Penjualan");scroll("Belum diaktifkan");compose.onNodeWithText("Belum diaktifkan").assertIsDisplayed();compose.onNodeWithText("Rp 0").assertDoesNotExist()
        compose.runOnUiThread{state=state.copy(busy=true,view=DailyView())};scroll("Memuat laporan...");compose.onNodeWithText("Memuat laporan...").assertIsDisplayed()
        compose.runOnUiThread{state=state.copy(busy=false,view=DailyView(problem="INVALID_RESPONSE"))}
        compose.onNodeWithText("Laporan belum dapat diverifikasi. Coba muat kembali.").assertIsDisplayed();compose.onNodeWithText("Laporan berhasil dimuat").assertDoesNotExist()
    }
}
class DailyRepositoryTest {
    @Test fun noCacheScopeRaceExpiryRevocationAndRestoredDate()=runBlocking<Unit>{
        val context=ApplicationProvider.getApplicationContext<Context>();val name="daily-repo-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name);val f=OwnerFixture();var now=System.currentTimeMillis();var mode="normal"
        val repo=DailyRepository(db,DailyTransport{_,_->when(mode){"offline"->throw IOException();"denied"->financeHttpError(403,"FORBIDDEN");"race"->db.inventoryDao().block(f.identity.business)};dailyFixture()}){now}
        try{
            f.seed(db,now);assertNotNull(repo.read(f.identity,"2026-10-19").report);assertNull(db.ownerDao().get(f.identity.business,f.identity.actor))
            mode="offline";assertNull(repo.read(f.identity,"2026-10-19").report);assertEquals("OFFLINE",repo.read(f.identity,"2026-10-19").problem)
            mode="normal";assertNull(repo.read(f.identity.copy(actor=UUID.randomUUID().toString()),"2026-10-19").report)
            now+=3600000;assertEquals("ACCESS_REQUIRED",repo.read(f.identity,"2026-10-19").problem);now-=3600000
            mode="race";assertEquals("ACCESS_REQUIRED",repo.read(f.identity,"2026-10-19").problem)
            f.seed(db,now);mode="denied";assertEquals("ACCESS_REQUIRED",repo.read(f.identity,"2026-10-19").problem);assertTrue(db.financeDao().access(f.identity.business)!!.blocked)
            f.seed(db,now);val a=db.financeDao().access(f.identity.business)!!;db.financeDao().saveAccess(a.copy(scopes="[\"payment.record\"]"));mode="normal"
            assertEquals("INVALID_RESPONSE",repo.read(f.identity,"2026-10-19").problem) // Server data outside local scope is rejected wholesale.
            val vm=withContext(Dispatchers.Main){DailyViewModel(repo,f.identity,SavedStateHandle(mapOf("date" to "2020-02-29")))}
            assertEquals("2020-02-29",vm.state.value.date);assertNull(vm.state.value.view.report)
            withContext(Dispatchers.Main){ViewModelStore().apply{put("vm",vm);clear()}}
        }finally{db.close();context.deleteDatabase(name)}
    }
}
