package id.lame.app.finance.data

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.finance.*
import kotlinx.serialization.encodeToString

class FinanceAccessStore(private val database: AppDatabase, private val clock: () -> Long = System::currentTimeMillis) {
    suspend fun cache(value: VerifiedFinanceAccess) = database.withTransaction {
        val c = value.capabilities; val a = c.access; val dao = database.financeDao()
        listOf(a.businessId, a.userId, a.deviceId).forEach { if (financeId(it) != it) throw FinanceFault("INVALID_ACCESS") }
        if (c.policyVersion != "supplier-finance-pilot-v1" || a.role !in setOf("OWNER", "ADMIN") || c.cutoverState !in setOf("ACTIVE", "DISABLED") ||
            a.capabilities.isEmpty() || !financeScopes.containsAll(a.capabilities) || financeTime(a.grantExpiresAt) <= value.serverTime) throw FinanceFault("ACCESS_REQUIRED")
        val old = dao.access(a.businessId)
        if (old != null && (old.userId != a.userId || old.deviceId != a.deviceId)) throw FinanceFault("IDENTITY_CHANGED")
        dao.saveAccess(FinanceAccess(a.businessId, a.userId, a.deviceId, a.role, financeJson.encodeToString(a.capabilities.sorted()),
            financeTime(a.grantExpiresAt), value.serverTime, clock(), c.cutoverState))
    }
    suspend fun require(b: String, scope: String? = null, active: Boolean = false): FinanceAccess {
        val a = database.financeDao().access(b) ?: throw FinanceFault("ACCESS_REQUIRED")
        val elapsed = clock() - a.fetchedAt
        if (a.blocked || a.role !in setOf("OWNER", "ADMIN") || elapsed < 0 || elapsed >= a.expiresAt - a.serverTime) throw FinanceFault("ACCESS_REQUIRED")
        if (scope != null && scope !in financeJson.decodeFromString<List<String>>(a.scopes)) throw FinanceFault("FORBIDDEN")
        if (active && a.cutover != "ACTIVE") throw FinanceFault("FINANCE_INACTIVE")
        return a
    }
}
