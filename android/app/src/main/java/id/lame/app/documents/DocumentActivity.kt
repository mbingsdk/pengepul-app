package id.lame.app.documents

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.gestures.rememberTransformableState
import androidx.compose.foundation.gestures.transformable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.Scaffold
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.draw.clipToBounds
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import id.lame.app.LameApplication
import id.lame.app.ui.designsystem.*
import kotlinx.coroutines.launch

fun documentPreviewIntent(context: Context, ref: DocumentRef) = Intent(context, DocumentActivity::class.java).apply {
    putExtra("kind", ref.kind.name); putExtra("business", ref.business); putExtra("actor", ref.actor)
    putExtra("source", ref.source); putExtra("version", ref.version)
}
class DocumentActivity : ComponentActivity() {
    private val printers = mutableSetOf<DocumentPrintAdapter>()
    override fun onDestroy() {
        printers.toList().forEach { it.onFinish() }
        super.onDestroy()
    }
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        enableEdgeToEdge()
        val ref = try { DocumentRef(DocumentKind.valueOf(intent.getStringExtra("kind").orEmpty()),
            intent.getStringExtra("business").orEmpty(), intent.getStringExtra("actor").orEmpty(),
            intent.getStringExtra("source").orEmpty(), intent.getStringExtra("version")) }
        catch (_: Exception) { finish(); return }
        val repository = (application as LameApplication).container.documentRepository
        androidx.work.WorkManager.getInstance(this).enqueue(
            androidx.work.OneTimeWorkRequestBuilder<DocumentCleanupWorker>()
                .setInitialDelay(DOCUMENT_RETENTION_MS, java.util.concurrent.TimeUnit.MILLISECONDS).build())
        setContent {
            LameTheme {
                val model: DocumentViewModel = viewModel(factory = viewModelFactory {
                    initializer { DocumentViewModel(ref, repository, createSavedStateHandle()) }
                })
                val state by model.state.collectAsStateWithLifecycle()
                val scope = rememberCoroutineScope()
                val exports = remember { DocumentExports(this) }
                val owner = LocalLifecycleOwner.current
                DisposableEffect(owner, model) {
                    val observer = LifecycleEventObserver { _, event -> when (event) {
                        Lifecycle.Event.ON_RESUME -> { model.reload(); scope.launch { exports.cleanup() } }
                        Lifecycle.Event.ON_STOP -> model.background()
                        else -> Unit
                    } }
                    owner.lifecycle.addObserver(observer)
                    onDispose { owner.lifecycle.removeObserver(observer) }
                }
                // Also handles already-resumed Compose creation; duplicate reload
                // is coalesced by the ViewModel busy guard.
                LaunchedEffect(model) { model.reload() }
                val save = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
                    result.data?.data?.takeIf { result.resultCode == RESULT_OK && it.scheme == "content" }?.let { uri ->
                        model.export(DocumentHandoff.SAVE) { d ->
                            saveDocument(this@DocumentActivity, repository, d, uri)
                        }
                    }
                }
                DocumentScreen(ref, state, model::reload, model::page, { finish() }, {
                    save.launch(documentSaveIntent(ref))
                }, { share ->
                    model.export { d ->
                        val uri = exports.publish(d)
                        repository.validate(d)
                        try {
                            val action = documentExternalIntent(uri, share)
                            startActivity(if (share) Intent.createChooser(action, "Bagikan PDF") else action)
                        } catch (_: ActivityNotFoundException) { throw DocumentFault("NO_READER") }
                    }
                }, {
                    model.export(DocumentHandoff.PRINT) { d ->
                        lateinit var adapter: DocumentPrintAdapter
                        adapter = prepareDocumentPrint(repository, d) { error ->
                            printers.remove(adapter); model.printEnded(error)
                        }
                        printers.add(adapter); model.printStarted()
                        handoffDocumentPrint(this@DocumentActivity, adapter)
                    }
                })
            }
        }
    }
}

@Composable
fun DocumentScreen(ref: DocumentRef, state: DocumentState, retry: () -> Unit, page: (Int) -> Unit,
    back: () -> Unit, save: () -> Unit, external: (Boolean) -> Unit, print: () -> Unit = {}) {
    BackHandler(onBack = back)
    var zoom by rememberSaveable(ref, state.page) { mutableFloatStateOf(1f) }
    var offset by remember(ref, state.page) { mutableStateOf(Offset.Zero) }
    var viewport by remember { mutableStateOf(IntSize.Zero) }
    val transform = rememberTransformableState { scale, pan, _ ->
        zoom = (zoom * scale).coerceIn(1f, 4f)
        offset = Offset((offset.x + pan.x).coerceIn(-viewport.width * (zoom - 1) / 2, viewport.width * (zoom - 1) / 2),
            (offset.y + pan.y).coerceIn(-viewport.height * (zoom - 1) / 2, viewport.height * (zoom - 1) / 2))
    }
    Scaffold(containerColor = LameColors.canvas, topBar = { LameModuleBar("Pratinjau Nota", back) }) { insets ->
        Column(Modifier.fillMaxSize().padding(insets).consumeWindowInsets(insets).imePadding()
            .verticalScroll(rememberScrollState()).padding(LameSpacing.medium),
            verticalArrangement = Arrangement.spacedBy(LameSpacing.medium)) {
            Text(ref.kind.title, style = LameTypography.workspaceTitle)
            LameAuditDetails {
                Text("Sumber ${ref.source}", style = LameTypography.caption)
                ref.version?.let { Text("Versi $it", style = LameTypography.caption) }
            }
            if (state.busy) Text("Memuat dokumen terotorisasi…")
            state.error?.let { Text(documentProblem(it), color = LameColors.danger) }
            state.message?.let { Text(it, color = LameColors.info) }
            if (state.printing) Text("Dialog cetak Android aktif; hasil cetak belum dikonfirmasi.")
            if (state.bitmap == null) {
                LameSecondaryButton("Coba lagi", retry, Modifier.fillMaxWidth(), !state.busy)
            } else {
                Text("Halaman ${state.page + 1} dari ${state.pages}", style = LameTypography.label)
                Box(Modifier.fillMaxWidth().aspectRatio(state.bitmap.width.toFloat() / state.bitmap.height)
                    .clipToBounds().testTag("document-page").onSizeChanged { viewport = it }
                    .transformable(transform, canPan = { zoom > 1f })) {
                    Image(state.bitmap.asImageBitmap(), "Halaman nota ${state.page + 1}", Modifier.fillMaxSize().graphicsLayer {
                        scaleX = zoom; scaleY = zoom; translationX = offset.x; translationY = offset.y
                    })
                }
                FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                    TextButton({ page(state.page - 1) }, enabled = !state.busy && state.page > 0) { Text("Halaman sebelumnya") }
                    TextButton({ page(state.page + 1) }, enabled = !state.busy && state.page + 1 < state.pages) { Text("Halaman berikutnya") }
                }
                FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                    TextButton({ zoom = (zoom + .5f).coerceAtMost(4f) }, enabled = zoom < 4f) { Text("Perbesar") }
                    TextButton({ zoom = 1f; offset = Offset.Zero }) { Text("Ukuran awal") }
                }
                Text("Zoom ${(zoom * 100).toInt()}%. Cubit untuk memperbesar, geser untuk melihat rincian.")
                Text("Salinan yang disimpan atau dibagikan keluar aplikasi tidak dapat dicabut oleh Lame.")
                Text("Nota bukan konfirmasi transfer bank, bukti seluruh utang lunas, atau invoice resmi.")
                LameButton("Simpan PDF", save, Modifier.fillMaxWidth(), !state.busy)
                LameSecondaryButton("Bagikan PDF", { external(true) }, Modifier.fillMaxWidth(), !state.busy)
                LameSecondaryButton("Buka dengan aplikasi PDF", { external(false) }, Modifier.fillMaxWidth(), !state.busy)
                LameSecondaryButton("Cetak PDF", print, Modifier.fillMaxWidth(), !state.busy && !state.printing)
                Text("Cetak A4, semua halaman. Jika printer tidak tersedia, pilih atau aktifkan layanan pada dialog Android. Batal tidak mengubah transaksi.", style = LameTypography.caption)
                state.digest?.let { Text("SHA-256 konten sumber: $it. Bukan hash file atau tanda tangan digital.", style = LameTypography.caption) }
            }
        }
    }
}

/** Call only from a server-accepted source/version, never from draft IDs. */
@Composable
fun DocumentButton(kind: DocumentKind, business: String, source: String, version: String? = null, actor: String? = null) {
    val context = LocalContext.current
    val app = context.applicationContext as? LameApplication ?: return
    val repository = app.container.documentRepository
    var ref by remember(kind, business, source, version, actor) { mutableStateOf<DocumentRef?>(null) }
    LaunchedEffect(kind, business, source, version, actor) {
        ref = runCatching {
            val grant = repository.access.grant(kind, business) ?: return@runCatching null
            DocumentRef(kind, business, actor ?: grant.actor, source, version).takeIf { grant.permits(it, System.currentTimeMillis()) }
        }.getOrNull()
    }
    val r = ref ?: return
    val grant by remember(r) { repository.access.watch(r) }.collectAsStateWithLifecycle(null)
    if (grant != null) LameSecondaryButton("Lihat Nota${version?.let { " versi ${it.takeLast(8)}" }.orEmpty()}",
        { context.startActivity(documentPreviewIntent(context, r)) }, Modifier.fillMaxWidth())
}
