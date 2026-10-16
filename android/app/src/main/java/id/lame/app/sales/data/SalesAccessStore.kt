package id.lame.app.sales.data
import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.sales.*
import id.lame.app.inventory.inventoryId
import kotlinx.serialization.encodeToString

class SalesAccessStore(private val db:AppDatabase,private val clock:()->Long=System::currentTimeMillis){
 suspend fun cache(v:VerifiedSalesAccess)=db.withTransaction {
  val c=v.capabilities;val a=c.access;listOf(a.businessId,a.userId,a.deviceId).forEach(::inventoryId)
  if(a.role !in setOf("OWNER","ADMIN")||a.capabilities.isEmpty()||!salesScopes.containsAll(a.capabilities)||c.inventoryState !in setOf("ACTIVE","DISABLED")||c.receivableState !in setOf("ACTIVE","DISABLED")||salesTime(a.grantExpiresAt)<=v.serverTime)throw SalesFault("ACCESS_REQUIRED")
  val old=db.salesDao().access(a.businessId);if(old!=null&&(old.userId!=a.userId||old.deviceId!=a.deviceId))throw SalesFault("IDENTITY_CHANGED")
  db.salesDao().saveAccess(SalesAccess(a.businessId,a.userId,a.deviceId,a.role,salesJson.encodeToString(a.capabilities.sorted()),salesTime(a.grantExpiresAt),v.serverTime,clock(),c.inventoryState,c.receivableState))
 }
 suspend fun require(b:String,scope:String?=null,kind:String?=null):SalesAccess {
  val a=db.salesDao().access(b)?:throw SalesFault("ACCESS_REQUIRED");val elapsed=clock()-a.fetchedAt
  if(a.blocked||a.role !in setOf("OWNER","ADMIN")||elapsed<0||elapsed>=a.expiresAt-a.serverTime)throw SalesFault("ACCESS_REQUIRED")
  if(scope!=null&&scope !in salesJson.decodeFromString<List<String>>(a.scopes))throw SalesFault("FORBIDDEN")
  if(kind in setOf("FINALIZE","PAYMENT")&&a.receivableState!="ACTIVE")throw SalesFault("CUSTOMER_RECEIVABLE_INACTIVE")
  if(kind=="FINALIZE"&&a.inventoryState!="ACTIVE")throw SalesFault("INVENTORY_INACTIVE")
  return a
 }
}
