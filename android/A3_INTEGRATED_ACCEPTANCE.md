# A3 — Integrated Field-to-Owner physical acceptance

**PASS dalam batas fixture A3**, pada 30 Oktober 2026 WITA. Base aplikasi
`87fc9fd`. Sebanyak **27 tahap instrumentation terarah PASS** pada POCO fisik,
dengan transaksi melalui launcher/Compose produksi, Room/outbox, Go HTTP nyata,
dan satu tenant PostgreSQL disposable. Ini bukan klaim satu full device suite
27/27 tanpa kegagalan awal; percobaan yang diperbaiki dicatat di bawah.

## Perangkat, izin dan preservasi

POCO X5 5G `22111317PG`, Android 12/API 31, 1080×2400, density 440,
sekitar 393dp. Seluruh alur UI A3 memakai font scale **1.6**.
Petugas: `id.lame.app.a3field.debug`, UID **10547**;
Pemilik: `id.lame.app.a3owner.debug`, UID **10545**. Runner masing-masing
memiliki paket/UID test tersendiri. Tidak memakai fixture `a1.disposable=true`.

Audit sebelum/sesudah identik untuk lima instalasi:
`id.lame.app.debug`, `id.lame.app.a25.debug`, `id.lame.app.a26.debug`,
`id.lame.app.a27.debug`, dan `id.lame.app.a27b.debug`.
Yang dibandingkan: UID, SHA-256 seluruh file database termasuk WAL/SHM yang
tersedia, dan encrypted credential preferences. Runner audit mengganti
`LameApplication` dengan `android.app.Application`; tidak membuka Room,
memulai activity/worker, membuat key, atau mengganti enrollment lama.
Alias Keystore yang ada dan dekripsi credential lama juga diverifikasi
sebelum/sesudah: 1 weighing pada instalasi asli; 5 modul pada A25;
4 pada A26; masing-masing 1 Sales pada A27/A27b. Tidak mengekspor key atau token.
Runner lebih dahulu diuji pada UID Petugas baru: tidak membuat database/key.

Persetujuan pengguna hanya mencakup fixture A3 baru. Business berhasil:
`1133d322-5f39-4118-9152-54f03cf773d3`. PostgreSQL 17 disposable tmpfs
menerapkan **23 migrasi**; database/container development tidak dipakai.

- FIELD_WORKER memakai CLI resmi `provision-weighing`, output baru ber-ACL
  privat yang dihapus setelah dibaca parent. Phase 1A tidak memiliki expiry;
  pencabutan resmi saat cleanup diverifikasi SQL terhadap business/device/actor.
- OWNER memakai `purchase.Provision`, `supplierfinance.Provision`,
  `inventoryapi.Provision`, dan `salesapi.Provision`: satu actor, empat device
  independen, expiry server kurang dari dua jam, tanpa perpanjangan.
- Finance: `finance.read`, `payment.record`, `advance.record`, `advance.apply`.
  Inventory hanya `inventory.read`. Sales: `sales.read`, `customer.write`,
  `sales.write`, `receivable.read`, `customer.payment`. Purchase tetap grant sendiri.
- Supplier payable/advance opening Rp0 melalui dry-run/digest/activation internal.
  Inventory opening 0g melalui dry-run/digest/activation internal.
  Receivable memakai plan `[]`, digest dan helper SQL internal yang sudah digunakan
  integration fixture, saat belum ada customer. Customer dibuat kemudian lewat UI.
  Tidak ada opening receivable sintetis atau backfill transaksi lama.

## Matriks bukti A3

Test berada di `app/src/androidTest/java/id/lame/app/`:

| Jalur | Assertion nyata / test | Hasil |
| --- | --- | --- |
| Field dan isolasi akses | `weighing/IntegratedFieldPilotTest.enrollOfficialFieldCredential`: bootstrap resmi, actor FIELD, tidak ada grant keuangan; empat capabilities menolak 403 | PASS |
| Timbang Compose offline | `offlineComposeWeighUndoAndFinalize`: pemasok terkunci, double tap Simpan satu entry, 500+503+10g, Undo 10g; original entries tetap tiga, correction satu, tujuh intent pending | PASS |
| Receipt timbang | `lostResponseKeepsOriginalWeighingIntent`, `recoverAndReplayOriginalWeighingReceipts`: force-stop, ID/payload sama, tujuh ACK, receipt entity/revision cocok dengan SQL; belum ada purchase otomatis | PASS |
| Pembelian dari Field UID lain | `owner/PhysicalOwnerPilotTest.purchaseFromAcceptedWeighingThroughRealCompose`: unduh snapshot lengkap, kelompokkan dua kemasan efektif, harga final, review/konfirmasi eksplisit | PASS |
| Pembelian response-loss | `recoverOriginalPurchaseAfterRestartAndReplay`: receipt final asli, revision/hash/intent tetap, satu commercial version Rp1.004; SQL satu PURCHASE_BASE dan PURCHASE_IN | PASS |
| Supplier Finance | `financeIntentThroughRealComposeWhileOffline`, `committedPaymentWithResponseLostRemainsUnacknowledged`, `recoverOriginalFinanceOperationAfterRestart`, `advanceAndApplicationThroughRealCompose`: intent atomik, saldo cache tidak optimistis, receipt diterima, payment/advance/application terpisah | PASS |
| Tenant | `foreignTenantRejectedByRealApi`: write lintas business 403, error tersanitasi, intent lokal tidak berubah; foreign purchase/final sale tetap nol | PASS |
| Customer/draft/review | `sales/PhysicalSalesPilotTest.offlineCustomerAndMultiSegmentDraftThroughCompose`, `synchronizeDraftAndReviewThroughCompose`: dependency CUSTOMER→DRAFT, double tap satu intent, review actor sah, stok tetap 1.003g dan belum ada efek piutang | PASS |
| Final sale dan recovery | `offlineFinalConfirmationThroughCompose`, `committedFinalResponseLostShowsUnknown`, `recoverOriginalFinalAndConcurrentReplay`: UNKNOWN bukan accepted; dua sync instance/receipt requests dan dua POST replay asli, satu final/SALE_OUT/efek SALE | PASS |
| Pembayaran customer | `offlinePartialPaymentThroughCompose`, `committedPaymentResponseLostShowsUnknown`, `recoverOriginalPartialAndRefreshBalance`, `overpaymentRejectedAndFullPaymentThroughCompose`: Rp705 lalu Rp300, refresh server eksplisit; Rp301 terhadap sisa Rp300 ditolak lokal dan HTTP 409 | PASS |
| Stok, Beranda dan report | `integratedOwnerOverviewAndDailyThroughCompose`: enam section AVAILABLE, angka/ref/actor nyata, histori Inventory +1.003/−503g dengan grant read-only; report tanggal server dan Closing Review baca-saja | PASS |
| UI fisik | `largeFontPopupBackAndNavigation`, `offlineDailyNeverClaimsLoadedOrClosed`: popup/Back, IME, scroll, font 160%; offline report tidak menampilkan laporan lama/close | PASS |

Enrollment memakai boundary produksi/Keystore dengan credential runner di memori;
input kode enrollment tidak diklaim diuji lewat klik UI A3. Semua transaksi bisnis
di atas dibuat lewat Compose produksi. Recovery juga memanggil sync/transport
produksi secara eksplisit untuk mengendalikan timing; ini bukan uji jadwal
WorkManager/OEM tanpa intervensi. Delapan guard test tanpa argumen opt-in **SKIP**,
bukan delapan transaksi tambahan yang lulus.

## Rekonsiliasi satu tenant

| Tahap yang diterima server | Gram / Rupiah / jumlah |
| --- | --- |
| Opening | Supplier Rp0; stock 0g; receivable kosong sebelum customer dibuat |
| Timbang | 3 originals, 1 cancellation; 2 efektif = **1.003g**; 7 receipt |
| Pembelian | 1.003g × Rp1.001/kg = **Rp1.004**, half-up sekali per segmen, remainder 3; 6 operasi/receipt; 1 BASE_FINAL |
| Supplier payment | −Rp200 payable |
| Kasbon | +Rp150 advance; aplikasi kasbon −Rp100 payable dan −Rp100 advance |
| Posisi pemasok | Payable **Rp704**, advance tersedia **Rp50**, net **Rp654**, bukan kas; 5 effects termasuk OPENING nol, 5 ledger entries |
| Penjualan 3 segmen | 1g × Rp500/kg → Rp1; 1g × Rp1.500/kg → Rp2; 501g × Rp2.000/kg → Rp1.002; total **503g / Rp1.005** |
| Inventory | OPENING nol tanpa movement; 1 PURCHASE_IN **+1.003g**, 1 SALE_OUT **−503g**; 3 sources, 2 movements; akhir **500g** |
| Piutang | Customer baru Rp0; SALE +Rp1.005, PAYMENT −Rp705 dan −Rp300 → **Rp0**; 3 effects/entries |
| Sales API | 1 CUSTOMER, 1 DRAFT, 1 REVIEW, 1 FINALIZE, 2 PAYMENT = 6 operasi/receipt |
| Seluruh operasi diterima | **22**: timbang 7 + purchase 6 + supplier finance 3 + Sales API 6 |

SQL mencocokkan purchase version dengan supplier effect/inventory source;
sale source dengan SALE_OUT dan customer SALE. Receipt timbang/Sales lokal
dicocokkan dengan result asli server. Terdapat **5 response-loss setelah commit**:
timbang, purchase final, supplier payment, sale final, customer partial payment.
Fingerprint business records identik sebelum/sesudah recovery purchase/Finance/
Sales/payment serta sebelum/sesudah report, offline report dan cleanup revocation.
Timbang juga mempertahankan ID/payload; recovery melanjutkan enam command tersisa
setelah command pertama sudah commit. Tidak membuat operation pengganti.

Daily report `2026-10-30`, `Asia/Makassar`, memakai posting/acceptance server:
7 kejadian timbang; 6 kejadian purchase dengan hanya BASE_FINAL bernilai Rp1.004;
FINAL sale Rp1.005; supplier PAYMENT Rp200, ADVANCE Rp150 dan APPLICATION Rp100
terpisah; dua customer PAYMENT total Rp1.005; dua inventory movement +1.003/−503g.
Needs Attention kosong pada observasi setelah seluruh final diterima.
`observed_at` Beranda diperiksa lebih baru sesudah refresh UI, tanpa bergantung
pada state AVAILABLE sesaat sebelum Room mengubahnya menjadi LAST_KNOWN.
Report tidak mengklaim kas, historical closing balance, atau hari telah ditutup.

## Verifikasi dan bukti lokal

Build melalui managed `gradle-run`, `gradlew.bat`, JDK 17 lokal; dependency,
schema dan kode produksi tidak berubah. Jawaban pertanyaan workflow:

| Pertanyaan | Hasil |
| --- | --- |
| “Do isolated A3 Owner debug/release, instrumentation compilation, JVM and lint pass?” | PASS: assembleDebug, assembleRelease, assembleDebugAndroidTest, 45 JVM/0 failure/0 error, lintDebug 0 issue |
| “Do isolated A3 Field APKs and its updated instrumentation compile?” | PASS: assembleDebug + assembleDebugAndroidTest |
| “Does the corrected test manifest register all preservation audit runners?” | Compile PASS; enam runner terdaftar dan audit fisik PASS |
| “Does the Field test compile with fixed-control selectors and guarded same-session recovery?” | Compile PASS; affected physical weighing stages PASS |
| “Do the A3 online preparation and real inventory-history UI assertions compile?” | Compile PASS; preparation dan inventory/report fisik PASS |
| “Does the owner report test compile with a strictly newer server observed_at assertion?” | Compile PASS; affected report/popup/offline stages PASS |

`go test ./internal/weighing ./internal/purchase ./internal/supplierfinance
./internal/inventory ./internal/sales ./internal/salesapi ./internal/ownerops`
PASS; Sales/Sales API memakai hasil cache Go yang masih valid. Integrasi
PostgreSQL baru di sini adalah transaksi HTTP A3 dan rekonsiliasi disposable,
bukan klaim menjalankan ulang seluruh PostgreSQL domain suite. Tidak ada emulator,
hosted CI atau full regression tambahan. Workflow selesai; hanya log sementara
milik wrapper yang dihapus, ringkasan tersanitasi disimpan.

Bukti di `../.cache/android-a3/` (diabaikan git): `fixture.json`,
`activation-plans.json`, `test-uids.json`, `device.json`, `protected-before/after.json`,
`keystore-before/after.json`, `field-revocation-verified.json`, `gradle-results.json`,
`opt-in-guard.txt`, log masing-masing 27 tahap, `sql-*.json`,
`reconciliation-verification.json`, dan **42 screenshot PNG** di `physical/`.
Screenshot asli yang diperiksa termasuk keyboard timbang, receipt Finance,
`a3-integrated-inventory-negative-sale-out.png`,
`a3-integrated-closing-readonly.png`, dan `a3-daily-offline-large.png`.
Tidak ada bearer, private output provisioning, atau data tenant nyata dalam bukti.

## Percobaan awal dan batas

Tiga kegagalan tahap awal adalah harness: scroll pada input berat fixed;
cache Beranda tidak lagi terikat ke metadata grant terbaru sebelum offline;
assertion AVAILABLE yang sesaat. Diperbaiki dengan selector yang sesuai,
refresh akses/snapshot online sah, dan freshness `observed_at` yang lebih kuat.
Sesi kosong pertama dilanjutkan dengan ID asli; tidak dihapus atau dibuat ulang.
Hanya tahap terdampak diulang; tidak ada invariant domain yang dilonggarkan.

Setup juga memerlukan koreksi manifest multi-runner dan format serialisasi bukti
supplier plan. Fixture setup pertama dicabut/dihentikan sebelum enrollment atau
transaksi UI. Arsip screenshot kosong ditangani dengan direktori evidence kosong
pada UID uji, tanpa membuat gambar/data transaksi. MIUI sempat menolak pemasangan;
pengguna mengizinkan ulang. Seluruh hasil akhir di atas terverifikasi.

Cleanup terverifikasi: FIELD device dicabut lewat CLI resmi (`Revoked 1 device(s).`)
dan SQL; helper/container tmpfs dihentikan; hanya `lame-postgres-1` development
tetap berjalan. Font kembali **0.81**, stay-awake **0**, reverse port 18088 dihapus.
Data dua instalasi A3 tetap ada untuk audit; tidak menghidupkan ulang server,
memperpanjang grant, atau meneruskan operasi itu pada tenant lain.

PASS terbatas pada satu POCO, satu tenant dan kuantitas fixture ini. Offline
diuji sebagai putusnya HTTP fixture, bukan toggle radio/airplane mode seluruh HP.
Tidak mengulang ergonomi luar ruangan A1.5, ketahanan OEM/jadwal background jangka
panjang, real cutover, perangkat lain, atau production deployment. Tidak ada
bank transfer, financial close permanen, lifecycle/SaaS enforcement maupun
perubahan domain/backend/Web Admin/desain/schema. Acceptance terdahulu A1.5,
A2.5, A2.6, A2.7 dan kontrak modul digunakan untuk batas/safety, bukan dihitung
sebagai eksekusi baru A3.
