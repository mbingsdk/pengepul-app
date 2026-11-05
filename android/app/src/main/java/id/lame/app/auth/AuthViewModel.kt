package id.lame.app.auth

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import retrofit2.HttpException

enum class AuthPage { HOME, PHONE, EMAIL, REGISTER, CODE, ACCOUNT, APPLY, RECOVERY }
data class AuthUiState(val page: AuthPage = AuthPage.HOME, val busy: Boolean = false, val message: String? = null,
    val snapshot: AuthSnapshot? = null, val challenge: AuthChallenge? = null, val purpose: String = "",
    val name: String = "", val phone: String = "", val email: String = "", val password: String = "", val code: String = "",
    val business: String = "", val timezone: String = "Asia/Makassar", val confirmed: Boolean = false)

fun authProblem(e: Throwable): String {
    val code = if(e is AuthFault)e.code else if(e is HttpException) {
        runCatching { authJson.parseToJsonElement(e.response()?.errorBody()?.string().orEmpty()).jsonObject["code"]?.jsonPrimitive?.content }.getOrNull()
    } else null
    return when(code) {
        "ACCESS_REQUIRED" -> "Akses belum dapat diverifikasi. Periksa kode atau masuk kembali."
        "PLATFORM_ACCOUNT" -> "Akun platform digunakan di Web Admin. Gunakan akun usaha di aplikasi ini."
        "DELIVERY_BLOCKED" -> "Pengiriman kode belum tersedia (BLOCKED). Hubungi pengelola."
        "TRY_LATER" -> "Terlalu banyak percobaan. Tunggu sebelum mencoba lagi."
        "CONFLICT" -> "Data atau status tidak cocok. Periksa undangan dan pengajuan yang sudah ada."
        "INVALID_REQUEST" -> "Periksa nomor +62, email, dan isian Anda."
        "MODULE_ACCESS_REQUIRED" -> "Akses modul belum tersedia untuk akun dan perangkat ini. Hubungi pengelola."
        "DEVICE_NOT_OWNER", "IDENTITY_MISMATCH" -> "Data perangkat ini milik akses lain. Data tetap disimpan; gunakan pemulihan yang disetujui pengelola."
        else -> "Belum dapat terhubung. Status akun belum diketahui; data lokal tetap disimpan."
    }
}
class AuthViewModel(private val repository: AuthRepository) : ViewModel() {
    private val mutable = MutableStateFlow(AuthUiState())
    val state = mutable.asStateFlow()
    fun edit(change: (AuthUiState)->AuthUiState) { if(!mutable.value.busy)mutable.value=change(mutable.value) }
    fun page(page:AuthPage) { edit { it.copy(page=page,message=null,password="",code="",confirmed=false) } }
    private fun action(block: suspend ()->Unit) {
        if(mutable.value.busy)return
        mutable.value=mutable.value.copy(busy=true,message=null)
        viewModelScope.launch {
            try { block() } catch(e:CancellationException){throw e} catch(e:Exception){mutable.value=mutable.value.copy(message=authProblem(e),password="",code="")}
            finally { mutable.value=mutable.value.copy(busy=false) }
        }
    }
    private suspend fun refreshAccount() {
        mutable.value=mutable.value.copy(snapshot=null)
        val snapshot=repository.snapshot()
        mutable.value=mutable.value.copy(snapshot=snapshot,page=AuthPage.ACCOUNT,password="",code="",challenge=null)
    }
    fun refresh()=action { refreshAccount() }
    fun expire() { mutable.value=mutable.value.copy(snapshot=null,page=AuthPage.HOME,message="Session berakhir. Masuk kembali; data offline tetap disimpan.",password="",code="") }
    fun login() { val s=mutable.value;action { repository.login(s.email,s.password);refreshAccount() } }
    fun phone() { val s=mutable.value;action {
        val c=repository.challenge("REGISTER","WHATSAPP",s.phone)
        mutable.value=mutable.value.copy(page=AuthPage.CODE,challenge=c,purpose="LOGIN",code="")
    } }
    fun register() { val s=mutable.value;action {
        val c=repository.register(s.name,s.phone,s.email)
        mutable.value=mutable.value.copy(page=AuthPage.CODE,challenge=c,purpose="REGISTER",code="")
    } }
    fun challenge(purpose:String,channel:String) {val s=mutable.value;action {
        val c=repository.challenge(purpose,channel,if(purpose=="RESET_PASSWORD")s.email else "")
        mutable.value=mutable.value.copy(page=AuthPage.CODE,challenge=c,purpose=purpose,code="",password="")
    } }
    fun verify() {val s=mutable.value;action {
        repository.verify(s.challenge?.id ?: throw AuthFault("ACCESS_REQUIRED"),s.code,s.password)
        if(s.purpose=="RESET_PASSWORD")mutable.value=mutable.value.copy(page=AuthPage.EMAIL,password="",code="",challenge=null,message="Password diperbarui. Masuk kembali.")
        else refreshAccount()
    } }
    fun activate(id:String)=action { repository.activate(id);refreshAccount() }
    fun apply() {val s=mutable.value;if(!s.confirmed)return;action { repository.apply(s.business,s.timezone);refreshAccount() } }
    fun logout()=action { repository.logout();mutable.value=AuthUiState(busy=true,message="Sudah keluar. Data offline tetap disimpan.") }
    fun open(member:AuthMembership,prepare:suspend(AuthMembership,String)->Unit) {
        val account=mutable.value.snapshot?.session?.account?.id ?: return
        action { prepare(member,account) }
    }
}
