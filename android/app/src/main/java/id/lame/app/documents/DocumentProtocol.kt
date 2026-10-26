package id.lame.app.documents

import java.io.File

const val DOCUMENT_MAX_BYTES = 8L * 1024 * 1024
const val DOCUMENT_RETENTION_MS = 15L * 60 * 1000
enum class DocumentKind(val module: String, val scope: String?, val title: String) {
    PURCHASE_FINAL("purchase", null, "Nota Pembelian"),
    SALE_FINAL("sales", "sales.read", "Nota Penjualan"),
    SUPPLIER_PAYMENT("finance", "finance.read", "Bukti Pembayaran Pemasok"),
    CUSTOMER_PAYMENT("sales", "receivable.read", "Bukti Pembayaran Pelanggan")
}
private val uuid = Regex("[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}")
fun documentId(value: String) = uuid.matches(value) && value != "00000000-0000-0000-0000-000000000000"
data class DocumentRef(val kind: DocumentKind, val business: String, val actor: String, val source: String, val version: String? = null) {
    init {
        require(listOf(business, actor, source).all(::documentId))
        require(if (kind == DocumentKind.PURCHASE_FINAL) version != null && documentId(version) else version == null)
    }
    val filename get() = "lame-${kind.name.lowercase(java.util.Locale.ROOT)}-$source${version?.let { "-$it" }.orEmpty()}.pdf"
}
// Metadata only. Bearers never enter ViewModels, saved state, Room or file names.
data class DocumentGrant(val business: String, val actor: String, val device: String, val role: String,
    val scopes: Set<String>, val expires: Long, val server: Long, val fetched: Long, val blocked: Boolean, val module: String) {
    fun remaining(now: Long): Long = try {
        val elapsed = Math.subtractExact(now, fetched)
        if (blocked || role !in setOf("OWNER", "ADMIN") || elapsed < 0) 0
        else Math.subtractExact(Math.subtractExact(expires, server), elapsed).coerceAtLeast(0)
    } catch (_: ArithmeticException) { 0 }
    fun permits(ref: DocumentRef, now: Long) = module == ref.kind.module && business == ref.business && actor == ref.actor &&
        remaining(now) > 0 && (ref.kind.scope == null || ref.kind.scope in scopes)
}
class DocumentFault(val code: String) : Exception(code)
data class DownloadedDocument(val file: File, val digest: String)
data class AuthorizedDocument(val ref: DocumentRef, val file: File, val digest: String, val grant: DocumentGrant)
enum class DocumentHandoff(val message: String) {
    SAVE("Penyimpanan selesai. Salinan di luar Lame tidak dapat dicabut."),
    EXTERNAL("PDF diserahkan ke aplikasi pilihan. Penerimaan oleh orang lain belum dikonfirmasi."),
    PRINT("Permintaan cetak diteruskan ke sistem Android. Kertas tercetak belum dikonfirmasi.")
}
fun documentProblem(code: String): String = when (code) {
    "ACCESS_REQUIRED" -> "Akses nota tidak tersedia atau telah berubah. Periksa akses pada modul asal."
    "NOT_FOUND" -> "Sumber dokumen belum ditemukan atau belum diterima server. Muat rincian pada modul asal."
    "RETRY_REQUIRED" -> "Sumber sedang diperiksa. Coba lagi untuk sumber dan versi yang sama."
    "LIMIT" -> "Dokumen melampaui batas atau sumbernya belum dapat dibuat menjadi PDF."
    "OFFLINE" -> "Nota baru memerlukan koneksi. Tidak ada PDF parsial yang dapat dibuka."
    "NO_READER" -> "Belum ada aplikasi yang dapat membuka PDF."
    "EXPORT_FAILED" -> "PDF belum berhasil disimpan atau dibagikan. Periksa tujuan, lalu coba lagi."
    "NO_PRINT_SERVICE" -> "Layanan cetak Android tidak tersedia. Aktifkan layanan cetak atau gunakan Simpan PDF."
    "PRINT_ALL_PAGES" -> "Pilih semua halaman. Cetak sebagian halaman belum didukung; tidak ada halaman pengganti yang dikirim."
    "PRINT_A4" -> "Nota asli menggunakan A4 tegak. Pilih ukuran A4; tata letak tidak diubah oleh Lame."
    "PRINT_FAILED" -> "PDF belum dapat diserahkan ke sistem cetak. Periksa layanan cetak dan koneksi, lalu coba lagi."
    else -> "Dokumen belum dapat dibuka dengan aman. Coba lagi saat terhubung."
}
