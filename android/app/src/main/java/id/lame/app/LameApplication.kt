package id.lame.app

import android.app.Application
import id.lame.app.core.AppContainer

class LameApplication : Application() {
    val container: AppContainer by lazy { AppContainer(this) }
    override fun onCreate() {
        super.onCreate()
        container.weighingWork.recover()
        container.purchaseWork.recover()
        container.financeWork.recover()
    }
}
