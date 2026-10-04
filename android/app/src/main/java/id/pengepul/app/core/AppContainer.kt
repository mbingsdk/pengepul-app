package id.pengepul.app.core

import android.content.Context
import androidx.datastore.preferences.preferencesDataStore
import androidx.room.Room
import id.pengepul.app.BuildConfig
import id.pengepul.app.core.local.AppDatabase
import id.pengepul.app.core.network.NetworkModule
import id.pengepul.app.core.sync.FoundationWork

private val Context.preferences by preferencesDataStore(name = "preferences")

// Manual application-scoped composition keeps DI simple at this stage.
class AppContainer(context: Context) {
    private val appContext = context.applicationContext
    val database: AppDatabase by lazy {
        Room.databaseBuilder(appContext, AppDatabase::class.java, "pengepul.db").build()
    }
    val preferences by lazy { appContext.preferences }
    val healthApi by lazy { NetworkModule.healthApi(BuildConfig.API_BASE_URL) }
    val installationRepository by lazy { InstallationRepository(database.installationDao()) }
    val foundationWork by lazy { FoundationWork(appContext) }
}
