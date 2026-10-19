package id.lame.app.owner

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.transformLatest
import retrofit2.HttpException
import java.io.IOException

data class DailyView(val report: DailyReport? = null,val binding: String? = null,val problem: String? = null)
class DailyRepository(private val db: AppDatabase,private val transport: DailyTransport,
    private val clock:()->Long=System::currentTimeMillis) {
    private val access=OwnerAccess(db)
    private suspend fun grants(i:OwnerIdentity)=ownerGrants(access.all(),i,clock())
    @OptIn(ExperimentalCoroutinesApi::class)
    fun watchAccess(i:OwnerIdentity)=db.invalidationTracker.createFlow("purchase_access","finance_access","inventory_access","sales_access").transformLatest {
        while(true) {val gs=grants(i);emit(if(gs.isEmpty())null else ownerBinding(gs));val wait=gs.minOfOrNull {it.remaining(clock())} ?: break;delay(wait.coerceAtLeast(1))}
    }
    suspend fun read(i:OwnerIdentity,date:String):DailyView {
        if(!validDailyDate(date))return DailyView(problem="INVALID_DATE")
        val gs=grants(i);if(gs.isEmpty())return DailyView(problem="ACCESS_REQUIRED")
        return try {
            val raw=transport.read(gs,date);val report=withContext(Dispatchers.Default){decodeDaily(raw,i.business,date)}
            if(report.sections.any { (k,s)->s.status!="ACCESS_REQUIRED" && gs.none {it.permits(k)} })throw OwnerFault("INVALID_RESPONSE")
            db.withTransaction {if(grants(i)!=gs)throw OwnerFault("ACCESS_REQUIRED")}
            DailyView(report,ownerBinding(gs))
        }catch(e:CancellationException){throw e}
        catch(e:HttpException){
            if(e.code() in setOf(401,403)) {db.withTransaction{access.block(gs.first());db.ownerDao().clear(i.business,i.actor)};DailyView(problem="ACCESS_REQUIRED")}
            else DailyView(problem="UNAVAILABLE")
        }catch(_:IOException){DailyView(problem="OFFLINE")}
        catch(e:OwnerFault){DailyView(problem=e.code)}
        catch(_:Exception){DailyView(problem="UNAVAILABLE")}
    }
}
