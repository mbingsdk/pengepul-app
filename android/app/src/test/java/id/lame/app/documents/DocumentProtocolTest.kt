package id.lame.app.documents

import kotlinx.coroutines.runBlocking
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.SocketPolicy
import okio.Buffer
import org.junit.Assert.*
import org.junit.Test
import java.io.File
import java.nio.file.Files

class DocumentProtocolTest {
    private fun id(n: Int) = "00000000-0000-4000-8000-${n.toString().padStart(12, '0')}"
    private val digest = "a".repeat(64)
    private fun ref(k: DocumentKind) = DocumentRef(k, id(1), id(2), id(3), if(k == DocumentKind.PURCHASE_FINAL) id(4) else null)
    private fun response(body: String = "%PDF-1.7\nfixture\n%%EOF\n") = MockResponse().setHeader("Content-Type", "application/pdf")
        .setHeader("Cache-Control", "no-store").setHeader("X-Lame-Document-SHA256", digest).setBody(body)
    @Test fun exactFourRequestsExplicitVersionAndIndependentScopes() = runBlocking<Unit> {
        MockWebServer().use { server ->
            val root = Files.createTempDirectory("document-protocol").toFile()
            try {
                val transport = HttpDocumentTransport(server.url("/").toString())
                DocumentKind.entries.forEach { kind ->
                    server.enqueue(response())
                    val d = transport.download(ref(kind), "Bearer test-${kind.module}", File(root, "download.part"))
                    assertEquals(digest, d.digest)
                    val r = server.takeRequest()
                    assertEquals("GET", r.method)
                    assertEquals("/v1/documents/${kind.name}/${id(3)}/pdf"+if(kind==DocumentKind.PURCHASE_FINAL)"?version_id=${id(4)}"else"",r.path)
                    assertEquals("Bearer test-${kind.module}",r.getHeader("Authorization"))
                    assertEquals(0L,r.bodySize)
                    assertNull(r.getHeader("X-Lame-Sales-Authorization"))
                    assertEquals("no-store",r.getHeader("Cache-Control"))
                    assertFalse(ref(kind).filename.contains(id(9))) // unrelated payment operation ID
                }
                assertThrows(IllegalArgumentException::class.java){DocumentRef(DocumentKind.PURCHASE_FINAL,id(1),id(2),id(3))}
                assertThrows(IllegalArgumentException::class.java){DocumentRef(DocumentKind.SALE_FINAL,id(1),id(2),id(3),id(4))}
                assertThrows(IllegalArgumentException::class.java){DocumentRef(DocumentKind.SALE_FINAL,id(1),id(2),"../escape")}
            } finally { root.deleteRecursively() }
        }
    }
    @Test fun rejectsProtocolErrorsTruncationRedirectAndChunkedOverflowWithoutFiles() = runBlocking<Unit> {
        MockWebServer().use { server ->
            MockWebServer().use { other ->
                val root = Files.createTempDirectory("document-limits").toFile()
                try {
                    val transport = HttpDocumentTransport(server.url("/").toString())
                    val tooBig = Buffer().writeUtf8("%PDF-1.7\n").write(ByteArray(DOCUMENT_MAX_BYTES.toInt()))
                    val cases = listOf(
                        response().setHeader("Content-Type","text/html"),
                        response().setHeader("X-Lame-Document-SHA256","bad"),
                        response().addHeader("X-Lame-Document-SHA256",digest),
                        response().setHeader("Cache-Control","public"),
                        response("invalid PDF"),
                        response("%PDF-1.7\nunfinished"),
                        response().setResponseCode(302).setHeader("Location",other.url("/stolen")),
                        response().setResponseCode(401), response().setResponseCode(403),
                        response().setResponseCode(404), response().setResponseCode(409), response().setResponseCode(422),
                        response().setResponseCode(500),
                        response("%PDF-1.7\n"+"x".repeat(10000)+"\n%%EOF").setSocketPolicy(SocketPolicy.DISCONNECT_DURING_RESPONSE_BODY),
                        response().setChunkedBody(tooBig,8192),
                        response().setHeader("Content-Length",DOCUMENT_MAX_BYTES+1)
                    )
                    cases.forEach { reply ->
                        server.enqueue(reply);val target=File(root,"partial")
                        try { transport.download(ref(DocumentKind.SALE_FINAL),"Bearer private",target);fail("accepted invalid response") }
                        catch (e:DocumentFault) {assertFalse(e.message.orEmpty().contains("private"))}
                        assertFalse(target.exists())
                    }
                    assertEquals(0,other.requestCount)
                }finally{root.deleteRecursively()}
            }
        }
    }
    @Test fun chunkedExactBoundaryAndDigestIsNotPDFHash() = runBlocking<Unit> {
        MockWebServer().use { server ->
            val root=Files.createTempDirectory("document-boundary").toFile()
            try {
                val bytes=ByteArray(DOCUMENT_MAX_BYTES.toInt()) {32}
                "%PDF-1.7\n".toByteArray().copyInto(bytes)
                "\n%%EOF\n".toByteArray().copyInto(bytes,bytes.size-7)
                server.enqueue(response().setChunkedBody(Buffer().write(bytes),4096))
                val d=HttpDocumentTransport(server.url("/").toString()).download(ref(DocumentKind.SALE_FINAL),"Bearer fixture",File(root,"pdf"))
                assertEquals(DOCUMENT_MAX_BYTES,d.file.length());assertEquals(digest,d.digest)
            }finally{root.deleteRecursively()}
        }
    }
    @Test fun failClosedActorTenantRoleScopeExpiryOverflow() {
        val g=DocumentGrant(id(1),id(2),id(8),"OWNER",setOf("sales.read"),200,100,1000,false,"sales")
        assertTrue(g.permits(ref(DocumentKind.SALE_FINAL),1001))
        assertFalse(g.permits(ref(DocumentKind.PURCHASE_FINAL),1001))
        assertFalse(g.permits(ref(DocumentKind.CUSTOMER_PAYMENT),1001))
        assertFalse(g.copy(scopes=setOf("sales.write","customer.payment")).permits(ref(DocumentKind.SALE_FINAL),1001))
        assertFalse(g.copy(actor=id(9)).permits(ref(DocumentKind.SALE_FINAL),1001))
        assertFalse(g.copy(business=id(9)).permits(ref(DocumentKind.SALE_FINAL),1001))
        assertFalse(g.copy(role="FIELD_WORKER").permits(ref(DocumentKind.SALE_FINAL),1001))
        assertFalse(g.copy(blocked=true).permits(ref(DocumentKind.SALE_FINAL),1001))
        assertFalse(g.permits(ref(DocumentKind.SALE_FINAL),1100))
        assertFalse(g.permits(ref(DocumentKind.SALE_FINAL),999))
        assertEquals(0L,g.copy(expires=Long.MAX_VALUE,server=-1).remaining(1000))
    }
}
