package id.lame.app.core.sync

import android.content.Context
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import java.util.concurrent.TimeUnit

class FoundationWork(context: Context) {
    private val workManager = WorkManager.getInstance(context)

    // Not automatically scheduled. Real sync operations belong to Phase 1.
    fun enqueue() {
        val request = OneTimeWorkRequestBuilder<FoundationWorker>()
            .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
            .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 30, TimeUnit.SECONDS)
            .build()
        workManager.enqueueUniqueWork("foundation", ExistingWorkPolicy.KEEP, request)
    }
}

open class FoundationWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    // Deliberate no-op: no queue, uploads, or mutation delivery exists yet.
    override suspend fun doWork(): Result = Result.success()
}
