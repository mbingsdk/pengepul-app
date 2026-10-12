package id.lame.app.purchase.sync

import kotlinx.serialization.json.JsonElement
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import retrofit2.http.*
import java.util.concurrent.TimeUnit

interface PurchaseApi {
    @GET("v1/weighing/sessions") suspend fun sessions(@Header("Authorization") authorization: String, @Query("after") after: String?): JsonElement
    @GET("v1/purchases/capabilities") suspend fun capabilities(@Header("Authorization") authorization: String): PurchaseCapabilities
    @GET("v1/purchases/sources/{session}") suspend fun source(@Header("Authorization") authorization: String, @Path("session") session: String): SourceManifest
    @POST("v1/purchases/operations") suspend fun send(@Header("Authorization") authorization: String, @Body exactBody: RequestBody): PurchaseReceipt
    @GET("v1/purchases") suspend fun list(@Header("Authorization") authorization: String, @Query("after") after: String?): JsonElement
    @GET("v1/purchases/{id}") suspend fun detail(@Header("Authorization") authorization: String, @Path("id") id: String): JsonElement
    @GET("v1/purchases/{id}/versions/{version}") suspend fun version(@Header("Authorization") authorization: String, @Path("id") id: String, @Path("version") version: String): JsonElement
    @GET("v1/purchases/{id}/versions/{version}/entries") suspend fun entries(@Header("Authorization") authorization: String, @Path("id") id: String, @Path("version") version: String, @Query("after_sequence") after: Long): JsonElement
}
fun purchaseApi(baseUrl: String): PurchaseApi = Retrofit.Builder().baseUrl(baseUrl)
    .client(OkHttpClient.Builder().connectTimeout(5, TimeUnit.SECONDS).readTimeout(20, TimeUnit.SECONDS).callTimeout(30, TimeUnit.SECONDS).build())
    .addConverterFactory(purchaseJson.asConverterFactory("application/json".toMediaType())).build().create(PurchaseApi::class.java)

interface PurchaseTransport {
    suspend fun capabilities(business: String): PurchaseCapabilities
    suspend fun source(business: String, session: String): SourceManifest
    suspend fun send(business: String, exactBody: String): PurchaseReceipt
}
class HttpPurchaseTransport(private val api: PurchaseApi, private val authorization: (String) -> String) : PurchaseTransport {
    override suspend fun capabilities(business: String) = api.capabilities(authorization(business))
    override suspend fun source(business: String, session: String) = api.source(authorization(business), session)
    override suspend fun send(business: String, exactBody: String) = api.send(authorization(business), exactBody.toRequestBody("application/json".toMediaType()))
}
