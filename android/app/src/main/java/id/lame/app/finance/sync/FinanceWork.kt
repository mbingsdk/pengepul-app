package id.lame.app.finance.sync

import android.content.Context
import androidx.work.*
import id.lame.app.LameApplication
import java.util.concurrent.TimeUnit

class FinanceWork(context: Context) {
    private val manager = WorkManager.getInstance(context)
    private val constraints = Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()
    fun enqueue() {
        manager.enqueueUniqueWork("finance-upload", ExistingWorkPolicy.APPEND_OR_REPLACE,
            OneTimeWorkRequestBuilder<FinanceWorker>().setConstraints(constraints)
                .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS).build())
    }
    fun recover() {
        manager.enqueueUniquePeriodicWork("finance-recovery", ExistingPeriodicWorkPolicy.KEEP,
            PeriodicWorkRequestBuilder<FinanceWorker>(15, TimeUnit.MINUTES).setConstraints(constraints).build())
        enqueue()
    }
}
class FinanceWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    override suspend fun doWork(): Result = when ((applicationContext as LameApplication).container.financeSync.flush()) {
        FinanceSyncResult.Retry -> Result.retry()
        else -> Result.success()
    }
}
