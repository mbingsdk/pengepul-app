package id.lame.app.core

import id.lame.app.core.local.Installation
import id.lame.app.core.local.InstallationDao
import java.util.UUID

class InstallationRepository(private val dao: InstallationDao) {
    val installation = dao.observe()

    suspend fun initialize() {
        // Reopening the app never replaces its existing device identifier.
        dao.initialize(Installation(deviceId = UUID.randomUUID().toString()))
    }
}
