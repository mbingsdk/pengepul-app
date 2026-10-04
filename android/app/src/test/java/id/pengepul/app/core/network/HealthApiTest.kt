package id.pengepul.app.core.network

import kotlinx.coroutines.runBlocking
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.Assert.assertEquals
import org.junit.Assert.fail
import org.junit.Test
import retrofit2.HttpException

class HealthApiTest {
    @Test
    fun decodesHealthAndRejectsUnavailable() = runBlocking {
        MockWebServer().use { server ->
            server.enqueue(MockResponse().setBody("""{"status":"ok","extra":"ignored"}"""))
            server.enqueue(MockResponse().setResponseCode(503).setBody("""{"status":"unavailable"}"""))
            val api = NetworkModule.healthApi(server.url("/").toString())
            assertEquals("ok", api.health().status)
            assertEquals("/healthz", server.takeRequest().path)
            try {
                api.health()
                fail("HTTP failure must not be treated as success")
            } catch (error: HttpException) {
                assertEquals(503, error.code())
            }
        }
    }
}
