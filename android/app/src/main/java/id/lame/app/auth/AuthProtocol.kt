package id.lame.app.auth

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import retrofit2.http.*
import java.util.concurrent.TimeUnit

val authJson = Json { ignoreUnknownKeys = true; encodeDefaults = true }
@Serializable data class AuthAccount(val id: String, val kind: String, val name: String, val email: String, val phone: String,
    @SerialName("email_verified") val emailVerified: Boolean, @SerialName("phone_verified") val phoneVerified: Boolean,
    val permissions: List<String> = emptyList())
@Serializable data class AuthSession(val account: AuthAccount, @SerialName("session_id") val id: String,
    @SerialName("expires_at") val expiresAt: String, @SerialName("access_token") val token: String = "")
@Serializable data class AuthChallenge(@SerialName("challenge_id") val id: String, val delivery: String)
@Serializable data class AuthMembership(@SerialName("business_id") val businessId: String, val name: String, val role: String)
@Serializable data class AuthInvitation(val id: String, @SerialName("business_id") val businessId: String, val name: String,
    @SerialName("activation_method") val method: String, val status: String, @SerialName("expires_at") val expiresAt: String)
@Serializable data class AuthApplication(val id: String, val name: String, val status: String, val reason: String,
    @SerialName("business_id") val businessId: String)
@Serializable data class AuthItems<T>(val items: List<T>)
@Serializable data class AuthApplicationIntent(@SerialName("operation_id") val operationId: String, val name: String, val timezone: String)
@Serializable data class AuthReceipt(@SerialName("operation_id") val operationId: String, @SerialName("application_id") val applicationId: String = "", val status: String)
@Serializable data class AuthInstallation(@SerialName("installation_id") val id:String,val proof:String,@SerialName("business_id") val businessId:String="")
@Serializable data class AuthEnrollment(val id:String,@SerialName("business_id") val businessId:String,@SerialName("account_id") val accountId:String,
    @SerialName("device_id") val deviceId:String,val module:String,val token:String,val capabilities:List<String>,@SerialName("expires_at") val expiresAt:String)

interface AuthApi {
    @Headers("X-Lame-Client: ANDROID") @POST("v1/auth/installations") suspend fun installation(@Header("Authorization") token:String,@Body body:AuthInstallation):JsonObject
    @Headers("X-Lame-Client: ANDROID") @POST("v1/auth/device-access") suspend fun access(@Header("Authorization") token:String,@Body body:AuthInstallation):AuthItems<AuthEnrollment>
    @Headers("X-Lame-Client: ANDROID") @POST("v1/auth/login") suspend fun login(@Body body: JsonObject): AuthSession
    @Headers("X-Lame-Client: ANDROID") @POST("v1/auth/register") suspend fun register(@Body body: JsonObject): AuthChallenge
    @Headers("X-Lame-Client: ANDROID") @POST("v1/auth/challenges") suspend fun challenge(@Header("Authorization") token: String?, @Body body: JsonObject): AuthChallenge
    @Headers("X-Lame-Client: ANDROID") @POST("v1/auth/challenges/verify") suspend fun verify(@Header("Authorization") token: String?, @Body body: JsonObject): JsonObject
    @Headers("X-Lame-Client: ANDROID") @GET("v1/auth/session") suspend fun session(@Header("Authorization") token: String): AuthSession
    @Headers("X-Lame-Client: ANDROID") @POST("v1/auth/logout") suspend fun logout(@Header("Authorization") token: String, @Body body: JsonObject): JsonObject
    @Headers("X-Lame-Client: ANDROID") @GET("v1/auth/memberships") suspend fun memberships(@Header("Authorization") token: String): AuthItems<AuthMembership>
    @Headers("X-Lame-Client: ANDROID") @GET("v1/auth/invitations") suspend fun invitations(@Header("Authorization") token: String): AuthItems<AuthInvitation>
    @Headers("X-Lame-Client: ANDROID") @POST("v1/auth/invitations/activate") suspend fun activate(@Header("Authorization") token: String, @Body body: JsonObject): JsonObject
    @Headers("X-Lame-Client: ANDROID") @GET("v1/auth/applications") suspend fun applications(@Header("Authorization") token: String): AuthItems<AuthApplication>
    @Headers("X-Lame-Client: ANDROID") @POST("v1/auth/applications") suspend fun apply(@Header("Authorization") token: String, @Body body: AuthApplicationIntent): AuthReceipt
    @Headers("X-Lame-Client: ANDROID") @GET("v1/auth/operations") suspend fun receipt(@Header("Authorization") token: String, @Query("operation_id") id: String): AuthReceipt
}
fun authApi(baseUrl: String): AuthApi = Retrofit.Builder().baseUrl(baseUrl)
    .client(OkHttpClient.Builder().connectTimeout(5,TimeUnit.SECONDS).readTimeout(20,TimeUnit.SECONDS).callTimeout(30,TimeUnit.SECONDS).build())
    .addConverterFactory(authJson.asConverterFactory("application/json".toMediaType())).build().create(AuthApi::class.java)
