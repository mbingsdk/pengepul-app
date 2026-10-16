package id.lame.app.sales.sync

import android.content.Context
import androidx.work.*
import id.lame.app.LameApplication
import java.util.concurrent.TimeUnit

class SalesWork(context: Context) {
    private val manager = WorkManager.getInstance(context)
    private val constraints = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()
    fun enqueue() {
        manager.enqueueUniqueWork("sales-upload", ExistingWorkPolicy.APPEND_OR_REPLACE,
            OneTimeWorkRequestBuilder<SalesWorker>().setConstraints(constraints)
                .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS).build())
    }
    fun recover() {
        manager.enqueueUniquePeriodicWork("sales-recovery", ExistingPeriodicWorkPolicy.KEEP,
            PeriodicWorkRequestBuilder<SalesWorker>(15, TimeUnit.MINUTES).setConstraints(constraints).build())
        enqueue()
    }
}
class SalesWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    override suspend fun doWork(): Result = when ((applicationContext as LameApplication).container.salesSync.flush()) {
        SalesSyncResult.Retry -> Result.retry()
        else -> Result.success()
    }
}
