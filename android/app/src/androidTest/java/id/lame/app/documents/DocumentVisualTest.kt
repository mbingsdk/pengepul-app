package id.lame.app.documents

import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.pdf.PdfRenderer
import android.os.Build
import android.os.ParcelFileDescriptor
import androidx.activity.ComponentActivity
import androidx.compose.runtime.*
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.owner.captureA2
import id.lame.app.ui.designsystem.LameTheme
import org.junit.Assert.assertEquals
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import java.io.File
import java.security.MessageDigest

/** Real native rendering of the server's synthetic PDF fixture, no grant or API substitution. */
class DocumentVisualTest {
    @get:Rule val compose = createAndroidComposeRule<ComponentActivity>()

    @Test fun serverFixturePagesFitAndZoomReturnsToOriginalSize() {
        assumeTrue(Build.HARDWARE in setOf("ranchu", "goldfish"))
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val bytes = instrumentation.context.assets.open("visual/sale.pdf").use { it.readBytes() }
        assertEquals("3bcc12f0f1934d822e70519cad272120d96458dd4cfdbeb1d4a724b91fd3e40b",
            MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) })
        val file = File(instrumentation.targetContext.cacheDir, "v11-visual-note.pdf")
        file.writeBytes(bytes)
        val images = mutableListOf<Bitmap>()
        try {
            PdfRenderer(ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY)).use { renderer ->
                repeat(renderer.pageCount) { n -> renderer.openPage(n).use { page ->
                    val bitmap = Bitmap.createBitmap(page.width * 2, page.height * 2, Bitmap.Config.ARGB_8888)
                    bitmap.eraseColor(Color.WHITE)
                    page.render(bitmap, null, null, PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY)
                    images.add(bitmap)
                } }
            }
            var page by mutableIntStateOf(0)
            val ref = DocumentRef(DocumentKind.SALE_FINAL, "00000000-0000-4000-8000-000000000001",
                "00000000-0000-4000-8000-000000000004", "00000000-0000-4000-8000-000000000002")
            compose.setContent { LameTheme {
                DocumentScreen(ref, DocumentState(bitmap = images[page], page = page, pages = images.size),
                    {}, { page = it }, {}, {}, {})
            } }
            compose.onNodeWithTag("document-page").performScrollTo().assertIsDisplayed()
            compose.waitForIdle(); captureA2("note-server-fixture")
            compose.onNodeWithText("Perbesar").performScrollTo().performClick()
            compose.onNodeWithText("Ukuran awal").performScrollTo().performClick()
            compose.onNodeWithText("Zoom 100%. Cubit untuk memperbesar, geser untuk melihat rincian.").assertExists()
            compose.onNodeWithText("Halaman berikutnya").performScrollTo().performClick()
            compose.onNodeWithText("Halaman 2 dari 2").assertExists()
            compose.onNodeWithTag("document-page").performScrollTo().assertIsDisplayed()
            compose.waitForIdle(); captureA2("note-server-fixture-page2")
        } finally {
            compose.runOnUiThread { compose.activity.finish() }
            images.forEach(Bitmap::recycle)
            file.delete()
        }
    }
}
