package id.pengepul.app.core

import android.content.Context
import androidx.datastore.preferences.preferencesDataStore
import androidx.room.Room
import id.pengepul.app.BuildConfig
import id.pengepul.app.core.local.AppDatabase
import id.pengepul.app.core.network.NetworkModule
import id.pengepul.app.core.sync.FoundationWork
import id.pengepul.app.weighing.data.*
import id.pengepul.app.weighing.sync.*
import java.security.GeneralSecurityException

private val Context.preferences by preferencesDataStore(name = "preferences")

// Manual application-scoped composition keeps DI simple at this stage.
class AppContainer(context: Context) {
    private val appContext = context.applicationContext
    val database: AppDatabase by lazy {
        Room.databaseBuilder(appContext, AppDatabase::class.java, "pengepul.db")
            .addMigrations(WEIGHING_MIGRATION_1_2).addCallback(WEIGHING_CALLBACK).build()
    }
    val preferences by lazy { appContext.preferences }
    val healthApi by lazy { NetworkModule.healthApi(BuildConfig.API_BASE_URL) }
    val installationRepository by lazy { InstallationRepository(database.installationDao()) }
    val foundationWork by lazy { FoundationWork(appContext) }
    val weighingWork by lazy { WeighingWork(appContext) }
    val weighingRepository by lazy { WeighingRepository(database) { weighingWork.enqueue() } }
    val deviceCredentials by lazy { DeviceCredentials(appContext) }
    val weighingApi by lazy { weighingApi(BuildConfig.API_BASE_URL) }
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
