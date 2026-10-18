package id.lame.app.owner

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.purchase.sync.sha256
import kotlinx.serialization.json.Json

// Capability metadata only. No bearer can enter this model or UI/cache state.
data class OwnerGrant(val module: String, val identity: OwnerIdentity, val device: String, val role: String,
    val scopes: Set<String>, val expires: Long, val server: Long, val fetched: Long, val blocked: Boolean,
    val activation: String = "") {
    fun remaining(now: Long): Long = try {
        val elapsed = Math.subtractExact(now, fetched)
        if(blocked || role !in setOf("OWNER", "ADMIN") || elapsed < 0) 0
        else Math.subtractExact(Math.subtractExact(expires, server), elapsed).coerceAtLeast(0)
    } catch(_: ArithmeticException) { 0 }
    fun permits(section: String) = when(section) {
        "weighing", "purchases" -> module == "purchase"
        "supplier_finance" -> module == "finance" && "finance.read" in scopes
        "inventory" -> module == "inventory" && "inventory.read" in scopes
        "sales" -> module == "sales" && "sales.read" in scopes
        "customer_receivables" -> module == "sales" && "receivable.read" in scopes
        else -> false
    }
}
fun ownerGrants(all: List<OwnerGrant>, identity: OwnerIdentity, now: Long) = all.filter { it.identity == identity && it.remaining(now) > 0 }.sortedBy { it.module }
fun ownerBinding(grants: List<OwnerGrant>) = sha256(grants.sortedBy { it.module }.joinToString("\n") { "${it.module}|${it.identity.business}|${it.identity.actor}|${it.device}|${it.role}|${it.scopes.sorted()}|${it.expires}|${it.server}|${it.fetched}|${it.activation}" })
class OwnerAccess(private val db: AppDatabase) {
    suspend fun all(): List<OwnerGrant> = db.withTransaction {
        fun scopes(s: String) = Json.decodeFromString<List<String>>(s).toSet()
        db.purchaseDao().contexts().map { OwnerGrant("purchase",OwnerIdentity(it.businessId,it.userId),it.deviceId,it.role,scopes(it.actions),it.expiresAt,it.serverTime,it.fetchedAt,it.blocked) } +
        db.financeDao().contexts().map { OwnerGrant("finance",OwnerIdentity(it.businessId,it.userId),it.deviceId,it.role,scopes(it.scopes),it.expiresAt,it.serverTime,it.fetchedAt,it.blocked,it.cutover) } +
        db.inventoryDao().contexts().map { OwnerGrant("inventory",OwnerIdentity(it.businessId,it.userId),it.deviceId,it.role,scopes(it.scopes),it.expiresAt,it.serverTime,it.fetchedAt,it.blocked,it.cutover) } +
        db.salesDao().contexts().map { OwnerGrant("sales",OwnerIdentity(it.businessId,it.userId),it.deviceId,it.role,scopes(it.scopes),it.expiresAt,it.serverTime,it.fetchedAt,it.blocked,it.inventoryState+":"+it.receivableState) }
    }
    suspend fun block(g: OwnerGrant) { when(g.module) {
        "purchase" -> db.purchaseDao().blockAccess(g.identity.business)
        "finance" -> db.financeDao().block(g.identity.business)
        "inventory" -> db.inventoryDao().block(g.identity.business)
        "sales" -> db.salesDao().block(g.identity.business)
    } }
}
