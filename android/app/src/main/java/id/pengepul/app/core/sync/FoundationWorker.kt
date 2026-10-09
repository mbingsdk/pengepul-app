package id.pengepul.app.core.sync

import android.content.Context
import androidx.work.WorkerParameters

// WorkManager persists this class name. Keep it loadable for legacy in-place upgrades.
class FoundationWorker(context: Context, parameters: WorkerParameters) :
    id.lame.app.core.sync.FoundationWorker(context, parameters)
