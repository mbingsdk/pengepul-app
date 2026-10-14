package id.lame.app.core.sync

import android.content.Context
import androidx.work.ListenableWorker
import androidx.work.WorkerFactory
import androidx.work.WorkerParameters
import id.lame.app.weighing.sync.WeighingWorker

/** Translate persisted pre-brand work names without retaining old source packages. */
class LameWorkerFactory : WorkerFactory() {
    fun workerClass(name: String): Class<out ListenableWorker>? = when (name) {
        "id.pengepul.app.core.sync.FoundationWorker" -> FoundationWorker::class.java
        "id.pengepul.app.weighing.sync.WeighingWorker" -> WeighingWorker::class.java
        else -> null
    }
    override fun createWorker(appContext: Context, workerClassName: String, workerParameters: WorkerParameters): ListenableWorker? =
        workerClass(workerClassName)?.getConstructor(Context::class.java, WorkerParameters::class.java)?.newInstance(appContext, workerParameters)
}
