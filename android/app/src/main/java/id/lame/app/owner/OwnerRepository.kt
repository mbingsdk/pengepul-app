package id.lame.app.owner

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.transformLatest
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import retrofit2.HttpException
import java.io.IOException

data class OwnerView(val overview: OwnerOverview? = null, val knowledge: String = "UNKNOWN", val problem: String? = null)
class OwnerRepository(private val db: AppDatabase, private val transport: OwnerTransport,
    private val clock: () -> Long = System::currentTimeMillis) {
    private val access = OwnerAccess(db)
    private val mutex = Mutex()
    suspend fun identities() = access.all().filter { it.remaining(clock()) > 0 }.map { it.identity }.distinct()
    private suspend fun grants(i: OwnerIdentity) = ownerGrants(access.all(),i,clock())
    suspend fun permittedSections(i: OwnerIdentity): Set<String> {
        val gs = grants(i)
        return ownerSections.filter { section -> gs.any { it.permits(section) } }.toSet()
    }
    suspend fun cached(i: OwnerIdentity): OwnerView = db.withTransaction {
        val gs = grants(i); val row = db.ownerDao().get(i.business,i.actor)
        if(gs.isEmpty()) return@withTransaction OwnerView(knowledge="ACCESS_REQUIRED")
        if(row == null || row.binding != ownerBinding(gs)) return@withTransaction OwnerView()
        try {
            val o = decodeOwner(row.payload,i.business)
            if(o.snapshot != row.snapshotId || o.observed != row.observedAt) throw OwnerFault("INVALID_RESPONSE")
            checkScopes(o,gs)
            OwnerView(o,"LAST_KNOWN")
        } catch(_: OwnerFault) { OwnerView(problem="INVALID_RESPONSE") }
    }
    private fun checkScopes(o: OwnerOverview, gs: List<OwnerGrant>) {
        if(o.sections.any { (key,s) -> s.status != "ACCESS_REQUIRED" && gs.none { it.permits(key) } }) throw OwnerFault("INVALID_RESPONSE")
    }
    @OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
    fun watch(i: OwnerIdentity) = db.invalidationTracker.createFlow("owner_overviews","purchase_access","finance_access","inventory_access","sales_access").transformLatest {
        emit(cached(i))
        // One local expiry alarm per grant boundary. This never polls the API.
        while(true) {
            val next = grants(i).minOfOrNull { it.remaining(clock()) } ?: break
            delay(next.coerceAtLeast(1)); emit(cached(i))
        }
    }
    suspend fun refresh(i: OwnerIdentity): OwnerView = mutex.withLock {
        val gs = grants(i)
        if(gs.isEmpty()) return@withLock OwnerView(knowledge="ACCESS_REQUIRED")
        try {
            val raw = transport.read(gs); val o = withContext(Dispatchers.Default) { decodeOwner(raw,i.business) }; checkScopes(o,gs)
            db.withTransaction {
                if(grants(i) != gs) throw OwnerFault("ACCESS_REQUIRED")
                // One replacement: inaccessible sections cannot inherit an older snapshot.
                db.ownerDao().save(OwnerCache(i.business,i.actor,ownerBinding(gs),o.snapshot,o.observed,raw))
            }
            OwnerView(o,"AVAILABLE")
        } catch(e: CancellationException) { throw e }
        catch(e: HttpException) {
            if(e.code() in setOf(401,403)) {
                db.withTransaction { access.block(gs.first()); db.ownerDao().clear(i.business,i.actor) }
                OwnerView(knowledge="ACCESS_REQUIRED")
            } else OwnerView(problem="UNAVAILABLE")
        } catch(_: IOException) { cached(i).copy(problem="OFFLINE") }
        catch(e: OwnerFault) {
            if(e.code == "ACCESS_REQUIRED") {
                db.ownerDao().clear(i.business,i.actor); OwnerView(knowledge="ACCESS_REQUIRED")
            } else OwnerView(problem="INVALID_RESPONSE")
        } catch(_: Exception) { OwnerView(problem="UNAVAILABLE") }
    }
}
