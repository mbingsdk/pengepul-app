package id.lame.app.sales
import android.content.Context
import androidx.activity.ComponentActivity
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.unit.Density
import androidx.lifecycle.ViewModelStore
import androidx.lifecycle.viewModelScope
import androidx.test.core.app.ApplicationProvider
import id.lame.app.core.local.AppDatabase
import id.lame.app.finance.openFinanceDb
import id.lame.app.sales.data.*
import id.lame.app.sales.sync.*
import id.lame.app.sales.ui.*
import id.lame.app.ui.designsystem.LameTheme
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.Job
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test

class SalesUiTest {
 @get:Rule val compose=createAndroidComposeRule<ComponentActivity>()
 private lateinit var model:SalesViewModel
 private val context get()=ApplicationProvider.getApplicationContext<Context>()
 private fun fixture(role:String="OWNER",scopes:Set<String> = salesScopes,active:Boolean=true,block:(AppDatabase,SalesRepository,SalesFixture)->Unit){
  val name="sales-ui-${salesId()}.db";val db=openFinanceDb(context,name);val repo=SalesRepository(db);val f=SalesFixture();val store=ViewModelStore()
  try{f.cap=f.cap.copy(access=f.cap.access.copy(role=role,capabilities=scopes.toList()),inventoryState=if(active)"ACTIVE"else"DISABLED",receivableState=if(active)"ACTIVE"else"DISABLED")
   if(role!="FIELD_WORKER")runBlocking{repo.refresh(f.b,f)}
   model=SalesViewModel(repo,f){repo.verify(f.b,f);f.b};store.put("sales",model)
   compose.setContent{CompositionLocalProvider(LocalDensity provides Density(LocalDensity.current.density,1.6f)){LameTheme{SalesScreen(model,true,{})}}}
   compose.waitUntil(10000){model.state.value.ready};block(db,repo,f)
  }finally{
   val job = model.viewModelScope.coroutineContext[Job]
   compose.runOnUiThread{store.clear()}
   runBlocking { job?.join() }
   db.close();context.deleteDatabase(name)
  }
 }
 private fun settled(){compose.waitForIdle();compose.waitUntil(15000){!model.state.value.busy};compose.waitForIdle()}
 private fun click(text:String){compose.onNodeWithText(text).performScrollTo().assertIsDisplayed().assertIsEnabled().performClick();settled()}
 private fun input(label:String,text:String){compose.onNodeWithContentDescription(label).performScrollTo().performClick().performTextReplacement(text);settled()}
 @Test fun partialPaymentKeyboardLargeFontDoubleTapAndLostResponse()=fixture{db,repo,f->
  click("Catat pembayaran pelanggan");click("Pelanggan uji");input("Nominal pembayaran (Rp)","705");input("Alasan","Uang tunai diterima")
  compose.onNode(isToggleable()).performScrollTo().performClick();settled();click("Review catatan")
  compose.onNodeWithText("Konfirmasi dan simpan").performScrollTo().assertIsDisplayed();compose.runOnUiThread{model.confirm();model.confirm()};settled()
  assertEquals(1,runBlocking{repo.dao.operations(f.b).size});compose.onNodeWithText("Menunggu pengiriman").assertExists()
  f.lose=true;runBlocking{SalesSync(db,f).flush()};compose.waitUntil(5000){model.state.value.workspace!!.operations.single().queue.state=="UNKNOWN"}
  compose.onNodeWithText("Menunggu kepastian server").assertExists();runBlocking{SalesSync(db,f).flush()}
  compose.waitUntil(5000){model.state.value.workspace!!.operations.single().receipt!=null};compose.onNodeWithText("Diterima server").assertExists()
  assertEquals(1705L,runBlocking{repo.workspace(f.b).positions.single().rupiah});click("Selesai melihat catatan");click("Piutang Pelanggan uji");compose.onNodeWithText("Saldo terakhir diketahui").assertExists()
 }
 @Test fun customerAndDraftDependencyRemainOffline()=fixture{_,repo,f->
  click("Tambah pelanggan");input("Nama pelanggan","Toko Baru");input("Alamat","Jalan Pasar");input("Alasan","Pelanggan baru")
  click("Review catatan");click("Konfirmasi dan simpan");val c=runBlocking{repo.dao.operations(f.b).single()};assertEquals("CUSTOMER",c.kind);click("Selesai melihat catatan")
  click("Siapkan penjualan Toko Baru");click("Pilih Komoditas segmen 1");click("Wortel");click("Pilih Grade segmen 1");click("Grade uji");input("Berat segmen 1 (kg)","1,003");input("Harga segmen 1 (Rp/kg)","1000");input("Alasan","Penjualan offline")
  click("Review catatan");compose.onNodeWithText("Konfirmasi dan simpan").performScrollTo().assertIsDisplayed();click("Konfirmasi dan simpan")
  assertEquals(2,runBlocking{repo.dao.operations(f.b).size});val draft=runBlocking{repo.dao.operations(f.b).single{it.kind=="DRAFT"}}
  assertEquals(listOf(SalesDependency("CUSTOMER",c.operationId)),salesJson.decodeFromString<List<SalesDependency>>(draft.dependencies));assertTrue(f.receipts.isEmpty());assertTrue(runBlocking{repo.dao.outbox(f.b).all{it.state=="PENDING"}})
 }
 @Test fun inactiveAllowsDraftsButNotPayments()=fixture(active=false){_,_,_->
  compose.onNodeWithText("Catat pembayaran pelanggan").performScrollTo().assertIsNotEnabled();compose.onNodeWithText("Buat draf penjualan").performScrollTo().assertIsEnabled()
 }
 @Test fun explicitReviewAndFinalizeAreSeparateActions()=fixture{db,repo,f->
  val sale=SalesDraft(salesId(),0,f.customer.id,listOf(SalesSegment(salesId(),f.commodity,f.grade,1003,1000)))
  runBlocking{repo.queue(SalesCommand(f.b,f.device,salesId(),"Sale",draft=sale));SalesSync(db,f).flush()}
  compose.runOnUiThread{model.loadSale(sale.id)};settled();click("Siapkan review server");click("Review catatan");click("Konfirmasi dan simpan")
  assertEquals(0,runBlocking{repo.dao.operations(f.b).count{it.kind=="FINALIZE"}})
  runBlocking{SalesSync(db,f).flush()};click("Selesai melihat catatan");compose.runOnUiThread{model.loadSale(sale.id)};settled()
  click("Siapkan finalisasi");click("Review catatan");click("Konfirmasi dan simpan")
  runBlocking{SalesSync(db,f).flush()};compose.waitUntil(5000){model.state.value.workspace!!.operations.any{it.intent.kind=="FINALIZE"&&it.receipt!=null}}
  compose.onNodeWithText("Diterima server").assertExists();assertEquals(1,runBlocking{repo.dao.operations(f.b).count{it.kind=="FINALIZE"}})
 }
 @Test fun fieldWorkerCannotEnroll()=fixture(role="FIELD_WORKER"){db,_,_->
  input("Kredensial penjualan","synthetic-field-token");click("Hubungkan akses penjualan");assertNull(model.state.value.workspace);assertTrue(runBlocking{db.salesDao().contexts().isEmpty()});compose.onNodeWithText("Catat pembayaran pelanggan").assertDoesNotExist()
 }
 @Test fun adminWriteOnlyNoBalanceAndRevocationHidesWorkspace()=fixture(role="ADMIN",scopes=setOf("customer.payment")){db,repo,f->
  runBlocking{repo.dao.savePosition(SalesPosition(f.b,f.customer.id,987654,1))}
  compose.onNodeWithText("Saldo terakhir diketahui").assertDoesNotExist();compose.onNodeWithText("Cari pelanggan").assertDoesNotExist()
  click("Catat pembayaran pelanggan");compose.onNodeWithText("Pelanggan uji").assertDoesNotExist();input("ID pelanggan terverifikasi",f.customer.id);input("Nominal pembayaran (Rp)","705");input("Alasan","Diterima")
  compose.onNode(isToggleable()).performScrollTo().performClick();settled();click("Review catatan");click("Konfirmasi dan simpan")
  f.revoked=true;runBlocking{SalesSync(db,f).flush()};compose.waitUntil(5000){model.state.value.workspace==null};compose.onNodeWithText("Akses penjualan terpisah").assertExists();assertEquals(1,runBlocking{repo.dao.operations(f.b).size})
 }
}
