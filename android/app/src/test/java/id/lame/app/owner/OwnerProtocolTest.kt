package id.lame.app.owner

import kotlinx.coroutines.runBlocking
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.Assert.*
import org.junit.Test

class OwnerProtocolTest {
    private val b="00000000-0000-4000-8000-000000000001"
    private val raw get()=javaClass.classLoader!!.getResource("overview.json")!!.readText()
    private fun grant(module:String,actor:String="actor",business:String=b,role:String="OWNER",scopes:Set<String> = emptySet()) = OwnerGrant(module,OwnerIdentity(business,actor),"device",role,scopes,1000,100,100,false)
    private fun invalid(body:String) { try { decodeOwner(body,b); fail("accepted invalid overview") } catch(e:OwnerFault) { assertEquals("INVALID_RESPONSE",e.code) } }
    @Test fun exactIntegersSnakeCaseTimestampAndOriginalReferences() {
        val o=decodeOwner(raw,b)
        assertEquals("100:105:101,102",o.snapshot)
        assertEquals(-9007199254740993L,o.sections.getValue("supplier_finance").rows!!.single().numbers["payable_rupiah"])
        assertEquals(Long.MAX_VALUE,o.sections.getValue("inventory").rows!!.single().numbers["grams"])
        assertEquals(0L,o.sections.getValue("customer_receivables").rows!!.single().numbers["rupiah"])
        assertEquals(listOf("PURCHASE_SOURCE_CHANGED","SALE_UNFINALIZED"),o.attention.map { it.code })
        assertEquals(o.attention.first(),o.attention("PURCHASE",null).single())
        assertEquals(o.attention.last(),o.attention(null,"SALE_UNFINALIZED").single())
        assertTrue(o.attention("SALE","PURCHASE_SOURCE_CHANGED").isEmpty())
        assertEquals(o.sections.getValue("purchases").rows!!.single().source,o.attention.first().source)
    }
    @Test fun rejectsMalformedStatusIntegersSnapshotsAndTenant() {
        listOf("9223372036854775808","1.5","1e3","\"12\"").forEach { invalid(raw.replace("9223372036854775807",it)) }
        listOf("LAST_KNOWN","UNKNOWN","BOGUS").forEach { invalid(raw.replace("AVAILABLE",it)) }
        invalid(raw.replace("snapshot_id","snapshotId")); invalid(raw.replace("100:105:101,102","anything"))
        invalid(raw.replace("2026-10-17","2026-19-99")); invalid(raw.replace("business_id\": \"$b","business_id\": \"00000000-0000-4000-8000-000000000099"))
        invalid(raw.replace("PURCHASE_SOURCE_CHANGED","SALE_REVIEW_STALE"))
        invalid(raw.replace("\"priority\": 1","\"priority\": 2"))
        invalid(raw.replaceFirst("\"status\": \"AVAILABLE\"","\"status\": \"ACCESS_REQUIRED\""))
    }
    @Test fun independentScopeIdentityExpiryAndBinding() {
        val g=grant("sales",scopes=setOf("customer.payment"))
        assertFalse(g.permits("sales"));assertFalse(g.permits("customer_receivables"))
        assertTrue(g.copy(scopes=setOf("receivable.read")).permits("customer_receivables"))
        val all=listOf(g,grant("finance",actor="other"),grant("inventory",business="foreign"),grant("purchase",role="FIELD_WORKER"))
        assertEquals(listOf(g),ownerGrants(all,g.identity,101));assertEquals(0,g.remaining(1000));assertEquals(0,g.remaining(99))
        assertEquals(0,g.copy(blocked=true).remaining(101));assertEquals(0,g.copy(expires=Long.MAX_VALUE,server=Long.MIN_VALUE).remaining(101))
        assertNotEquals(ownerBinding(listOf(g)),ownerBinding(listOf(g.copy(scopes=setOf("sales.read")))))
    }
    @Test fun realHttpHeaderCompositionForEveryPrimary() = runBlocking {
        val server=MockWebServer();server.start()
        try { val modules=listOf("purchase","finance","inventory","sales")
            modules.forEach { primary ->
                val gs=(listOf(primary)+(modules-primary)).map { grant(it) }
                server.enqueue(MockResponse().setBody(raw))
                val transport=HttpOwnerTransport(ownerApi(server.url("/").toString())) { m,_ -> "Bearer "+m.padEnd(40,'x') }
                assertEquals(raw,transport.read(gs));val r=server.takeRequest()
                assertEquals("GET",r.method);assertEquals("/v1/owner/overview",r.path)
                assertEquals("Bearer "+primary.padEnd(40,'x'),r.getHeader("Authorization"))
                modules.forEach { m -> val name="X-Lame-${m.replaceFirstChar { it.uppercase() }}-Authorization"
                    if(m==primary)assertNull(r.getHeader(name)) else assertEquals("Bearer "+m.padEnd(40,'x'),r.getHeader(name)) }
            }
        } finally { server.shutdown() }
    }
    @Test fun streamingRejectsOversizedResponseBeforeWaitingForRemainingBody() = runBlocking {
        val server=MockWebServer();server.start()
        try {
            val limit=32*1024*1024
            // Deliberately promise more bytes than delivered. A buffering converter would
            // wait for the remainder and time out instead of enforcing our memory bound.
            server.enqueue(MockResponse().setBody(okio.Buffer().write(ByteArray(limit+1)))
                .setHeader("Content-Length",limit+1000))
            val transport=HttpOwnerTransport(ownerApi(server.url("/").toString())) { _,_->"Bearer "+"x".repeat(40) }
            try { transport.read(listOf(grant("purchase")));fail("oversized response") }
            catch(e:OwnerFault) { assertEquals("INVALID_RESPONSE",e.code) }
        } finally { server.shutdown() }
    }
    @Test fun refusesMixedActorsTenantsDuplicateModulesAndUnsafeCredentialWithoutEcho() {
        val g=grant("purchase")
        listOf(listOf(g,g),listOf(g,grant("sales",actor="other")),listOf(g,grant("sales",business="foreign")),emptyList()).forEach { gs ->
            try { ownerHeaders(gs) { _,_->error("must not read credentials") };fail() }catch(e:OwnerFault){assertEquals("ACCESS_REQUIRED",e.message)} }
        try { ownerHeaders(listOf(g)) { _,_->"private\r\nsecret" };fail() }catch(e:OwnerFault){assertEquals("ACCESS_REQUIRED",e.message)}
    }
}
