package id.lame.app.owner
import kotlinx.coroutines.runBlocking
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.Test
import org.junit.Assert.*
class DailyProtocolTest {
    private val b="00000000-0000-4000-8000-000000000001"
    private val raw get()=javaClass.classLoader!!.getResource("daily.json")!!.readText()
    private fun invalid(value:String){try{decodeDaily(value,b,"2026-10-19");fail("invalid report accepted")}catch(e:OwnerFault){assertEquals("INVALID_RESPONSE",e.code)}}
    @Test fun exactTotalsNegativeMovementAndAbsentData(){
        val o=decodeDaily(raw,b,"2026-10-19")
        assertEquals(9007199254740993L,o.sections.getValue("purchases").totals.single().rupiah)
        assertEquals(-1003L,o.sections.getValue("inventory").events.single().grams)
        assertTrue(o.sections.getValue("customer_receivables").totals.isEmpty())
        assertEquals("INACTIVE",o.sections.getValue("sales").status)
        assertTrue(validDailyDate("2024-02-29"));assertFalse(validDailyDate("2026-02-29"));assertFalse(validDailyDate("2026-1-01"))
    }
    @Test fun mismatchedTotalsTenantDatesOverflowAndUnknownFailClosed(){
        for(n in listOf("9223372036854775808","1e3","1.5","\"100\""))invalid(raw.replace("9007199254740993",n))
        invalid(raw.replaceFirst("9007199254740993","10"));invalid(raw.replace("AVAILABLE","UNKNOWN"))
        invalid(raw.replace("2026-10-19","2026-10-20"));invalid(raw.replace(b,"00000000-0000-4000-8000-000000000099"))
        invalid(raw.replace("2026-10-19T04:00:00Z","2026-10-19T16:00:00Z"))
        invalid(raw.replace("ACCESS_REQUIRED","AVAILABLE"))
    }
    @Test fun transportUsesDailyGetDateAndIndependentHeaders()=runBlocking {
        val server=MockWebServer();server.start()
        try {
            server.enqueue(MockResponse().setBody(raw))
            val gs=listOf(OwnerGrant("purchase",OwnerIdentity(b,"actor"),"device","OWNER",emptySet(),1000,0,0,false))
            val body=HttpDailyTransport(ownerApi(server.url("/").toString())) { _,_->"Bearer "+"x".repeat(32) }.read(gs,"2026-10-19")
            assertEquals(raw,body);val req=server.takeRequest();assertEquals("GET",req.method);assertEquals("/v1/owner/daily-report?date=2026-10-19",req.path)
            assertEquals("Bearer "+"x".repeat(32),req.getHeader("Authorization"));assertNull(req.getHeader("X-Lame-Finance-Authorization"))
        }finally{server.shutdown()}
    }
}
