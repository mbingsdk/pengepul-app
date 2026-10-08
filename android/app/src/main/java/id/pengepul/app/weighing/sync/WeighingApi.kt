package id.pengepul.app.weighing.sync

import id.pengepul.app.weighing.data.CatalogItem
import id.pengepul.app.weighing.data.Workspace
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import retrofit2.http.*
import java.util.concurrent.TimeUnit

interface WeighingApi {
    @GET("v1/weighing/bootstrap") suspend fun bootstrap(@Header("Authorization") authorization: String): Workspace
    @POST("v1/weighing/operations") suspend fun send(@Header("Authorization") authorization: String, @Body operation: WeighingOperation): OperationReceipt
    @GET("v1/weighing/catalog") suspend fun catalog(@Header("Authorization") authorization: String, @Query("after") after: String?): List<CatalogItem>
}
fun weighingApi(baseUrl: String): WeighingApi = Retrofit.Builder().baseUrl(baseUrl)
    .client(OkHttpClient.Builder().connectTimeout(5, TimeUnit.SECONDS).readTimeout(15, TimeUnit.SECONDS).callTimeout(20, TimeUnit.SECONDS).build())
    .addConverterFactory(weighingJson.asConverterFactory("application/json".toMediaType())).build().create(WeighingApi::class.java)
