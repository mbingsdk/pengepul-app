package id.lame.app.auth

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.*
import retrofit2.HttpException
import java.util.UUID

data class AuthSnapshot(val session: AuthSession, val memberships: List<AuthMembership>, val invitations: List<AuthInvitation>, val applications: List<AuthApplication>)
class AuthFault(val code: String) : Exception(code)

class AuthRepository(private val api: AuthApi, private val storage: AuthStorage) {
    private val mutex = Mutex()
    private fun saved() = storage.read("session")?.let { authJson.decodeFromString<AuthSession>(it) }
    private fun bearer() = saved()?.let { "Bearer ${it.token}" } ?: throw AuthFault("ACCESS_REQUIRED")
    private fun save(s: AuthSession) {
        require(s.token.startsWith("lame_session_") && s.account.kind == "TENANT")
        storage.write("session",authJson.encodeToString(s))
    }
    suspend fun login(email: String,password: String) = withContext(Dispatchers.IO) {
        val session = api.login(buildJsonObject { put("email",email);put("password",password) })
        if (session.account.kind != "TENANT") throw AuthFault("PLATFORM_ACCOUNT")
        save(session)
    }
    suspend fun register(name: String,phone: String,email: String): AuthChallenge = withContext(Dispatchers.IO) {
        api.register(buildJsonObject { put("name",name);put("phone",phone);put("email",email) }).also(::checkDelivery)
    }
    suspend fun challenge(purpose: String,channel: String,contact: String = ""): AuthChallenge = withContext(Dispatchers.IO) {
        api.challenge(saved()?.let { "Bearer ${it.token}" },buildJsonObject { put("purpose",purpose);put("channel",channel);put("contact",contact) }).also(::checkDelivery)
    }
    private fun checkDelivery(c: AuthChallenge) { if(c.delivery == "BLOCKED") throw AuthFault("DELIVERY_BLOCKED") }
    suspend fun verify(id: String,code: String,password: String = "") = withContext(Dispatchers.IO) {
        val response = api.verify(saved()?.let { "Bearer ${it.token}" },buildJsonObject { put("challenge_id",id);put("code",code);if(password.isNotEmpty())put("password",password) })
        if (response.containsKey("access_token")) {
            val session = authJson.decodeFromJsonElement<AuthSession>(response)
            if(session.account.kind != "TENANT") throw AuthFault("PLATFORM_ACCOUNT")
            save(session)
        }
    }
    suspend fun snapshot(): AuthSnapshot = withContext(Dispatchers.IO) {
        val old=saved() ?: throw AuthFault("ACCESS_REQUIRED")
        val token="Bearer ${old.token}"
        val session=api.session(token).copy(token=old.token)
        if(session.account.id!=old.account.id || session.account.kind!="TENANT") throw AuthFault("IDENTITY_MISMATCH")
        // No cached membership is treated as server authorization after refresh failure.
        val members=if(session.account.phoneVerified)api.memberships(token).items else emptyList()
        val invitations=if(session.account.phoneVerified)api.invitations(token).items else emptyList()
        val applications=api.applications(token).items
        save(session);AuthSnapshot(session,members,invitations,applications)
    }
    suspend fun activate(id: String) = withContext(Dispatchers.IO) { api.activate(bearer(),buildJsonObject { put("invitation_id",id) });Unit }
    suspend fun apply(name: String,timezone: String): AuthReceipt = withContext(Dispatchers.IO) { mutex.withLock {
        val account=saved()?.account?.id ?: throw AuthFault("ACCESS_REQUIRED")
        val key="application.$account"
        val pending=storage.read(key)?.let { authJson.decodeFromString<AuthApplicationIntent>(it) }
        val intent=pending ?: AuthApplicationIntent(UUID.randomUUID().toString(),name,timezone).also { storage.write(key,authJson.encodeToString(it)) }
        // Receipt recovery precedes every retry, including process restart. Persisted payload wins.
        val recovered=try { api.receipt(bearer(),intent.operationId) } catch(e:HttpException) { if(e.code()==404)null else throw e }
        val result=recovered ?: api.apply(bearer(),intent)
        if(result.operationId!=intent.operationId || result.applicationId.isBlank() || result.status!="PENDING")throw AuthFault("INVALID_RECEIPT")
        // Retain the exact completed intent too: a later double tap must recover this receipt.
        result
    } }
    suspend fun logout() = withContext(Dispatchers.IO) {
        // Offline failure does not pretend the server session was revoked.
        api.logout(bearer(),buildJsonObject {})
        storage.write("session",null)
    }
    suspend fun access(business:String,account:String):List<AuthEnrollment> = withContext(Dispatchers.IO) { mutex.withLock {
        val current=api.session(bearer())
        if(current.account.id!=account||!current.account.phoneVerified||current.account.kind!="TENANT")throw AuthFault("IDENTITY_MISMATCH")
        if(api.memberships(bearer()).items.none{it.businessId==business})throw AuthFault("ACCESS_REQUIRED")
        val key="installation.$account"
        val installation=storage.read(key)?.let{authJson.decodeFromString<AuthInstallation>(it)} ?: AuthInstallation(UUID.randomUUID().toString(),
            ByteArray(32).also{java.security.SecureRandom().nextBytes(it)}.joinToString(""){"%02x".format(it)}).also{storage.write(key,authJson.encodeToString(it))}
        api.installation(bearer(),installation)
        val grants=api.access(bearer(),installation.copy(businessId=business)).items
        if(grants.any{it.businessId!=business||it.accountId!=account}||grants.map{it.module}.distinct().size!=grants.size)throw AuthFault("IDENTITY_MISMATCH")
        grants
    } }
}
