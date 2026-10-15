package id.lame.app.inventory.sync

import id.lame.app.inventory.*
import id.lame.app.inventory.data.InventoryCatalog
import id.lame.app.weighing.data.CatalogItem
import okhttp3.*
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody.Companion.toRequestBody
import retrofit2.*
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import retrofit2.http.*
import java.text.SimpleDateFormat
import java.util.*
import java.util.concurrent.TimeUnit

interface InventoryApi {
 @GET("v1/weighing/catalog") suspend fun catalog(@Header("Authorization") auth:String,@Query("after") after:String?):List<CatalogItem>
 @GET("v1/inventory/capabilities") suspend fun capabilities(@Header("Authorization") auth:String):retrofit2.Response<InventoryCapabilities>
 @GET("v1/inventory/stocks") suspend fun stocks(@Header("Authorization") auth:String):InventoryStocks
 @GET("v1/inventory/movements") suspend fun history(@Header("Authorization") auth:String,@Query("after") after:String?):InventoryHistoryPage
 @POST("v1/inventory/operations") suspend fun send(@Header("Authorization") auth:String,@Body body:RequestBody):InventoryReceipt
 @GET("v1/inventory/operations/{id}") suspend fun receipt(@Header("Authorization") auth:String,@Path("id") id:String):InventoryReceipt
}
fun inventoryApi(url:String):InventoryApi=Retrofit.Builder().baseUrl(url)
 .client(OkHttpClient.Builder().connectTimeout(5,TimeUnit.SECONDS).readTimeout(20,TimeUnit.SECONDS).callTimeout(30,TimeUnit.SECONDS).build())
 .addConverterFactory(inventoryJson.asConverterFactory("application/json".toMediaType())).build().create(InventoryApi::class.java)
interface InventoryTransport {
 suspend fun capabilities(business:String):VerifiedInventoryAccess
 suspend fun catalog(business:String):List<InventoryCatalog>
 suspend fun stocks(business:String):InventoryStocks
 suspend fun history(business:String,after:String?):InventoryHistoryPage
 suspend fun send(business:String,body:String):InventoryReceipt
 suspend fun receipt(business:String,id:String):InventoryReceipt
}
class HttpInventoryTransport(private val api:InventoryApi,private val authorization:(String)->String):InventoryTransport {
 override suspend fun capabilities(business:String):VerifiedInventoryAccess {
  val start=android.os.SystemClock.elapsedRealtime();val r=api.capabilities(authorization(business))
  if(!r.isSuccessful)throw HttpException(r)
  val time=r.headers()["Date"]?.let { runCatching { SimpleDateFormat("EEE, dd MMM yyyy HH:mm:ss zzz",Locale.US).apply { isLenient=false;timeZone=TimeZone.getTimeZone("GMT") }.parse(it)?.time }.getOrNull() } ?: throw InventoryFault("SERVER_TIME_REQUIRED")
  return VerifiedInventoryAccess(r.body() ?: throw InventoryFault("INVALID_ACCESS"),time+1000+android.os.SystemClock.elapsedRealtime()-start)
 }
 override suspend fun catalog(business:String):List<InventoryCatalog> {
  val result=mutableListOf<InventoryCatalog>();val seen=mutableSetOf<String>();var after:String?=null
  do { val page=api.catalog(authorization(business),after)
   for(row in page){if(row.businessId!=business || !seen.add(row.id))throw InventoryFault("INVALID_CATALOG");inventoryId(row.id)
    if(row.kind in setOf("COMMODITY","GRADE")) result.add(InventoryCatalog(business,row.id,row.kind,row.parentId,row.name,row.active))
   }
   after=if(page.size==100)page.last().id else null
   if(seen.size>100000)throw InventoryFault("CATALOG_LIMIT")
  }while(after!=null)
  return result
 }
 override suspend fun stocks(business:String)=api.stocks(authorization(business))
 override suspend fun history(business:String,after:String?)=api.history(authorization(business),after)
 override suspend fun send(business:String,body:String)=api.send(authorization(business),body.toRequestBody("application/json".toMediaType()))
 override suspend fun receipt(business:String,id:String)=api.receipt(authorization(business),id)
}
