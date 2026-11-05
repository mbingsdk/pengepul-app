package id.lame.app.auth

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import id.lame.app.core.AppContainer
import id.lame.app.ui.designsystem.*
import id.lame.app.purchase.sync.timestampMillis
import kotlinx.coroutines.delay

@Composable fun AuthApp(container:AppContainer,onLegacy:()->Unit,onOpen:suspend(AuthMembership,String)->Unit) {
    val model:AuthViewModel=viewModel(factory=viewModelFactory { initializer { AuthViewModel(container.authRepository) } })
    val state by model.state.collectAsStateWithLifecycle()
    LaunchedEffect(state.snapshot?.session?.id,state.snapshot?.session?.expiresAt) {
        state.snapshot?.session?.expiresAt?.let { delay((timestampMillis(it)-System.currentTimeMillis()).coerceAtLeast(0));model.expire() }
    }
    BackHandler(state.page!=AuthPage.HOME) { model.page(if(state.snapshot!=null)AuthPage.ACCOUNT else AuthPage.HOME) }
    AuthContent(state,model::edit,model::page,model::login,model::phone,model::register,model::verify,model::challenge,
        model::refresh,model::activate,model::apply,model::logout,onLegacy,{model.open(it,onOpen)})
}

@Composable fun AuthContent(s:AuthUiState,edit:((AuthUiState)->AuthUiState)->Unit,page:(AuthPage)->Unit,
    login:()->Unit,phone:()->Unit,register:()->Unit,verify:()->Unit,challenge:(String,String)->Unit,
    refresh:()->Unit,activate:(String)->Unit,apply:()->Unit,logout:()->Unit,legacy:()->Unit,open:(AuthMembership)->Unit) {
    Surface(Modifier.fillMaxSize(),color=LameColors.canvas) {
        Box(Modifier.fillMaxSize().safeDrawingPadding().imePadding(),contentAlignment=Alignment.TopCenter) {
            Column(Modifier.widthIn(max=LameSize.content).fillMaxWidth().verticalScroll(rememberScrollState()).padding(LameSpacing.large),verticalArrangement=Arrangement.spacedBy(LameSpacing.medium)) {
                LameWordmark()
                if(s.busy)LinearProgressIndicator(Modifier.fillMaxWidth())
                s.message?.let { Text(it,color=LameColors.danger,style=LameTypography.body) }
                when(s.page) {
                    AuthPage.HOME -> {
                        Text("Selamat datang di Lame",style=LameTypography.titleLarge)
                        Text("Masuk ke usaha Anda atau ajukan usaha baru.",style=LameTypography.body)
                        LameButton("Masuk dengan nomor HP",{page(AuthPage.PHONE)},Modifier.fillMaxWidth(),!s.busy)
                        LameSecondaryButton("Masuk dengan email",{page(AuthPage.EMAIL)},Modifier.fillMaxWidth(),!s.busy)
                        LameSecondaryButton("Ajukan usaha baru",{page(AuthPage.REGISTER)},Modifier.fillMaxWidth(),!s.busy)
                        TextButton({page(AuthPage.RECOVERY)},enabled=!s.busy){Text("Lupa password / bantuan")}
                        TextButton(refresh,enabled=!s.busy){Text("Lanjutkan akun tersimpan")}
                        TextButton(legacy,enabled=!s.busy){Text("Buka data perangkat lama")}
                    }
                    AuthPage.PHONE -> {
                        Text("Masuk dengan nomor HP",style=LameTypography.titleLarge)
                        Text("Kode dikirim ke WhatsApp nomor yang terdaftar. Verifikasi tidak mengaktifkan izin modul.")
                        LameTextField(s.phone,{v->edit{it.copy(phone=v)}},"Nomor WhatsApp (+62)",Modifier.fillMaxWidth(),enabled=!s.busy,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Phone))
                        LameButton("Kirim kode",phone,Modifier.fillMaxWidth(),!s.busy&&s.phone.isNotBlank())
                    }
                    AuthPage.EMAIL -> {
                        Text("Masuk dengan email",style=LameTypography.titleLarge)
                        EmailField(s,edit)
                        PasswordField(s,edit,"Password")
                        LameButton("Masuk",login,Modifier.fillMaxWidth(),!s.busy&&s.email.isNotBlank()&&s.password.isNotEmpty())
                    }
                    AuthPage.REGISTER -> {
                        Text("Ajukan usaha baru",style=LameTypography.titleLarge)
                        Text("Verifikasi kontak Anda dahulu. Usaha menunggu keputusan pengelola.")
                        LameTextField(s.name,{v->edit{it.copy(name=v)}},"Nama Anda",Modifier.fillMaxWidth(),enabled=!s.busy)
                        LameTextField(s.phone,{v->edit{it.copy(phone=v)}},"Nomor WhatsApp (+62)",Modifier.fillMaxWidth(),enabled=!s.busy,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Phone))
                        EmailField(s,edit,"Email (opsional)")
                        Text("Verifikasi akun bukan persetujuan menerima pesan pemasaran.",style=LameTypography.caption)
                        LameButton("Verifikasi nomor",register,Modifier.fillMaxWidth(),!s.busy&&s.name.isNotBlank()&&s.phone.isNotBlank())
                    }
                    AuthPage.CODE -> {
                        Text("Verifikasi akun",style=LameTypography.titleLarge)
                        Text("Masukkan kode 8 digit. Berlaku 5 menit; kirim ulang paling cepat 60 detik.")
                        LameTextField(s.code,{v->edit{it.copy(code=v.take(8))}},"Kode verifikasi",Modifier.fillMaxWidth(),enabled=!s.busy,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.NumberPassword))
                        if(s.purpose in setOf("VERIFY_EMAIL","RESET_PASSWORD"))PasswordField(s,edit,"Password baru (min. 15 karakter)")
                        LameButton("Konfirmasi kode",verify,Modifier.fillMaxWidth(),!s.busy&&s.code.length==8)
                    }
                    AuthPage.RECOVERY -> {
                        Text("Pulihkan akun",style=LameTypography.titleLarge)
                        Text("Gunakan email yang sudah diverifikasi. Jika seluruh kontak hilang, hubungi pengelola; data offline jangan dihapus.")
                        EmailField(s,edit)
                        LameButton("Kirim kode pemulihan",{challenge("RESET_PASSWORD","EMAIL")},Modifier.fillMaxWidth(),!s.busy&&s.email.isNotBlank())
                    }
                    AuthPage.APPLY -> {
                        Text("Pengajuan usaha",style=LameTypography.titleLarge)
                        LameTextField(s.business,{v->edit{it.copy(business=v)}},"Nama usaha",Modifier.fillMaxWidth(),enabled=!s.busy)
                        Text("Zona waktu",style=LameTypography.label)
                        listOf("Asia/Makassar","Asia/Jakarta","Asia/Jayapura").forEach { zone ->
                            Row(verticalAlignment=Alignment.CenterVertically) { RadioButton(s.timezone==zone,{edit{it.copy(timezone=zone)}},enabled=!s.busy);Text(zone) }
                        }
                        Row(verticalAlignment=Alignment.CenterVertically){Checkbox(s.confirmed,{v->edit{it.copy(confirmed=v)}},enabled=!s.busy);Text("Data benar. Pengajuan menunggu persetujuan.",Modifier.weight(1f))}
                        LameButton("Kirim pengajuan",apply,Modifier.fillMaxWidth(),!s.busy&&s.confirmed&&s.business.isNotBlank())
                    }
                    AuthPage.ACCOUNT -> {
                        Text("Akun & usaha",style=LameTypography.titleLarge)
                        val snapshot=s.snapshot
                        if(snapshot==null)Text("Status belum diketahui. Perbarui saat terhubung.")
                        else {
                            val account=snapshot.session.account
                            Text(account.name,style=LameTypography.titleMedium);Text(account.phone)
                            if(!account.phoneVerified)LameButton("Verifikasi nomor HP",{challenge("VERIFY_PHONE","WHATSAPP")},Modifier.fillMaxWidth(),!s.busy)
                            if(account.email.isNotBlank()&&!account.emailVerified)LameButton("Verifikasi email & buat password",{challenge("VERIFY_EMAIL","EMAIL")},Modifier.fillMaxWidth(),!s.busy)
                            snapshot.invitations.forEach { invitation ->
                                LameCard(Modifier.fillMaxWidth()) {
                                    Text(invitation.name,style=LameTypography.titleMedium)
                                    Text(when(invitation.status){"ACTIVATED"->"Undangan sudah diaktifkan";"EXPIRED"->"Undangan kedaluwarsa";else->"Undangan pemilik"})
                                    if(invitation.status=="INVITED")LameButton("Aktifkan akun usaha",{activate(invitation.id)},enabled=!s.busy&&account.phoneVerified&&(invitation.method!="EMAIL_PASSWORD"||account.emailVerified))
                                }
                            }
                            snapshot.memberships.forEach { member ->LameActionRow(member.name,{open(member)},detail=member.role) }
                            snapshot.applications.forEach { application ->LameListRow(application.name,when(application.status){"PENDING"->"Menunggu persetujuan";"APPROVED"->"Disetujui";"REJECTED"->"Ditolak: ${application.reason}";else->"Status belum diketahui"}) }
                            if(snapshot.memberships.isEmpty()&&snapshot.invitations.isEmpty()&&snapshot.applications.isEmpty())Text("Belum ada usaha yang terhubung.")
                            if(snapshot.applications.isEmpty())LameSecondaryButton("Ajukan usaha",{page(AuthPage.APPLY)},Modifier.fillMaxWidth(),!s.busy&&account.phoneVerified&&(account.email.isBlank()||account.emailVerified))
                            Text("Login tidak otomatis memberi izin transaksi, saldo, stok, atau langganan.",style=LameTypography.caption)
                        }
                        LameSecondaryButton("Perbarui status",refresh,Modifier.fillMaxWidth(),!s.busy)
                        LameSecondaryButton("Keluar akun",logout,Modifier.fillMaxWidth(),!s.busy)
                        TextButton(legacy,enabled=!s.busy){Text("Data perangkat lama tetap tersedia")}
                    }
                }
                if(s.page!=AuthPage.HOME)TextButton({page(if(s.snapshot!=null&&s.page!=AuthPage.ACCOUNT)AuthPage.ACCOUNT else AuthPage.HOME)},enabled=!s.busy){Text("Kembali")}
            }
        }
    }
}
@Composable private fun EmailField(s:AuthUiState,edit:((AuthUiState)->AuthUiState)->Unit,label:String="Email") {
    LameTextField(s.email,{v->edit{it.copy(email=v)}},label,Modifier.fillMaxWidth(),enabled=!s.busy,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Email))
}
@Composable private fun PasswordField(s:AuthUiState,edit:((AuthUiState)->AuthUiState)->Unit,label:String) {
    LameTextField(s.password,{v->edit{it.copy(password=v)}},label,Modifier.fillMaxWidth(),enabled=!s.busy,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Password),visualTransformation=PasswordVisualTransformation())
}
