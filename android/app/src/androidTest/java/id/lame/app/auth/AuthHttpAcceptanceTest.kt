package id.lame.app.auth

import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.test.core.app.ApplicationProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.core.AppContainer
import id.lame.app.ui.designsystem.LameTheme
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.*
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import java.io.File

/** Native production AuthApp/VM/repository, real HTTP and PostgreSQL. The
 * protected mailbox is compiled only into the opt-in Go integration fixture. */
class AuthHttpAcceptanceTest {
    @get:Rule val compose=createComposeRule()
    private val args=InstrumentationRegistry.getArguments()
    private val http=OkHttpClient()
    private fun control(action:String):JsonObject {
        val request=Request.Builder().url(id.lame.app.BuildConfig.API_BASE_URL+"__test__/$action")
            .header("X-Test-Key",args.getString("auth.testKey").orEmpty()).post(ByteArray(0).toRequestBody()).build()
        return http.newCall(request).execute().use { check(it.isSuccessful){"fixture control failed: ${it.code}"};authJson.parseToJsonElement(it.body!!.string()).jsonObject }
    }
    private fun waitText(text:String) {
        try {compose.waitUntil(35_000){compose.onAllNodes(hasText(text)).fetchSemanticsNodes().isNotEmpty()}}
        catch(e:androidx.compose.ui.test.ComposeTimeoutException) {
            // Static, allowlisted UI diagnostics only. Never dump editable fields,
            // code/password semantics, HTTP bodies, or the account vault.
            val errors=listOf("Belum dapat terhubung.","Pengiriman kode belum tersedia","Akses belum dapat diverifikasi","Periksa nomor +62")
                .filter{compose.onAllNodes(hasText(it,substring=true)).fetchSemanticsNodes().isNotEmpty()}
            throw AssertionError("Missing UI step '$text'; displayed errors: $errors",e)
        }
    }
    private fun click(text:String) {compose.onNode(hasText(text) and hasClickAction()).performScrollTo().performClick()}
    private fun field(label:String,value:String) {compose.onNode(hasText(label) and hasSetTextAction()).performScrollTo().performTextReplacement(value)}
    private fun verify() {
        waitText("Konfirmasi kode")
        field("Kode verifikasi",control("code")["code"]!!.jsonPrimitive.content)
        click("Konfirmasi kode");waitText("Akun & usaha")
    }
    private fun capture(name:String) {
        compose.waitForIdle()
        val instrumentation=InstrumentationRegistry.getInstrumentation()
        instrumentation.uiAutomation.waitForIdle(200,3000)
        val context=instrumentation.targetContext
        val image=instrumentation.uiAutomation.takeScreenshot()
        File(context.getExternalFilesDir(null),"auth-$name.png").outputStream().use {image.compress(android.graphics.Bitmap.CompressFormat.PNG,100,it)}
        image.recycle()
    }
    @Test fun nativeInviteEmailAndApplicationToBrowserApproval() {
        assumeTrue("explicit isolated fixture only",args.getString("auth.disposable")=="true")
        val context=ApplicationProvider.getApplicationContext<android.content.Context>()
        check(Regex("id\\.lame\\.app\\.auth[0-9]*\\.debug").matches(context.packageName)){"isolated auth UID required"}
        check(control("stage")["stage"]!!.jsonPrimitive.content=="READY"){"fixture already used"}
        val container=AppContainer(context)
        var opened=false
        compose.setContent { LameTheme { AuthApp(container,{}) { member,account ->
            container.prepareAccountAccess(member,account);opened=true
        } } }
        waitText("Selamat datang di Lame");capture("home")
        click("Masuk dengan nomor HP");field("Nomor WhatsApp (+62)","+628111110031");click("Kirim kode");verify()
        waitText("Aktifkan akun usaha");click("Aktifkan akun usaha");waitText("Undangan sudah diaktifkan")
        val invited=runBlocking{container.authRepository.snapshot().session.account.id}
        capture("invitation-activated")
        click("Verifikasi email & buat password");waitText("Password baru (min. 15 karakter)")
        field("Kode verifikasi",control("code")["code"]!!.jsonPrimitive.content)
        field("Password baru (min. 15 karakter)","Disposable auth APK password 493827")
        click("Konfirmasi kode");waitText("Akun & usaha")
        click("Keluar akun");waitText("Selamat datang di Lame")
        click("Masuk dengan email");field("Email","native-owner@example.test");field("Password","Disposable auth APK password 493827")
        click("Masuk");waitText("Akun & usaha")
        assertEquals(invited,runBlocking{container.authRepository.snapshot().session.account.id})
        click("Keluar akun");waitText("Selamat datang di Lame")
        click("Ajukan usaha baru");field("Nama Anda","Calon Pemilik APK");field("Nomor WhatsApp (+62)","+628111110032")
        click("Verifikasi nomor");verify();click("Ajukan usaha");field("Nama usaha","Usaha Pengajuan APK")
        compose.onNode(isToggleable()).performScrollTo().performClick()
        click("Kirim pengajuan")
        compose.waitUntil(35_000){compose.onAllNodes(hasText("Menunggu persetujuan")).fetchSemanticsNodes().isNotEmpty()||compose.onAllNodes(hasText("Belum dapat terhubung.",substring=true)).fetchSemanticsNodes().isNotEmpty()}
        if(compose.onAllNodes(hasText("Menunggu persetujuan")).fetchSemanticsNodes().isEmpty())click("Kirim pengajuan")
        waitText("Menunggu persetujuan");capture("application-pending");control("pending")
        val deadline=System.nanoTime()+180_000_000_000L
        while(control("stage")["stage"]!!.jsonPrimitive.content!="APPROVED") {check(System.nanoTime()<deadline){"Web approval deadline"};Thread.sleep(500)}
        click("Perbarui status");waitText("Disetujui");capture("application-approved")
        // Login/membership alone must not provision. First tap registers only the
        // installation proof. Explicit fixture operator then issues just FIELD.
        compose.onNode(hasText("Usaha Pengajuan APK") and hasClickAction()).performScrollTo().performClick()
        waitText("Akses modul belum tersedia untuk akun dan perangkat ini. Hubungi pengelola.")
        assertNull(runBlocking{container.database.weighingDao().workspace()})
        control("provision")
        compose.onNode(hasText("Usaha Pengajuan APK") and hasClickAction()).performScrollTo().performClick()
        compose.waitUntil(15_000){opened}
        val workspace=runBlocking{container.database.weighingDao().workspace()}
        assertNotNull(workspace)
        val current=runBlocking{container.authRepository.snapshot()}
        assertEquals(current.session.account.id,workspace!!.userId)
        assertEquals(current.memberships.single().businessId,workspace.businessId)
        val token=container.deviceCredentials.read()
        runBlocking{container.prepareAccountAccess(current.memberships.single(),current.session.account.id)}
        assertEquals(workspace,runBlocking{container.database.weighingDao().workspace()})
        assertEquals(token,container.deviceCredentials.read())
        capture("access-prepared")
        control("complete")
    }
}
