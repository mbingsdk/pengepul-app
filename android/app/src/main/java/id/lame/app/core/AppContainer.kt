package id.lame.app.core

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
import java.security.GeneralSecurityException

private val Context.preferences by preferencesDataStore(name = "preferences")

// Manual application-scoped composition keeps DI simple at this stage.
class AppContainer(context: Context) {
    private val appContext = context.applicationContext
    val database: AppDatabase by lazy {
        Room.databaseBuilder(appContext, AppDatabase::class.java, BuildConfig.LOCAL_DATABASE_NAME)
            .addMigrations(WEIGHING_MIGRATION_1_2, PURCHASE_MIGRATION_2_3).addCallback(WEIGHING_CALLBACK).addCallback(PURCHASE_CALLBACK).build()
    }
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
