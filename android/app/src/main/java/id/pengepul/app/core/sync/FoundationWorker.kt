package id.pengepul.app.core.sync

import android.content.Context
import androidx.work.WorkerParameters

/** WorkManager persists class names. Keep this bridge for pre-Lame queued work. */
class FoundationWorker(context: Context, parameters: WorkerParameters) :
    id.lame.app.core.sync.FoundationWorker(context, parameters)
