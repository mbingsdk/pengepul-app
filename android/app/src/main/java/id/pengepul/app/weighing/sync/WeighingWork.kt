package id.pengepul.app.weighing.sync

import android.content.Context
import androidx.work.*
import id.pengepul.app.PengepulApplication
import java.util.concurrent.TimeUnit

class WeighingWork(context: Context) {
    private val manager = WorkManager.getInstance(context)
    private val constraints = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()
    fun enqueue() {
        val request = OneTimeWorkRequestBuilder<WeighingWorker>().setConstraints(constraints)
            .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS).build()
        manager.enqueueUniqueWork("weighing-upload", ExistingWorkPolicy.APPEND_OR_REPLACE, request)
    }
    fun recover() {
        manager.enqueueUniquePeriodicWork("weighing-recovery", ExistingPeriodicWorkPolicy.KEEP,
            PeriodicWorkRequestBuilder<WeighingWorker>(15, TimeUnit.MINUTES).setConstraints(constraints).build())
        enqueue()
    }
}
class WeighingWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    override suspend fun doWork(): Result {
        val container = (applicationContext as PengepulApplication).container
        return when (container.weighingSync.flush()) {
            SyncResult.Retry -> Result.retry()
            SyncResult.Complete, SyncResult.AccessRequired -> Result.success()
        }
    }
}
