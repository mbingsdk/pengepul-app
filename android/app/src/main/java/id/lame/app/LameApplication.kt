package id.lame.app

import android.app.Application
import id.lame.app.core.AppContainer

class LameApplication : Application(), androidx.work.Configuration.Provider {
    override val workManagerConfiguration: androidx.work.Configuration
        get() = androidx.work.Configuration.Builder().setWorkerFactory(id.lame.app.core.sync.LameWorkerFactory()).build()
    val container: AppContainer by lazy { AppContainer(this) }
    override fun onCreate() {
        super.onCreate()
        container.weighingWork.recover()
        container.purchaseWork.recover()
        container.financeWork.recover()
        container.inventoryWork.recover()
        container.salesWork.recover()
    }
}
