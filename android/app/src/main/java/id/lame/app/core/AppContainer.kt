package id.lame.app.core

import id.lame.app.owner.*
import android.content.Context
import androidx.datastore.preferences.preferencesDataStore
import androidx.room.Room
import id.lame.app.BuildConfig
import id.lame.app.core.local.AppDatabase
import id.lame.app.core.network.NetworkModule
import id.lame.app.core.sync.FoundationWork
import id.lame.app.weighing.data.*
import id.lame.app.weighing.sync.*
import id.lame.app.purchase.data.*
import id.lame.app.purchase.sync.*
import id.lame.app.purchase.PurchaseFault
import id.lame.app.finance.*
import id.lame.app.finance.data.*
import id.lame.app.finance.sync.*
import id.lame.app.sales.*
import id.lame.app.sales.data.*
import id.lame.app.sales.sync.*
import id.lame.app.inventory.*
import id.lame.app.inventory.data.*
import id.lame.app.inventory.sync.*
import androidx.room.withTransaction
import java.security.GeneralSecurityException

private val Context.preferences by preferencesDataStore(name = "preferences")

// Manual application-scoped composition keeps DI simple at this stage.
class AppContainer(context: Context) {
    private val appContext = context.applicationContext
    val authRepository by lazy { id.lame.app.auth.AuthRepository(id.lame.app.auth.authApi(BuildConfig.API_BASE_URL), id.lame.app.auth.AuthVault(appContext)) }
    val documentRepository by lazy {
        id.lame.app.documents.DocumentRepository(id.lame.app.documents.DocumentAccess(database),
            id.lame.app.documents.HttpDocumentTransport(BuildConfig.API_BASE_URL),
            java.io.File(appContext.cacheDir, "document-private")) { kind, business ->
            when (kind.module) {
                "purchase" -> purchaseCredentials.authorization(business)
                "finance" -> financeCredentials.authorization(business)
                "sales" -> salesCredentials.authorization(business)
                else -> throw id.lame.app.documents.DocumentFault("ACCESS_REQUIRED")
            }
        }
    }
    val database: AppDatabase by lazy {
        Room.databaseBuilder(appContext, AppDatabase::class.java, BuildConfig.LOCAL_DATABASE_NAME)
            .addMigrations(WEIGHING_MIGRATION_1_2, PURCHASE_MIGRATION_2_3, FINANCE_MIGRATION_3_4, FINANCE_UI_MIGRATION_4_5, INVENTORY_MIGRATION_5_6, SALES_MIGRATION_6_7, OWNER_MIGRATION_7_8).addCallback(WEIGHING_CALLBACK).addCallback(PURCHASE_CALLBACK).addCallback(FINANCE_CALLBACK).addCallback(FINANCE_UI_CALLBACK).addCallback(INVENTORY_CALLBACK).addCallback(SALES_CALLBACK).build()
    }
    val ownerRepository by lazy { OwnerRepository(database, HttpOwnerTransport(ownerApi(BuildConfig.API_BASE_URL)) { module, business ->
        when(module) {
            "purchase" -> purchaseCredentials.authorization(business)
            "finance" -> financeCredentials.authorization(business)
            "inventory" -> inventoryCredentials.authorization(business)
            "sales" -> salesCredentials.authorization(business)
            else -> throw OwnerFault("ACCESS_REQUIRED")
        }
    }) }
    val dailyRepository by lazy { DailyRepository(database, HttpDailyTransport(ownerApi(BuildConfig.API_BASE_URL)) { module, business ->
        when(module) {
            "purchase" -> purchaseCredentials.authorization(business)
            "finance" -> financeCredentials.authorization(business)
            "inventory" -> inventoryCredentials.authorization(business)
            "sales" -> salesCredentials.authorization(business)
            else -> throw OwnerFault("ACCESS_REQUIRED")
        }
    }) }
    val preferences by lazy { appContext.preferences }
    val healthApi by lazy { NetworkModule.healthApi(BuildConfig.API_BASE_URL) }
    val installationRepository by lazy { InstallationRepository(database.installationDao()) }
    val foundationWork by lazy { FoundationWork(appContext) }
    val weighingWork by lazy { WeighingWork(appContext) }
    val weighingRepository by lazy { WeighingRepository(database) { weighingWork.enqueue() } }
    val deviceCredentials by lazy { DeviceCredentials(appContext) }
    val weighingApi by lazy { weighingApi(BuildConfig.API_BASE_URL) }
    val purchaseWork by lazy { PurchaseWork(appContext) }
    val purchaseRepository by lazy { PurchaseRepository(database, { purchaseWork.enqueue() }) }
    val purchaseCredentials by lazy { PurchaseCredentials(appContext) }
    val purchaseApi by lazy { purchaseApi(BuildConfig.API_BASE_URL) }
    val purchaseTransport by lazy { HttpPurchaseTransport(purchaseApi) { business ->
        try { purchaseCredentials.authorization(business) } catch (_: GeneralSecurityException) { throw PurchaseFault("ACCESS_REQUIRED") }
    } }
    val purchaseSync by lazy { PurchaseSync(database, purchaseTransport) }
    val inventoryWork by lazy { InventoryWork(appContext) }
    val inventoryRepository by lazy { InventoryRepository(database) { inventoryWork.enqueue() } }
    val inventoryCredentials by lazy { InventoryCredentials(appContext) }
    val inventoryApi by lazy { inventoryApi(BuildConfig.API_BASE_URL) }
    val inventoryTransport by lazy { HttpInventoryTransport(inventoryApi) { business ->
        try { inventoryCredentials.authorization(business) } catch (_: GeneralSecurityException) { throw InventoryFault("ACCESS_REQUIRED") }
    } }
    val inventorySync by lazy { InventorySync(database, inventoryTransport) }
    // Verify the independent inventory grant before storing its encrypted bearer.
    suspend fun enrollInventory(token: String): String {
        val verified = HttpInventoryTransport(inventoryApi) { "Bearer $token" }.capabilities("")
        val business = verified.capabilities.access.businessId
        database.withTransaction {
            inventoryRepository.access.cache(verified)
            inventoryCredentials.save(business, token)
        }
        inventoryWork.enqueue()
        return business
    }
    val salesWork by lazy { SalesWork(appContext) }
    val salesRepository by lazy { SalesRepository(database) { salesWork.enqueue() } }
    val salesCredentials by lazy { SalesCredentials(appContext) }
    val salesApi by lazy { salesApi(BuildConfig.API_BASE_URL) }
    val salesTransport by lazy { HttpSalesTransport(salesApi) { b ->
        try { salesCredentials.authorization(b) } catch (_: GeneralSecurityException) { throw SalesFault("ACCESS_REQUIRED") }
    } }
    val salesSync by lazy { SalesSync(database, salesTransport) }
    suspend fun enrollSales(token:String):String {
        val v=HttpSalesTransport(salesApi) { "Bearer $token" }.capabilities("")
        val b=v.capabilities.access.businessId
        database.withTransaction { salesRepository.access.cache(v); salesCredentials.save(b,token) }
        salesWork.enqueue(); return b
    }
    val financeWork by lazy { FinanceWork(appContext) }
    val financeRepository by lazy { FinanceRepository(database) { financeWork.enqueue() } }
    val financeCredentials by lazy { FinanceCredentials(appContext) }
    val financeApi by lazy { financeApi(BuildConfig.API_BASE_URL) }
    val financeTransport by lazy { HttpFinanceTransport(financeApi) { business ->
        try { financeCredentials.authorization(business) } catch (_: GeneralSecurityException) { throw FinanceFault("ACCESS_REQUIRED") }
    } }
    val financeSync by lazy { FinanceSync(database, financeTransport) }
    // Operator entry point only. M3 intentionally has no enrollment or finance UI.
    suspend fun enrollFinance(token: String): String {
        val verified = HttpFinanceTransport(financeApi) { "Bearer $token" }.capabilities("")
        val business = verified.capabilities.access.businessId
        database.withTransaction {
            financeRepository.access.cache(verified)
            financeCredentials.save(business, token)
        }
        financeWork.enqueue()
        return business
    }
    // Separate pilot credential; never promotes or reuses a field-worker credential.
    suspend fun enrollPurchase(token: String): String {
        val capabilities = purchaseApi.capabilities("Bearer $token")
        val old = database.purchaseDao().access(capabilities.businessId)
        if (old != null && (old.deviceId != capabilities.deviceId || old.userId != capabilities.userId)) throw PurchaseFault("DEVICE_NOT_OWNER")
        purchaseCredentials.save(capabilities.businessId, token)
        purchaseRepository.access.cache(capabilities)
        purchaseCredentials.selectBusiness(capabilities.businessId)
        purchaseWork.enqueue()
        return capabilities.businessId
    }
    val weighingSync by lazy {
        SyncEngine(database, object : WeighingTransport {
            private fun authorization(): String = try {
                "Bearer " + (deviceCredentials.read() ?: throw DeviceAccessRequired())
            } catch (_: GeneralSecurityException) { throw DeviceAccessRequired() }
            override suspend fun send(operation: WeighingOperation) = weighingApi.send(authorization(), operation)
            override suspend fun catalog(after: String?) = weighingApi.catalog(authorization(), after)
        })
    }
}
