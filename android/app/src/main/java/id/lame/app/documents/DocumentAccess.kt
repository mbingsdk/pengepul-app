package id.lame.app.documents

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.transformLatest
import kotlinx.serialization.json.Json

// Select exactly one source module; never compose Owner Overview credentials.
class DocumentAccess(private val db: AppDatabase, private val clock: () -> Long = System::currentTimeMillis) {
    suspend fun grant(kind: DocumentKind, business: String): DocumentGrant? = db.withTransaction {
        when (kind.module) {
            "purchase" -> db.purchaseDao().access(business)?.let { DocumentGrant(it.businessId, it.userId, it.deviceId, it.role,
                emptySet(), it.expiresAt, it.serverTime, it.fetchedAt, it.blocked, kind.module) }
            "finance" -> db.financeDao().access(business)?.let { DocumentGrant(it.businessId, it.userId, it.deviceId, it.role,
                Json.decodeFromString<List<String>>(it.scopes).toSet(), it.expiresAt, it.serverTime, it.fetchedAt, it.blocked, kind.module) }
            else -> db.salesDao().access(business)?.let { DocumentGrant(it.businessId, it.userId, it.deviceId, it.role,
                Json.decodeFromString<List<String>>(it.scopes).toSet(), it.expiresAt, it.serverTime, it.fetchedAt, it.blocked, kind.module) }
        }
    }
    suspend fun require(ref: DocumentRef): DocumentGrant =
        grant(ref.kind, ref.business)?.takeIf { it.permits(ref, clock()) } ?: throw DocumentFault("ACCESS_REQUIRED")
    @OptIn(ExperimentalCoroutinesApi::class)
    fun watch(ref: DocumentRef) = db.invalidationTracker.createFlow(when (ref.kind.module) {
        "purchase" -> "purchase_access"; "finance" -> "finance_access"; else -> "sales_access"
    }).transformLatest {
        val g = grant(ref.kind, ref.business)
        emit(g?.takeIf { it.permits(ref, clock()) })
        if (g != null && g.permits(ref, clock())) { delay(g.remaining(clock()).coerceAtLeast(1)); emit(null) }
    }
    suspend fun block(ref: DocumentRef, original: DocumentGrant) = db.withTransaction {
        if (grant(ref.kind, ref.business) == original) when (ref.kind.module) {
            "purchase" -> db.purchaseDao().blockAccess(ref.business)
            "finance" -> db.financeDao().block(ref.business)
            else -> db.salesDao().block(ref.business)
        }
    }
}
