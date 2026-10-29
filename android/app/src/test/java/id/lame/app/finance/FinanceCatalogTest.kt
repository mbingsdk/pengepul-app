package id.lame.app.finance

import id.lame.app.finance.sync.HttpFinanceTransport
import id.lame.app.finance.sync.financeApi
import id.lame.app.weighing.data.CatalogItem
import id.lame.app.weighing.sync.weighingJson
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.encodeToString
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Test
import java.util.UUID
import java.util.concurrent.TimeUnit

class FinanceCatalogTest {
    @Test fun supplierAfterAFullServerCatalogPageIsNotDropped() = runBlocking {
        val business=UUID(0,1).toString()
        fun item(n:Long,kind:String)=CatalogItem(business,UUID(0,n).toString(),kind,"Katalog uji $n",
            createdAt="2026-10-29T00:00:00Z",updatedAt="2026-10-29T00:00:00Z")
        // ListWeighingCatalog's server contract is 200 catalog rows, including
        // commodities/grades. A supplier can first appear on the next page.
        val first=(2L..201L).map { item(it,"COMMODITY") }
        val supplier=item(202,"SUPPLIER")
        MockWebServer().use { server ->
            server.enqueue(MockResponse().setHeader("Content-Type","application/json")
                .setBody(weighingJson.encodeToString(first)))
            server.enqueue(MockResponse().setHeader("Content-Type","application/json")
                .setBody(weighingJson.encodeToString(listOf(supplier))))
            server.start()
            val transport=HttpFinanceTransport(financeApi(server.url("/").toString())) { "Bearer unit-test" }
            val rows=transport.suppliers(business)
            assertEquals(listOf(supplier.id),rows.map { it.id })
            assertEquals(business,rows.single().businessId)
            val firstRequest=server.takeRequest(2,TimeUnit.SECONDS)
            val nextRequest=server.takeRequest(2,TimeUnit.SECONDS)
            assertNotNull(firstRequest);assertNotNull(nextRequest)
            assertEquals("/v1/weighing/catalog",firstRequest!!.requestUrl!!.encodedPath)
            assertEquals(first.last().id,nextRequest!!.requestUrl!!.queryParameter("after"))
        }
    }
}
