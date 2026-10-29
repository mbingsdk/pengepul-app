package id.lame.app.finance.sync

import id.lame.app.finance.*
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import retrofit2.*
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import retrofit2.http.*
import java.text.SimpleDateFormat
import java.util.Locale
import java.util.TimeZone
import java.util.concurrent.TimeUnit

interface FinanceApi {
    @GET("v1/weighing/catalog") suspend fun catalog(@Header("Authorization") authorization: String, @Query("after") after: String?): List<id.lame.app.weighing.data.CatalogItem>
    @GET("v1/supplier-finance/capabilities") suspend fun capabilities(@Header("Authorization") authorization: String): Response<FinanceCapabilities>
    @GET("v1/supplier-finance/suppliers/{supplier}/position") suspend fun position(@Header("Authorization") authorization: String, @Path("supplier") supplier: String): FinancePositionResponse
    @GET("v1/supplier-finance/suppliers/{supplier}/history") suspend fun history(@Header("Authorization") authorization: String, @Path("supplier") supplier: String, @Query("after") after: String?): FinanceHistoryPage
    @POST("v1/supplier-finance/operations") suspend fun send(@Header("Authorization") authorization: String, @Body body: RequestBody): FinanceReceipt
    @GET("v1/supplier-finance/operations/{id}") suspend fun receipt(@Header("Authorization") authorization: String, @Path("id") id: String): FinanceReceipt
}
fun financeApi(url: String): FinanceApi = Retrofit.Builder().baseUrl(url)
    .client(OkHttpClient.Builder().connectTimeout(5, TimeUnit.SECONDS).readTimeout(20, TimeUnit.SECONDS).callTimeout(30, TimeUnit.SECONDS).build())
    .addConverterFactory(financeJson.asConverterFactory("application/json".toMediaType())).build().create(FinanceApi::class.java)
interface FinanceTransport {
    suspend fun suppliers(business: String): List<id.lame.app.finance.data.FinanceSupplier> = emptyList()
    suspend fun capabilities(business: String): VerifiedFinanceAccess
    suspend fun position(business: String, supplier: String): FinancePositionResponse
    suspend fun history(business: String, supplier: String, after: String?): FinanceHistoryPage
    suspend fun send(business: String, body: String): FinanceReceipt
    suspend fun receipt(business: String, id: String): FinanceReceipt
}
class HttpFinanceTransport(private val api: FinanceApi, private val authorization: (String) -> String) : FinanceTransport {
    override suspend fun suppliers(business: String): List<id.lame.app.finance.data.FinanceSupplier> {
        val result = mutableListOf<id.lame.app.finance.data.FinanceSupplier>()
        val seen = mutableSetOf<String>(); var after: String? = null
        do {
            val page = api.catalog(authorization(business), after)
            for (row in page) {
                if (row.businessId != business || !seen.add(row.id)) throw FinanceFault("INVALID_CATALOG")
                if (row.kind == "SUPPLIER") result.add(id.lame.app.finance.data.FinanceSupplier(business, row.id, row.name, row.active))
            }
            // The shared weighing catalog endpoint returns up to 200 rows.
            after = if (page.size == 200) page.last().id else null
            if (seen.size > 100000) throw FinanceFault("CATALOG_LIMIT")
        } while (after != null)
        return result
    }
    override suspend fun capabilities(business: String): VerifiedFinanceAccess {
        val started = android.os.SystemClock.elapsedRealtime()
        val r = api.capabilities(authorization(business))
        if (!r.isSuccessful) throw HttpException(r)
        // Existing M2 contract uses the HTTP Date header, not the untrusted phone clock.
        val time = r.headers()["Date"]?.let { value -> runCatching {
            SimpleDateFormat("EEE, dd MMM yyyy HH:mm:ss zzz", Locale.US).apply { isLenient = false; timeZone = TimeZone.getTimeZone("GMT") }.parse(value)?.time
        }.getOrNull() } ?: throw FinanceFault("SERVER_TIME_REQUIRED")
        // Include the full request duration as a conservative transport-delay bound.
        return VerifiedFinanceAccess(r.body() ?: throw FinanceFault("INVALID_ACCESS"), time + 1000 + android.os.SystemClock.elapsedRealtime() - started)
    }
    override suspend fun position(business: String, supplier: String) = api.position(authorization(business), supplier)
    override suspend fun history(business: String, supplier: String, after: String?) = api.history(authorization(business), supplier, after)
    override suspend fun send(business: String, body: String) = api.send(authorization(business), body.toRequestBody("application/json".toMediaType()))
    override suspend fun receipt(business: String, id: String) = api.receipt(authorization(business), id)
}
