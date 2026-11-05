package id.lame.app.auth

import androidx.compose.runtime.*
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.activity.ComponentActivity
import androidx.activity.enableEdgeToEdge
import androidx.test.filters.SdkSuppress
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.ui.designsystem.LameTheme
import org.junit.Rule
import org.junit.Test
import java.io.File

/** Controlled presentation states; deliberately separate from real HTTP evidence. */
class AuthVisualTest {
    @get:Rule val compose=createAndroidComposeRule<ComponentActivity>()
    @Test @SdkSuppress(minSdkVersion=30) fun responsiveAuthStatesAndKeyboard() {
        val instrumentation=InstrumentationRegistry.getInstrumentation()
        val label=InstrumentationRegistry.getArguments().getString("auth.width")?:"default"
        // A navigation strip alone can report visible IME insets. Require key-row space.
        val minimumKeyboardHeight=150*compose.activity.resources.displayMetrics.density
        lateinit var change:(AuthUiState)->Unit
        compose.runOnUiThread {compose.activity.enableEdgeToEdge();compose.activity.window.setSoftInputMode(android.view.WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE)}
        compose.setContent {
            var state by remember{mutableStateOf(AuthUiState())}
            change={state=it}
            LameTheme {AuthContent(state,{state=it(state)},{state=state.copy(page=it)},{},{},{},{},{_,_->},{},{},{},{},{},{})}
        }
        fun capture(name:String) {
            compose.waitForIdle()
            val frames=java.util.concurrent.CountDownLatch(1)
            compose.runOnUiThread {val view=compose.activity.window.decorView;view.postOnAnimation {view.postOnAnimation {frames.countDown()}}}
            org.junit.Assert.assertTrue("Rendered frames must complete",frames.await(5,java.util.concurrent.TimeUnit.SECONDS))
            instrumentation.uiAutomation.waitForIdle(200,3000)
            if(name=="keyboard"||name=="ime-open")compose.runOnIdle {
                org.junit.Assert.assertTrue("Visible IME must include key-row space at capture",compose.activity.window.decorView.rootWindowInsets.getInsets(android.view.WindowInsets.Type.ime()).bottom>minimumKeyboardHeight)
            }
            val image=instrumentation.uiAutomation.takeScreenshot()
            File(instrumentation.targetContext.getExternalFilesDir(null),"auth-$label-$name.png").outputStream().use{image.compress(android.graphics.Bitmap.CompressFormat.PNG,100,it)}
            image.recycle()
        }
        compose.onNodeWithText("Masuk dengan nomor HP").assertIsDisplayed();capture("home")
        compose.onNodeWithText("Masuk dengan nomor HP").performClick()
        val phone=compose.onNode(hasContentDescription("Nomor WhatsApp (+62)") and hasSetTextAction())
        phone.performScrollTo().performTextReplacement("+628111110099")
        phone.performClick()
        compose.waitUntil(10_000){compose.activity.window.decorView.rootWindowInsets?.let{it.isVisible(android.view.WindowInsets.Type.ime())&&it.getInsets(android.view.WindowInsets.Type.ime()).bottom>minimumKeyboardHeight}==true}
        capture("ime-open")
        compose.onNodeWithText("Kirim kode").performScrollTo().assertIsDisplayed().assertIsEnabled()
        val button=compose.onNodeWithText("Kirim kode").fetchSemanticsNode().boundsInWindow
        compose.runOnIdle {
            val view=compose.activity.window.decorView
            org.junit.Assert.assertTrue("Keyboard must still be visible for the bounds assertion",view.rootWindowInsets.isVisible(android.view.WindowInsets.Type.ime()))
            org.junit.Assert.assertTrue("Send must remain above the visible keyboard",button.bottom<=view.height-view.rootWindowInsets.getInsets(android.view.WindowInsets.Type.ime()).bottom)
        }
        capture("keyboard")
        compose.runOnUiThread { androidx.core.view.WindowCompat.getInsetsController(compose.activity.window,compose.activity.window.decorView).hide(androidx.core.view.WindowInsetsCompat.Type.ime()) }
        compose.waitUntil(10_000){!compose.activity.window.decorView.rootWindowInsets.isVisible(android.view.WindowInsets.Type.ime())}
        compose.onNodeWithText("Kembali").performScrollTo().performClick()
        compose.onNodeWithText("Ajukan usaha baru").performScrollTo().performClick()
        compose.onNode(hasText("Email (opsional)") and hasSetTextAction()).performScrollTo().assertIsDisplayed()
        compose.onNodeWithText("Verifikasi nomor").performScrollTo().assertIsDisplayed();capture("register")
        compose.runOnIdle{change(AuthUiState(page=AuthPage.ACCOUNT,message="Belum dapat terhubung. Data lokal tetap disimpan."))}
        compose.onNodeWithText("Status belum diketahui. Perbarui saat terhubung.").assertExists()
        compose.onNodeWithText("Perbarui status").performScrollTo().assertIsDisplayed();capture("unknown")
    }
}
