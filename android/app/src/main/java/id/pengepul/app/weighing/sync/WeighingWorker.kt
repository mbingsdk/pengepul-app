package id.pengepul.app.weighing.sync

import android.content.Context
import androidx.work.WorkerParameters

// WorkManager persists this class name. Delegate old queued jobs to the current sync.
class WeighingWorker(context: Context, parameters: WorkerParameters) :
    id.lame.app.weighing.sync.WeighingWorker(context, parameters)
