package id.lame.app.purchase.sync

import android.content.Context
import androidx.work.*
import id.lame.app.LameApplication
import java.util.concurrent.TimeUnit

class PurchaseWork(context: Context) {
    private val manager = WorkManager.getInstance(context)
    private val constraints = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()
    fun enqueue() {
        manager.enqueueUniqueWork("purchase-upload", ExistingWorkPolicy.APPEND_OR_REPLACE,
            OneTimeWorkRequestBuilder<PurchaseWorker>().setConstraints(constraints)
                .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS).build())
    }
    fun recover() {
        manager.enqueueUniquePeriodicWork("purchase-recovery", ExistingPeriodicWorkPolicy.KEEP,
            PeriodicWorkRequestBuilder<PurchaseWorker>(15, TimeUnit.MINUTES).setConstraints(constraints).build())
        enqueue()
    }
}
class PurchaseWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    override suspend fun doWork(): Result = when ((applicationContext as LameApplication).container.purchaseSync.flush()) {
        PurchaseSyncResult.Retry -> Result.retry()
        else -> Result.success()
    }
}
