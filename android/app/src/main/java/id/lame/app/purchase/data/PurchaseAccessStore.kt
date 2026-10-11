package id.lame.app.purchase.data

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.purchase.PurchaseFault
import id.lame.app.purchase.sync.*
import kotlinx.serialization.encodeToString

class PurchaseAccessStore(private val database: AppDatabase, private val clock: () -> Long = System::currentTimeMillis) {
    suspend fun cache(capabilities: PurchaseCapabilities) {
        val server = timestampMillis(capabilities.fetchedAt)
        val expiry = timestampMillis(capabilities.grantExpiresAt)
        if (capabilities.role !in setOf("OWNER", "ADMIN") || capabilities.rolePolicyVersion != "purchase-pilot-v1" || !capabilities.singleWriter || expiry <= server) {
            database.purchaseDao().blockAccess(capabilities.businessId)
            throw PurchaseFault("ACCESS_REQUIRED")
        }
        database.withTransaction {
            val old = database.purchaseDao().access(capabilities.businessId)
            if (old != null && (old.userId != capabilities.userId || old.deviceId != capabilities.deviceId)) throw PurchaseFault("DEVICE_NOT_OWNER")
            database.purchaseDao().saveAccess(PurchaseAccess(capabilities.businessId, capabilities.userId, capabilities.deviceId,
                capabilities.role, expiry, server, clock(), purchaseJson.encodeToString(capabilities.allowedActions)))
        }
    }
    suspend fun require(business: String, command: String? = null): PurchaseAccess {
        val value = database.purchaseDao().access(business) ?: throw PurchaseFault("ACCESS_REQUIRED")
        val elapsed = clock() - value.fetchedAt
        if (value.blocked || value.role !in setOf("OWNER", "ADMIN") || elapsed < 0 || elapsed >= value.expiresAt - value.serverTime)
            throw PurchaseFault("ACCESS_REQUIRED")
        if (command != null && command !in purchaseJson.decodeFromString<List<String>>(value.actions)) throw PurchaseFault("FORBIDDEN")
        return value
    }
}
