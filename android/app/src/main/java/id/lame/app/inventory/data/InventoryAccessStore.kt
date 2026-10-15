package id.lame.app.inventory.data

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.inventory.*
import kotlinx.serialization.encodeToString

class InventoryAccessStore(private val database: AppDatabase, private val clock: () -> Long = System::currentTimeMillis) {
    suspend fun cache(value: VerifiedInventoryAccess) = database.withTransaction {
        val c = value.capabilities; val a = c.access; val dao = database.inventoryDao()
        listOf(a.businessId, a.userId, a.deviceId).forEach { if (inventoryId(it) != it) throw InventoryFault("INVALID_ACCESS") }
        if (c.policyVersion != "inventory-read-pilot-v1" || a.role !in setOf("OWNER", "ADMIN") || c.cutoverState !in setOf("ACTIVE", "DISABLED") ||
            a.capabilities.isEmpty() || !inventoryScopes.containsAll(a.capabilities) || inventoryTime(a.grantExpiresAt) <= value.serverTime) throw InventoryFault("ACCESS_REQUIRED")
        val old = dao.access(a.businessId)
        if (old != null && (old.userId != a.userId || old.deviceId != a.deviceId)) throw InventoryFault("IDENTITY_CHANGED")
        dao.saveAccess(InventoryAccess(a.businessId, a.userId, a.deviceId, a.role, inventoryJson.encodeToString(a.capabilities.sorted()),
            inventoryTime(a.grantExpiresAt), value.serverTime, clock(), c.cutoverState))
    }
    suspend fun require(b: String, scope: String? = null, active: Boolean = false): InventoryAccess {
        val a = database.inventoryDao().access(b) ?: throw InventoryFault("ACCESS_REQUIRED")
        val elapsed = clock() - a.fetchedAt
        if (a.blocked || a.role !in setOf("OWNER", "ADMIN") || elapsed < 0 || elapsed >= a.expiresAt - a.serverTime) throw InventoryFault("ACCESS_REQUIRED")
        if (scope != null && scope !in inventoryJson.decodeFromString<List<String>>(a.scopes)) throw InventoryFault("FORBIDDEN")
        if (active && a.cutover != "ACTIVE") throw InventoryFault("INVENTORY_INACTIVE")
        return a
    }
}
