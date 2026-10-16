package id.lame.app.sales.sync

import id.lame.app.sales.*
import id.lame.app.weighing.data.CatalogItem
import okhttp3.*
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody.Companion.toRequestBody
import retrofit2.*
import retrofit2.http.*
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import java.text.SimpleDateFormat
import java.util.*
import java.util.concurrent.TimeUnit

interface SalesApi {
 @GET("v1/sales/capabilities") suspend fun capabilities(@Header("Authorization") auth:String):retrofit2.Response<SalesCapabilities>
 @GET("v1/weighing/catalog") suspend fun catalog(@Header("Authorization") auth:String,@Query("after") after:String?):List<CatalogItem>
 @GET("v1/sales/customers") suspend fun customers(@Header("Authorization") auth:String,@Query("after") after:String?):SalesCustomers
 @GET("v1/sales/customers/{id}") suspend fun customer(@Header("Authorization") auth:String,@Path("id") id:String):SalesCustomer
 @GET("v1/sales/details/{id}") suspend fun detail(@Header("Authorization") auth:String,@Path("id") id:String):SalesDetail
 @GET("v1/sales/reviews/{id}") suspend fun review(@Header("Authorization") auth:String,@Path("id") id:String):SalesReview
 @GET("v1/sales/receivables/{id}") suspend fun position(@Header("Authorization") auth:String,@Path("id") id:String):ReceivablePosition
 @GET("v1/sales/receivables/{id}/history") suspend fun history(@Header("Authorization") auth:String,@Path("id") id:String,@Query("after") after:String?):ReceivableHistory
 @GET("v1/sales/receipts/{kind}/{id}") suspend fun receipt(@Header("Authorization") auth:String,@Path("kind") kind:String,@Path("id") id:String):SalesReceipt
 @POST suspend fun send(@Header("Authorization") auth:String,@Url path:String,@Body body:RequestBody):SalesReceipt
}
fun salesApi(url:String):SalesApi=Retrofit.Builder().baseUrl(url).client(OkHttpClient.Builder().connectTimeout(5,TimeUnit.SECONDS).readTimeout(20,TimeUnit.SECONDS).callTimeout(30,TimeUnit.SECONDS).build())
 .addConverterFactory(salesJson.asConverterFactory("application/json".toMediaType())).build().create(SalesApi::class.java)
interface SalesTransport {
 suspend fun capabilities(b:String):VerifiedSalesAccess
 suspend fun catalog(b:String):List<CatalogItem>
 suspend fun customers(b:String,after:String?):SalesCustomers
 suspend fun customer(b:String,id:String):SalesCustomer
 suspend fun detail(b:String,id:String):SalesDetail
 suspend fun review(b:String,id:String):SalesReview
 suspend fun position(b:String,id:String):ReceivablePosition
 suspend fun history(b:String,id:String,after:String?):ReceivableHistory
 suspend fun receipt(b:String,kind:String,id:String):SalesReceipt
 suspend fun send(b:String,kind:String,body:String):SalesReceipt
}
class HttpSalesTransport(private val api:SalesApi,private val auth:(String)->String):SalesTransport {
 override suspend fun capabilities(b:String):VerifiedSalesAccess {
  val start=android.os.SystemClock.elapsedRealtime();val r=api.capabilities(auth(b));if(!r.isSuccessful)throw HttpException(r)
  val time=r.headers()["Date"]?.let{runCatching{SimpleDateFormat("EEE, dd MMM yyyy HH:mm:ss zzz",Locale.US).apply{isLenient=false;timeZone=TimeZone.getTimeZone("GMT")}.parse(it)?.time}.getOrNull()}?:throw SalesFault("SERVER_TIME_REQUIRED")
  return VerifiedSalesAccess(r.body()?:throw SalesFault("INVALID_ACCESS"),time+1000+android.os.SystemClock.elapsedRealtime()-start)
 }
 override suspend fun catalog(b:String):List<CatalogItem>{val rows=mutableListOf<CatalogItem>();val ids=mutableSetOf<String>();var cursor:String?=null
  do{val page=api.catalog(auth(b),cursor);page.forEach{if(it.businessId!=b||!ids.add(it.id))throw SalesFault("INVALID_CATALOG");if(it.kind in setOf("COMMODITY","GRADE"))rows.add(it)};cursor=if(page.size==100)page.last().id else null;if(ids.size>100000)throw SalesFault("CACHE_LIMIT")}while(cursor!=null);return rows}
 override suspend fun customers(b:String,after:String?)=api.customers(auth(b),after)
 override suspend fun customer(b:String,id:String)=api.customer(auth(b),id)
 override suspend fun detail(b:String,id:String)=api.detail(auth(b),id)
 override suspend fun review(b:String,id:String)=api.review(auth(b),id)
 override suspend fun position(b:String,id:String)=api.position(auth(b),id)
 override suspend fun history(b:String,id:String,after:String?)=api.history(auth(b),id,after)
 override suspend fun receipt(b:String,kind:String,id:String)=api.receipt(auth(b),kind,id)
 override suspend fun send(b:String,kind:String,body:String):SalesReceipt {
  val path=when(kind){"CUSTOMER"->"customers/commands";"DRAFT"->"drafts/commands";"REVIEW"->"reviews";"FINALIZE"->"finalizations";"PAYMENT"->"payments";else->throw SalesFault("INVALID_KIND")}
  return api.send(auth(b),"v1/sales/$path",body.toRequestBody("application/json".toMediaType()))
 }
}
