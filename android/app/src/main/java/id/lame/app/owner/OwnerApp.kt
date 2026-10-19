package id.lame.app.owner

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.*
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import id.lame.app.core.AppContainer
import id.lame.app.purchase.ui.PurchaseApp
import id.lame.app.finance.ui.FinanceApp
import id.lame.app.inventory.ui.InventoryApp
import id.lame.app.sales.ui.SalesApp
import id.lame.app.weighing.ui.FieldApp
import id.lame.app.ui.designsystem.*

@Composable fun OwnerApp(container: AppContainer) {
    val model: OwnerViewModel = viewModel(factory=viewModelFactory { initializer { OwnerViewModel(container.ownerRepository) } })
    val keyboard = LocalSoftwareKeyboardController.current
    val s by model.state.collectAsStateWithLifecycle()
    var showDaily by rememberSaveable { mutableStateOf(false) }
    var fromDaily by rememberSaveable { mutableStateOf(false) }
    val daily: DailyViewModel? = s.identity?.let { identity -> viewModel(key="daily-${identity.business}-${identity.actor}",factory=viewModelFactory { initializer { DailyViewModel(container.dailyRepository,identity,createSavedStateHandle()) } }) }
    val dailyState = daily?.state?.collectAsStateWithLifecycle()?.value
    var destination by rememberSaveable { mutableStateOf<String?>(null) }
    var reference by rememberSaveable { mutableStateOf<String?>(null) }
    var routeBusiness by rememberSaveable { mutableStateOf<String?>(null) }
    var routeActor by rememberSaveable { mutableStateOf<String?>(null) }
    var canWeigh by remember { mutableStateOf(false) }
    LaunchedEffect(s.identity) {
        val w=container.database.weighingDao().workspace()
        canWeigh=w!=null && w.businessId==s.identity?.business && w.userId==s.identity?.actor
    }
    fun home() { showDaily=false;fromDaily=false;destination=null;reference=null;routeBusiness=null;routeActor=null }
    fun open(section: String, row: OwnerRow?) {
        if(model.canOpen(section,row)) { fromDaily=false;destination=section;reference=row?.id;routeBusiness=s.identity?.business;routeActor=s.identity?.actor }
    }
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) { model.resume() }
    LaunchedEffect(destination) { keyboard?.hide(); if(destination==null) model.resume() }
    if(showDaily && daily!=null && dailyState!=null) {
        BackHandler {home()}
        LifecycleEventEffect(Lifecycle.Event.ON_RESUME) { daily.date(daily.state.value.date) }
        DailyScreen(dailyState,daily::date,daily::refresh,daily::closing,::home) { section,row ->
            if(daily.canOpen(section,row)) {showDaily=false;fromDaily=true;destination=section;reference=row.id;routeBusiness=s.identity?.business;routeActor=s.identity?.actor}
        }
        return
    }
    val target=destination
    val dailyAllowed=fromDaily && routeBusiness==s.identity?.business && routeActor==s.identity?.actor &&
        dailyState?.view?.report?.let { r -> r.sections[target]?.status=="AVAILABLE" &&
            (r.sections[target]!!.events.any {it.reference.id==reference} || r.attention.any {it.id==reference}) }==true
    if(target==null || !(dailyAllowed || !fromDaily && model.canOpen(target,identity=OwnerIdentity(routeBusiness.orEmpty(),routeActor.orEmpty()))) || s.identity==null) {
        Column(Modifier.fillMaxSize().statusBarsPadding()) {
            if(s.identity!=null) LameSecondaryButton("Laporan Harian",{showDaily=true},Modifier.fillMaxWidth().padding(horizontal=LameSpacing.medium))
            Box(Modifier.weight(1f)) { OwnerScreen(s,model::refresh,model::filter,{home();model.select(it)},::open) }
        }
    } else {
        BackHandler { home() }
        Column(Modifier.fillMaxSize().statusBarsPadding()) {
            Column(Modifier.fillMaxWidth().padding(horizontal=LameSpacing.medium)) {
                LameSecondaryButton("Kembali ke Beranda",::home,Modifier.fillMaxWidth())
                reference?.let { Text("Rujukan transaksi: $it",style=LameTypography.caption)
                    Text("Pilih ID ini di modul; muat saat online jika belum tersimpan.",style=LameTypography.caption) }
            }
            Box(Modifier.weight(1f)) {
                when(target) {
                    "purchases" -> PurchaseApp(container,onFinance={open("supplier_finance",null)},onInventory={open("inventory",null)},onSales={open("sales",null)},initialBusiness=s.identity!!.business,onField=::home)
                    "supplier_finance" -> FinanceApp(container,initialBusiness=s.identity!!.business,onExit=::home)
                    "inventory" -> InventoryApp(container,initialBusiness=s.identity!!.business,onExit=::home)
                    "sales", "customer_receivables" -> SalesApp(container,initialBusiness=s.identity!!.business,onExit=::home)
                    "weighing" -> if(canWeigh) FieldApp(container, connectOwner=::home) else Column(Modifier.padding(LameSpacing.medium)) {
                        Text("Perangkat timbang belum terhubung ke usaha dan pengguna ini.")
                        Text("Aktivitas server tetap terlihat di Beranda. Hubungi pengelola untuk akses Timbang yang sesuai.")
                    }
                }
            }
        }
    }
}
