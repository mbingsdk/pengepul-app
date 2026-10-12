package id.pengepul.app.weighing.sync

import android.content.Context
import androidx.work.WorkerParameters

/** Delegates old persisted work to the current, unchanged weighing sync engine. */
class WeighingWorker(context: Context, parameters: WorkerParameters) :
    id.lame.app.weighing.sync.WeighingWorker(context, parameters)
