package id.lame.app.owner

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import retrofit2.http.Streaming
import okhttp3.OkHttpClient
import okhttp3.ResponseBody
import retrofit2.Retrofit
import retrofit2.http.GET
import retrofit2.http.HeaderMap
import retrofit2.http.Query
import java.util.concurrent.TimeUnit

interface OwnerApi {
    @Streaming
    @GET("v1/owner/daily-report") suspend fun daily(@HeaderMap headers: Map<String,String>, @Query("date") date: String): ResponseBody
    @Streaming
    @GET("v1/owner/overview") suspend fun overview(@HeaderMap headers: Map<String, String>): ResponseBody
}
fun ownerApi(url: String): OwnerApi = Retrofit.Builder().baseUrl(url)
    .client(OkHttpClient.Builder().followRedirects(false).followSslRedirects(false)
        .connectTimeout(5, TimeUnit.SECONDS).readTimeout(15, TimeUnit.SECONDS).callTimeout(20, TimeUnit.SECONDS).build())
    .build().create(OwnerApi::class.java)
fun interface OwnerTransport { suspend fun read(grants: List<OwnerGrant>): String }
// Called only inside transport. Never expose headers to Room, UI, logs or exceptions.
fun ownerHeaders(grants: List<OwnerGrant>, authorization: (String, String) -> String): Map<String, String> {
    if(grants.isEmpty() || grants.map { it.identity }.distinct().size != 1 || grants.map { it.module }.distinct().size != grants.size) throw OwnerFault("ACCESS_REQUIRED")
    val names = mapOf("purchase" to "X-Lame-Purchase-Authorization", "finance" to "X-Lame-Finance-Authorization", "inventory" to "X-Lame-Inventory-Authorization", "sales" to "X-Lame-Sales-Authorization")
    return grants.mapIndexed { i,g ->
        val header = names[g.module] ?: throw OwnerFault("ACCESS_REQUIRED")
        val value = try { authorization(g.module,g.identity.business) } catch(_: Exception) { throw OwnerFault("ACCESS_REQUIRED") }
        if(!Regex("Bearer [A-Za-z0-9._~+/-]{32,256}={0,2}").matches(value) || value.length > 263) throw OwnerFault("ACCESS_REQUIRED")
        (if(i == 0) "Authorization" else header) to value
    }.toMap()
}
class HttpOwnerTransport(private val api: OwnerApi, private val authorization: (String,String)->String): OwnerTransport {
    override suspend fun read(grants: List<OwnerGrant>): String = withContext(Dispatchers.IO) { api.overview(ownerHeaders(grants,authorization)).use { body ->
        // Bound allocations, including a malicious/chunked response. The normal 10000-row
        // section limit remains authoritative; oversized snapshots fail, never truncate.
        val source = body.source(); source.request(32L * 1024 * 1024 + 1)
        if(source.buffer.size > 32L * 1024 * 1024) throw OwnerFault("INVALID_RESPONSE")
        source.readUtf8()
    } }
}

fun interface DailyTransport { suspend fun read(grants: List<OwnerGrant>, date: String): String }
class HttpDailyTransport(private val api: OwnerApi, private val authorization: (String,String)->String): DailyTransport {
    override suspend fun read(grants: List<OwnerGrant>, date: String): String = withContext(Dispatchers.IO) {
        api.daily(ownerHeaders(grants,authorization),date).use { body ->
            val source=body.source(); source.request(32L*1024*1024+1)
            if(source.buffer.size>32L*1024*1024) throw OwnerFault("INVALID_RESPONSE")
            source.readUtf8()
        }
    }
}
