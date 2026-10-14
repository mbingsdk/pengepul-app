package id.lame.app.core.local

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.work.WorkerParameters
import id.lame.app.BuildConfig
import id.lame.app.core.AppContainer
import id.lame.app.core.sync.FoundationWorker
import id.lame.app.weighing.sync.DeviceCredentials
import id.lame.app.weighing.sync.WeighingWorker
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class BrandCompatibilityTest {
    @Test fun legacyWorkerClassNamesRemainInstantiable() {
        val app = ApplicationProvider.getApplicationContext<Context>() as androidx.work.Configuration.Provider
        assertTrue(app.workManagerConfiguration.workerFactory is id.lame.app.core.sync.LameWorkerFactory)
        for ((oldName, current) in listOf(
            "id.pengepul.app.core.sync.FoundationWorker" to FoundationWorker::class.java,
            "id.pengepul.app.weighing.sync.WeighingWorker" to WeighingWorker::class.java,
        )) {
            val mapped = id.lame.app.core.sync.LameWorkerFactory().workerClass(oldName)
            assertEquals(current, mapped)
            assertNotNull(mapped!!.getConstructor(Context::class.java, WorkerParameters::class.java))
        }
        assertNull(id.lame.app.core.sync.LameWorkerFactory().workerClass("unknown.Worker"))
    }

    @Test fun installationUsesMatchingDatabaseAndRetainsKeystoreCredential() {
        val context = ApplicationProvider.getApplicationContext<Context>()
        val legacy = context.packageName.startsWith("id.pengepul.app")
        assertEquals(if (legacy) "pengepul.db" else "lame.db", BuildConfig.LOCAL_DATABASE_NAME)
        val database = AppContainer(context).database
        try {
            assertEquals(context.getDatabasePath(BuildConfig.LOCAL_DATABASE_NAME).path,
                database.openHelper.writableDatabase.path)
            // Synthetic credential, never a provisioned server token.
            DeviceCredentials(context).save("brand-compatibility-test")
            assertEquals("brand-compatibility-test", DeviceCredentials(context).read())
        } finally {
            database.close()
            context.getSharedPreferences("weighing_credentials", Context.MODE_PRIVATE).edit().clear().commit()
        }
    }
}
