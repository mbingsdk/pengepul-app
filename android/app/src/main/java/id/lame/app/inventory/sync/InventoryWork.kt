package id.lame.app.inventory.sync

import android.content.Context
import androidx.work.*
import id.lame.app.LameApplication
import java.util.concurrent.TimeUnit

class InventoryWork(context: Context) {
    private val manager = WorkManager.getInstance(context)
    private val constraints = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()
    fun enqueue() {
        manager.enqueueUniqueWork("inventory-upload", ExistingWorkPolicy.APPEND_OR_REPLACE,
            OneTimeWorkRequestBuilder<InventoryWorker>().setConstraints(constraints)
                .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS).build())
    }
    fun recover() {
        manager.enqueueUniquePeriodicWork("inventory-recovery", ExistingPeriodicWorkPolicy.KEEP,
            PeriodicWorkRequestBuilder<InventoryWorker>(15, TimeUnit.MINUTES).setConstraints(constraints).build())
        enqueue()
    }
}
class InventoryWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    override suspend fun doWork(): Result = when ((applicationContext as LameApplication).container.inventorySync.flush()) {
        InventorySyncResult.Retry -> Result.retry()
        else -> Result.success()
    }
}
