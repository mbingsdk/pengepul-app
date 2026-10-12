package id.lame.app.purchase.sync

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import id.lame.app.purchase.PurchaseFault
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/** Separate storage/alias: enrollment never overwrites weighing credentials. */
class PurchaseCredentials(context: Context) {
    private val preferences = context.getSharedPreferences("purchase_credentials", Context.MODE_PRIVATE)
    private fun key(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        val alias = "lame_purchase_device"
        return (store.getKey(alias, null) as? SecretKey) ?: KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").apply {
            init(KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build())
        }.generateKey()
    }
    @android.annotation.SuppressLint("UseKtx")
    @Synchronized fun save(business: String, token: String) {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, key()) }
        val encrypted = cipher.doFinal(token.toByteArray(Charsets.UTF_8))
        check(preferences.edit().putString("$business.ciphertext", Base64.encodeToString(encrypted, Base64.NO_WRAP))
            .putString("$business.iv", Base64.encodeToString(cipher.iv, Base64.NO_WRAP)).commit())
    }
    @Synchronized fun authorization(business: String): String {
        val encrypted = preferences.getString("$business.ciphertext", null) ?: throw PurchaseFault("ACCESS_REQUIRED")
        val iv = preferences.getString("$business.iv", null) ?: throw PurchaseFault("ACCESS_REQUIRED")
        val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, Base64.decode(iv, Base64.NO_WRAP))) }
        return "Bearer " + cipher.doFinal(Base64.decode(encrypted, Base64.NO_WRAP)).toString(Charsets.UTF_8)
    }
    // UI preference only; authorization always rechecks the scoped Room capability.
    fun selectedBusiness(): String? = preferences.getString("selected_business", null)
    @android.annotation.SuppressLint("UseKtx")
    fun selectBusiness(business: String) { check(preferences.edit().putString("selected_business", business).commit()) }
}
