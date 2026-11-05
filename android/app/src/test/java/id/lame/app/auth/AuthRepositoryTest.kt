package id.lame.app.auth

import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.*
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.*
import org.junit.Test
import retrofit2.HttpException
import retrofit2.Response
import java.io.IOException

class MemoryAuthStorage:AuthStorage {
    val values=mutableMapOf<String,String>()
    override fun read(key:String)=synchronized(values){values[key]}
    override fun write(key:String,value:String?) { synchronized(values){if(value==null)values.remove(key) else values[key]=value} }
}
class ControlledAuthApi:AuthApi {
    val installations=mutableListOf<AuthInstallation>()
    var offered=emptyList<AuthEnrollment>()
    override suspend fun installation(token:String,body:AuthInstallation):JsonObject {installations+=body;return buildJsonObject{put("registered",true)}}
    override suspend fun access(token:String,body:AuthInstallation)=AuthItems(offered)
    val account=AuthAccount("account-test","TENANT","Pemilik","owner@example.test","+628123456789",true,true)
    val identity=AuthSession(account,"session-test","2099-01-01T00:00:00Z","lame_session_disposable-test")
    var posts=0;var loss=false;var denied=false;var saved:AuthApplicationIntent?=null
    override suspend fun login(body:JsonObject)=identity
    override suspend fun register(body:JsonObject)=AuthChallenge("challenge","BLOCKED")
    override suspend fun challenge(token:String?,body:JsonObject)=AuthChallenge("challenge","BLOCKED")
    override suspend fun verify(token:String?,body:JsonObject)=authJson.encodeToJsonElement(identity).jsonObject
    override suspend fun session(token:String):AuthSession {if(denied)throw AuthFault("ACCESS_REQUIRED");return identity.copy(token="")}
    override suspend fun logout(token:String,body:JsonObject)=buildJsonObject { put("logged_out",true) }
    override suspend fun memberships(token:String)=AuthItems(listOf(AuthMembership("business-test","Usaha","OWNER")))
    override suspend fun invitations(token:String)=AuthItems(emptyList<AuthInvitation>())
    override suspend fun activate(token:String,body:JsonObject)=buildJsonObject { put("activated",true) }
    override suspend fun applications(token:String)=AuthItems(emptyList<AuthApplication>())
    override suspend fun apply(token:String,body:AuthApplicationIntent):AuthReceipt {
        posts++;saved=body;if(loss){loss=false;throw IOException("response lost")};return AuthReceipt(body.operationId,"application-test","PENDING")
    }
    override suspend fun receipt(token:String,id:String):AuthReceipt {
        if(saved?.operationId!=id)throw HttpException(Response.error<Unit>(404,"{}".toResponseBody()))
        return AuthReceipt(id,"application-test","PENDING")
    }
}
class AuthRepositoryTest {
    @Test fun installationProofSurvivesRestartAndForeignGrantIsRejected()=runBlocking {
        val api=ControlledAuthApi();val storage=MemoryAuthStorage();val repo=AuthRepository(api,storage)
        repo.login("a","b");assertTrue(repo.access("business-test",api.account.id).isEmpty())
        val installation=api.installations.single()
        assertEquals(64,installation.proof.length)
        val restarted=AuthRepository(api,storage)
        assertTrue(restarted.access("business-test",api.account.id).isEmpty())
        assertEquals(installation,api.installations.last())
        api.offered=listOf(AuthEnrollment("grant","foreign-business",api.account.id,"device","FIELD","test-only",listOf("weighing.write"),"2099-01-01T00:00:00Z"))
        try{restarted.access("business-test",api.account.id);fail("foreign grant")}catch(e:AuthFault){assertEquals("IDENTITY_MISMATCH",e.code)}
        assertEquals(installation,api.installations.last())
        try{restarted.access("business-test","foreign-actor");fail("foreign actor")}catch(e:AuthFault){assertEquals("IDENTITY_MISMATCH",e.code)}
    }
    @Test fun responseLossRestartAndConcurrentTapRecoverExactIntent()=runBlocking {
        val api=ControlledAuthApi();val storage=MemoryAuthStorage();val repo=AuthRepository(api,storage)
        repo.login("owner@example.test","test password only");api.loss=true
        try{repo.apply("Original usaha","Asia/Makassar");fail("response loss expected")}catch(_:IOException){}
        val original=api.saved!!
        val restarted=AuthRepository(api,storage)
        val receipts=listOf(async{restarted.apply("Changed form","Asia/Jakarta")},async{restarted.apply("Other form","Asia/Jayapura")}).awaitAll()
        assertEquals(1,api.posts);assertEquals(original,api.saved)
        assertTrue(receipts.all{it.operationId==original.operationId});assertEquals(receipts[0],receipts[1])
        assertTrue(storage.values.containsKey("application.${api.account.id}"))
    }
    @Test fun logoutPreservesIntentAndUnrelatedCredentialNamespaces()=runBlocking {
        val api=ControlledAuthApi();val storage=MemoryAuthStorage();storage.values["pilot-preservation-sentinel"]="unchanged"
        val repo=AuthRepository(api,storage);repo.login("a","b");repo.apply("Usaha","Asia/Makassar");repo.logout()
        assertNull(storage.values["session"]);assertNotNull(storage.values["application.${api.account.id}"])
        assertEquals("unchanged",storage.values["pilot-preservation-sentinel"])
    }
    @Test fun expiredOrRevokedSessionNeverFallsBackToCachedMembership()=runBlocking {
        val api=ControlledAuthApi();val storage=MemoryAuthStorage();val repo=AuthRepository(api,storage)
        repo.login("a","b");assertEquals(1,repo.snapshot().memberships.size);api.denied=true
        try{repo.snapshot();fail("cached membership must not authorize")}catch(e:AuthFault){assertEquals("ACCESS_REQUIRED",e.code)}
    }
    @Test fun missingProviderIsBlockedNotVerified()=runBlocking {
        val repo=AuthRepository(ControlledAuthApi(),MemoryAuthStorage())
        try{repo.register("Uji","+628123456789","");fail("provider absent")}catch(e:AuthFault){assertEquals("DELIVERY_BLOCKED",e.code)}
    }
}
