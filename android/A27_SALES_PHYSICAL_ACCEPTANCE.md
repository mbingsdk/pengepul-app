# A2.7 — Physical Sales & Receivables acceptance

**PASS dalam batas fixture A2.7.** Base aplikasi: `a0af0ef`.
Approval fixture diberikan eksplisit oleh pengguna; waktu penerimaan transaksi
mengikuti timestamp server pada receipt, termasuk pergantian tanggal WITA.
Ini menutup gap Sales/piutang yang ditunda di [A2.6](A26_PURCHASE_PHYSICAL_ACCEPTANCE.md),
bukan klaim production readiness atau pengulangan seluruh acceptance terdahulu.

## Perangkat dan preservasi

POCO X5 5G fisik, model `22111317PG`, Android 12/API 31, 1080×2400,
density 440 (sekitar 393dp). Pengujian UI memakai font scale **1.6**.
Run transaksi berhasil pada UID baru `id.lame.app.a27b.debug`, runner
`id.lame.app.a27b.debug.test`, API loopback port 18087.

Hash database, WAL dan credential preferences sebelum/sesudah **identik** untuk
`id.lame.app.debug`, `id.lame.app.a25.debug`, `id.lame.app.a26.debug`, serta
instalasi percobaan awal `id.lame.app.a27.debug`. Tidak ada uninstall, clear-data,
penggantian enrollment, atau penyalinan database/Keystore instalasi lama.
UID baru memakai Keystore-nya sendiri; dekripsi ulang seluruh alias lama tidak
diuji. Font dipulihkan ke **0.81**, stay-awake ke **0**, reverse uji dihapus.

## Grant dan cutover yang diizinkan

PostgreSQL disposable baru menerapkan **23 migrasi**. User/membership fixture
disiapkan sebagai master test, kemudian `salesapi.Provision` resmi membuat
device/bearer baru: OWNER, scope `sales.read`, `customer.write`, `sales.write`,
`receivable.read`, `customer.payment`, expiry server kurang dari dua jam.
Tidak ada Purchase/Finance/Inventory grant; query PostgreSQL dan Room memeriksanya.
Provisioning FIELD_WORKER ditolak. Tidak ada perpanjangan grant atau perubahan
expiry lewat SQL. Probe write-only/tenant lain dan probe expiry 20 detik juga
memakai provisioning resmi dengan batas eksplisit.

Enrollment utama memakai `AppContainer.enrollSales`: capabilities diverifikasi
dan bearer disimpan via Keystore. Ini bukan tes klik formulir enrollment.
Token dikirim lewat pipe privat/argumen runner dalam memori; tidak ditulis ke
artefak. Ini mengikuti pola integration fixture, bukan klaim pengujian CLI
pengiriman credential produksi melalui file privat.

Kedua cutover awalnya DISABLED. Pelanggan, draft dan review dibuat melalui UI
dan diterima server **sebelum** aktivasi; snapshot membuktikan belum ada posting.
Setelah persetujuan pengguna: Inventory `DryRun`/`Activate` memasang 10.000g pada
masing-masing dua dimensi. Customer Receivable memakai pola helper integration
yang sudah ada: `customer_receivable_plan`, frozen canonical plan/digest, lalu
insert cutover dalam transaksi terpisah. Trigger memeriksa OWNER, manifest,
digest dan kelengkapan opening Rp700 untuk pelanggan yang dibuat lewat UI.
Efek ledger/movement tidak diinsert langsung; tidak ada helper/endpoint produksi baru.
Tidak ada cutover development/pilot, backfill, atau transaksi bank.

## Evidence fisik dan cakupan UI

[PhysicalSalesPilotTest.kt](app/src/androidTest/java/id/lame/app/sales/PhysicalSalesPilotTest.kt)
menjalankan **14 tahap terarah PASS** pada POCO. Nama metode berikut adalah
referensi assertion, bukan satu full-suite run.

| Tahap | Metode dan assertion utama |
| --- | --- |
| Enrollment independen | `enrollIndependentSalesOnly`: OWNER, lima scope, TTL, tidak ada grant modul lain |
| Inactive/UNKNOWN, popup | `inactiveModulePopupAndUnknownBalance`: saldo belum ada, pembayaran disabled; popup 160%, Tutup terlihat dan Back menutup |
| Pelanggan/draft offline | `offlineCustomerAndMultiSegmentDraftThroughCompose`: input pelanggan dan tiga segmen, keyboard/scroll, double tap konfirmasi; tepat dua intent PENDING, dependency CUSTOMER, belum ada receipt |
| Restart/sync/review | `synchronizeDraftAndReviewThroughCompose`: intent lama tersinkron setelah force-stop; review dikonfirmasi lewat UI, actor/hash/total diverifikasi, tanpa FINALIZE |
| Opening yang sah | `refreshActivatedFixtureWithoutFinalizing`: capabilities ACTIVE dan snapshot piutang Rp700 dari server; belum ada final intent |
| Final offline/UNKNOWN | `offlineFinalConfirmationThroughCompose`, `committedFinalResponseLostShowsUnknown`: satu intent final dari UI, saldo cache tetap Rp700; respons commit hilang, state UNKNOWN dan receipt lokal belum ada |
| Recovery final | `recoverOriginalFinalAndConcurrentReplay`: dua sync, receipt asli, dua POST replay paralel; saldo cache tetap Rp700 sampai aksi Perbarui piutang mengambil Rp1.705 |
| Pembayaran sebagian | `offlinePartialPaymentThroughCompose`, `committedPaymentResponseLostShowsUnknown`, `recoverOriginalPartialAndRefreshBalance`: UI mencatat Rp705, double tap satu intent; response-loss/restart/recovery; cache Rp1.705 sampai refresh mengambil Rp1.000 |
| Overpayment/pelunasan | `overpaymentRejectedAndFullPaymentThroughCompose`: Rp1.001 terhadap Rp1.000 ditolak UI dan HTTP; koreksi eksplisit formulir yang sama, konfirmasi Rp1.000 lewat UI; saldo tetap Rp1.000 hingga refresh server menjadi Rp0; replay seluruh enam operasi identik |
| Scope/tenant/expiry | `physicalHttpAuthorizationIsolationAndExpiry`: write-only read 403, foreign read/receipt 404, foreign payload 403, pembayaran terhadap nol 409; grant read sungguhan expired, UI menyembunyikan cache dan server menolak 403 |
| Revocation utama | `revokedMainGrantHidesCacheWithoutDeletingIntents`: revoke resmi, sync AccessRequired, workspace ditolak; enam intent/receipt ACK tetap ada, startup tidak menampilkan saldo |

Pelanggan → draft → review → finalisasi → dua pembayaran benar-benar memakai
klik/input **Compose produksi**, MainActivity/Owner navigation, Room/outbox,
Go HTTP dan PostgreSQL. Tidak memakai controlled transport untuk transaksi ini.
Sync/replay dipicu melalui sync/transport produksi; fault proxy menutup respons
setelah commit. Barrier menahan dua receipt GET nyata sebelum ACK; concurrent
POST replay memakai payload asli. Ini bukan klaim semua variasi scheduler/OEM diuji.

Tes expiry terpisah merender `SalesScreen` produksi pada MainActivity dengan
Room khusus dan grant read HTTP sungguhan dalam memori, tanpa mengganti enrollment
utama atau mengarang saldo. Revocation diuji pada repository/enrollment utama.
Tidak ada klaim FIELD_WORKER dengan grant ilegal berhasil di-enroll atau seluruh
form provisioning diuji lewat UI. Offline memakai fault proxy lokal, bukan
airplane mode atau gangguan koneksi instalasi lain.

## Rekonsiliasi eksak dan receipt asli

Harga/berat diinput eksplisit pada fixture: 1g × Rp500/kg → Rp1;
1g × Rp1.500/kg → Rp2; 1.001g × Rp1.001/kg → Rp1.002.
Half-up sekali per segmen: **1.003g / Rp1.005**. Reviewer dan final actor sama.

| Snapshot | Final sale | Payment | Piutang ledger | Total stok |
| --- | ---: | ---: | ---: | ---: |
| Initial / dua intent offline | 0 | 0 | belum aktif | belum aktif |
| Draft + review diterima | 0 | 0 | belum aktif | belum aktif |
| Approved opening / final intent offline | 0 | 0 | Rp700 | 20.000g |
| Final commit, respons hilang | 1 | 0 | Rp1.705 | 18.997g |
| Final recovery/replay / partial intent offline | 1 | 0 | Rp1.705 | 18.997g |
| Partial commit, respons hilang / recovery | 1 | 1 | Rp1.000 | 18.997g |
| Pelunasan / seluruh replay / revoke | 1 | 2 | **Rp0** | **18.997g** |

Tepat **satu SALE_OUT source**, dengan **dua movement**: −2g pada dimensi A
dan −1.001g pada dimensi B; stock akhir 9.998g dan 8.999g. Pembayaran/replay
tidak menambah movement. Ada satu final receipt; dua payment operation/source/
receipt; empat effect dan empat ledger entry (OPENING +700, SALE +1005,
PAYMENT −705, PAYMENT −1000). Enam API operation/receipt/audit: CUSTOMER,
DRAFT, REVIEW, FINALIZE, PAYMENT, PAYMENT; satu customer revision.

`validate.py` mencocokkan **semua enam receipt Room dengan result PostgreSQL**,
payload/SHA-256/source ID dari intent offline sampai revoke, dan final review
bindings. SQL snapshot setelah loss dan setelah recovery identik untuk masing-masing
final/payment. Dua respons benar-benar hilang; setiap recovery barrier mengamati
dua request. Tidak ada ID pengganti untuk menebak hasil yang belum diketahui.

Empat percobaan UPDATE/DELETE histori ditolak dengan SQLSTATE 23514 dan pesan
immutable yang tepat; transaksi probe di-rollback. Snapshot akhir sama dengan
snapshot lunas. Receipt tidak dipakai sebagai saldo terkini; refresh posisi
ledger diverifikasi terpisah. `reconciliation-verification.json`: PASS.

## Build, bukti dan percobaan awal

Debug/release, test APK, **45 JVM tests (0 failure)** dan lint **0 temuan** PASS.
Unit Go `go test ./internal/sales ./internal/salesapi` PASS. Migrasi/rekonsiliasi
di atas memakai PostgreSQL nyata; tidak ada klaim full backend integration suite
atau full emulator/device regression baru. JVM dipakai ulang setelah perubahan
harness saja; source produksi dan perilaku modul lama tidak berubah.

Workflow skill `gradle-run`, entrypoint `gradlew.bat`, seluruh pertanyaan exit 0:

- “A27 isolated debug release JVM physical test APK and lint pass?”
- “A27 final physical fault-stage controls compile and pass lint?”
- “A27 fresh UID and corrected topbar selectors build and pass lint?”
- “A27 expiry assertions respect conservative Date precision and compile?”

Workflow sudah di-finish; hanya log milik wrapper dibersihkan. Seluruh 14 metode
juga dijalankan tanpa opt-in: **14 assumption skips**, bukan 14 transaksi tambahan.

Ada **19 PNG fisik** di `.cache/android-a27/physical/a2-evidence/`.
Popup, keyboard/draft 160%, UNKNOWN versus receipt accepted, saldo lunas dan
expiry-hidden diperiksa langsung. Log tahap, snapshot `sql-*.json`, plan/digest,
`physical/a27-evidence/`, `gradle-results.json`, `verification.json`,
`immutable-verification.json` dan hash before/after tersimpan tersanitasi di
`.cache/android-a27/`. Tidak ada bearer atau data bisnis pilot dalam artefak.

MIUI sempat menolak instalasi; pemasangan dua APK akhirnya disetujui pada HP.
Percobaan UID A27 pertama berhenti pada selector harness yang menggulir topbar
tetap; belum ada transaksi. Fixture itu ditutup dan datanya di HP dipertahankan.
Selector diperbaiki tanpa mengurangi assertion. UID A27b/tenant/grant baru dipakai
untuk run berhasil; grant lama tidak diperpanjang atau operasinya dihidupkan lagi.
Tidak ada failure pada 14 tahap run transaksi yang berhasil.

Fixture/server sudah dihentikan, app uji di-force-stop tanpa menghapus data,
dan pengaturan HP dipulihkan. Tidak ditemukan defect produksi baru: perubahan
hanya harness Android dan laporan. Backend, Web Admin, desain, .gitignore,
schema, aturan transaksi dan SaaS enforcement tetap utuh. Hosted CI tidak dijalankan.

## Batas pilot

Hanya OWNER pada satu POCO/font 160%; bukan seluruh perangkat/OEM/ADMIN atau
semua gangguan jaringan. Production activation, device-loss/Keystore recovery,
rekonsiliasi bisnis nyata, refunds/returns/credit/compensation dan transfer bank
belum disetujui/divalidasi oleh A2.7. Aktivasi tetap fixture-only. Data lokal uji
dipertahankan, tetapi tenant/server disposable tidak menjadi layanan pilot aktif.
