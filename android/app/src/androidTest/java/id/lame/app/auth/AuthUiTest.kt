package id.lame.app.auth

import androidx.compose.runtime.*
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.test.core.app.ApplicationProvider
import id.lame.app.ui.designsystem.LameTheme
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test

class AuthUiTest {
    @get:Rule val compose=createComposeRule()
    @Test fun nativePhoneEmailApplicationAndRecoveryNavigation() {
        var entered=0
        compose.setContent {
            var state by remember{mutableStateOf(AuthUiState())}
            LameTheme { AuthContent(state,{state=it(state)},{state=state.copy(page=it)}, {entered++},{entered++},{entered++},{}, {_,_->},{},{},{},{},{},{}) }
        }
        compose.onNodeWithText("Masuk dengan nomor HP").performClick()
        compose.onNode(hasText("Nomor WhatsApp (+62)") and hasSetTextAction()).performTextInput("+628123456789")
        compose.onNodeWithText("Kirim kode").performScrollTo().assertIsEnabled().performClick()
        compose.runOnIdle{assertEquals(1,entered)}
        compose.onNodeWithText("Kembali").performScrollTo().performClick()
        compose.onNodeWithText("Ajukan usaha baru").performScrollTo().performClick()
        compose.onNode(hasText("Nama Anda") and hasSetTextAction()).performTextInput("Pemilik Uji")
        compose.onNode(hasText("Email (opsional)") and hasSetTextAction()).performScrollTo().assertExists()
        compose.onNodeWithText("Kembali").performScrollTo().performClick()
        compose.onNodeWithText("Lupa password / bantuan").performScrollTo().performClick()
        compose.onNodeWithText("Kirim kode pemulihan").performScrollTo().assertExists()
    }
    @Test fun unknownAndBlockedDoNotInventMembershipOrOperationalAccess() {
        compose.setContent { LameTheme { AuthContent(AuthUiState(page=AuthPage.ACCOUNT,message="Pengiriman kode belum tersedia (BLOCKED)."),{},{},{},{},{},{},{_,_->},{},{},{},{},{},{}) } }
        compose.onNodeWithText("Status belum diketahui. Perbarui saat terhubung.").assertExists()
        compose.onNodeWithText("Aktifkan akun usaha").assertDoesNotExist()
        compose.onNodeWithText("Belum ada usaha yang terhubung.").assertDoesNotExist()
    }
    @Test fun vaultIsSeparateAndSessionRemovalKeepsPendingApplication() {
        val context=ApplicationProvider.getApplicationContext<android.content.Context>()
        val old=context.getSharedPreferences("weighing_credentials",android.content.Context.MODE_PRIVATE).all.toMap()
        val purchase=context.getSharedPreferences("purchase_credentials",android.content.Context.MODE_PRIVATE).all.toMap()
        val vault=AuthVault(context);val suffix=java.util.UUID.randomUUID().toString()
        vault.write("test-session-$suffix","private fixture");vault.write("test-intent-$suffix","retained fixture")
        assertEquals("private fixture",vault.read("test-session-$suffix"));vault.write("test-session-$suffix",null)
        assertNull(vault.read("test-session-$suffix"));assertEquals("retained fixture",vault.read("test-intent-$suffix"))
        assertEquals(old,context.getSharedPreferences("weighing_credentials",android.content.Context.MODE_PRIVATE).all)
        assertEquals(purchase,context.getSharedPreferences("purchase_credentials",android.content.Context.MODE_PRIVATE).all)
        vault.write("test-intent-$suffix",null)
    }
}
