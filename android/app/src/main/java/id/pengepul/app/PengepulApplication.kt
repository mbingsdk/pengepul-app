package id.pengepul.app

import android.app.Application
import id.pengepul.app.core.AppContainer

class PengepulApplication : Application() {
    val container: AppContainer by lazy { AppContainer(this) }
    override fun onCreate() {
        super.onCreate()
        container.weighingWork.recover()
    }
}
