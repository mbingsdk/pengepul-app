# A2.6 — Weighing-to-Purchase physical acceptance

**PASS dalam batas A2.6**, 29 Oktober 2026 (WITA).
Base aplikasi 5b5731d; parent workspace 3a2c28d mempertahankan commit .gitignore
pengguna. A2.5 tetap PARTIAL untuk cakupan lain, terutama Sales/piutang A2.7.

## Perangkat, isolasi dan fixture

POCO X5 5G fisik, model 22111317PG, Xiaomi/qcom, Android 12/API 31,
1080×2400, density 440 (sekitar 393dp). Alur diuji pada font scale 1.6.
UID baru: id.lame.app.a26.debug; APK instrumentation terpisah:
id.lame.app.a26.debug.test. API debug memakai loopback port 18086,
tanpa memakai ulang port atau credential instalasi lama.

Hash database, WAL dan credential preferences kedua instalasi
id.lame.app.debug dan id.lame.app.a25.debug sebelum/sesudah identik.
Tidak ada uninstall, clear-data, penggantian enrollment, penyalinan database
atau pemindahan Keystore lama. Font dipulihkan ke 0.81, stay-awake ke 0;
reverse port uji dihapus. Data/Keystore aplikasi uji tetap dipertahankan.

PostgreSQL disposable baru menerapkan 23 migrasi. Provisioning memakai
purchase.Provision, supplierfinance.Provision dan inventoryapi.Provision:
satu OWNER, tiga device/grant independen, TTL kurang dari dua jam.
Finance hanya finance.read; Inventory hanya inventory.read. Enrollment
memakai AppContainer produksi yang memverifikasi capabilities dan menyimpan
bearer via Keystore; ini bukan tes klik formulir enrollment.
Token fixture hanya melalui pipe privat dalam memori mengikuti pola integration
fixture, bukan klaim pengujian CLI pengiriman credential via file.

Supplier opening Rp0 dan inventory opening 0 gram diaktifkan melalui internal
DryRun/Activate fixture yang diizinkan sebelum finalisasi pembelian.
Tidak ada Sales grant, aktivasi piutang, cutover development/pilot, atau
penggunaan ulang operasi A2.5. Server/container uji telah dihentikan; hanya
container development yang sebelumnya berjalan tetap berjalan.

## Evidence fisik yang dijalankan

Semua metode berada di
[PhysicalOwnerPilotTest.kt](app/src/androidTest/java/id/lame/app/owner/PhysicalOwnerPilotTest.kt).
Enam tahap terarah masing-masing PASS, bukan klaim satu full device suite.

| Metode | Assertion/bukti |
| --- | --- |
| enrollA26ReadAndPurchaseGrants | Tiga grant OWNER, actor/tenant sama, device berbeda, finance.read dan inventory.read saja, tanpa Sales |
| weighingSourceThroughRealOwnerCompose | Buat sesi dari UI, simpan 500/503/10g, Undo, Review, finalisasi; 3 entri immutable + 1 pembatalan; efektif 1.003g; semua ACK |
| purchaseFromAcceptedWeighingThroughRealCompose | Unduh sumber lengkap yang diterima, buat pembelian eksplisit, kelompokkan kemasan, harga FINAL Rp1.001/kg dengan alasan, review/konfirmasi/finalisasi; respons finalisasi diputus setelah commit |
| recoverOriginalPurchaseAfterRestartAndReplay | Force-stop/restart, dua pemanggilan PurchaseSync.flush, semua ACK, operation ID/payload/hash asli tetap, receipt cocok; replay payload melalui HttpPurchaseTransport mengembalikan receipt identik |
| largeFontPopupBackAndNavigation | Popup panjang scrollable, Tutup terlihat, Back benar-benar menutup, navigasi Stok/Laporan; IME nyata pada tanggal laporan, Muat laporan terlihat, Back menutup IME; laporan online berhasil |
| offlineDailyNeverClaimsLoadedOrClosed | Setelah koneksi API khusus A2.6 diputus dan app dimulai ulang: LAST_KNOWN pada Overview; pesan laporan memerlukan koneksi; tanpa laporan lama, chip berhasil, atau klaim hari ditutup |

Sumber dan pembelian dibuat melalui klik/input Compose pada aplikasi nyata,
Room/outbox produksi, HTTP Go dan PostgreSQL. Flush/replay recovery dipicu
harness melalui sync/transport produksi; bukan klaim seluruh variasi scheduler
WorkManager/OEM diuji. Offline diperoleh dengan menghapus reverse port A2.6,
bukan mengubah airplane mode atau koneksi aplikasi lain.

Dua metode baru juga dijalankan tanpa argumen opt-in: **2 assumption skips**
dan tanpa kegagalan. Ini bukti guard suite biasa, bukan dua tes transaksi tambahan.
A26 memakai allowlist tahap; metode pembayaran/kasbon/susut/Sales ditolak.
Metode resumeExistingWeighingThroughCompose tidak diperlukan dan tidak dijalankan.

## Rekonsiliasi server dan receipt

| Fakta | Hasil PostgreSQL setelah respons hilang, recovery/replay, dan pemeriksaan akhir |
| --- | --- |
| Timbang | 1 sesi FINALIZED revisi 7; 3 entri; 1 koreksi; 7 receipt |
| Sebelum operasi pembelian eksplisit | 0 pembelian/operasi pembelian; tidak ada posting otomatis |
| Snapshot sumber | ACTIVE: 2 kemasan/1.003g; CANCELED: 1 kemasan/10g |
| Segmen final | 2 kemasan, 1.003g, Rp1.001/kg, remainder 3, subtotal/grand total Rp1.004 |
| Operasi komersial | 6 operasi, 6 receipt, 6 audit command masing-masing sekali; purchase.finalize sekali |
| Versi komersial | 1 BASE_FINAL, delta Rp0, review hash tersimpan |
| Supplier ledger | 1 OPENING effect nol + 1 PURCHASE_BASE effect; hanya 1 PAYABLE line +Rp1.004; kasbon Rp0; posisi bersih Rp1.004 |
| Inventory | 1 OPENING source nol + 1 PURCHASE_IN source; hanya 1 movement +1.003g pada commodity/grade sumber asli |
| Di luar cakupan | 0 operasi pembayaran/kasbon, 0 sortir/susut, 0 cutover piutang, 0 excluded versions |

Perhitungan: (500 + 503) × 1.001 = 1.004.003; half-up sekali per segmen
→ Rp1.004, remainder 3. Kemasan 10g tetap dalam histori tetapi tidak menjadi
keanggotaan versi final atau stok. Zero opening tidak membuat ledger line/
movement nol.

Fault injector mengamati **satu respons hilang** setelah handler produksi
menyelesaikan commit. Saat itu Room masih belum ACK dan belum memiliki receipt.
Setelah restart/retry/replay: operation ID, commercial version ID, revision 6,
accepted_at, dan Rp1.004 cocok dengan receipt PostgreSQL. Snapshot SQL setelah
respons hilang, setelah recovery, dan akhir identik: tidak ada efek ganda.
Assertion rekonsiliasi lokal: reconciliation-verification.json PASS.

## Build, regresi dan screenshot

gradle-run dengan entrypoint gradlew.bat:
assembleDebug, assembleRelease, assembleDebugAndroidTest, testDebugUnitTest,
lintDebug **PASS**. JVM **45 tes, 0 failure/error/skip**; lint akhir **0 temuan**.
Build debug/release/JVM dipakai ulang dari preflight A2.6 karena kode produksi
tidak berubah. Perubahan harness berikutnya diverifikasi hanya lewat kompilasi
test APK/lint dan tahap fisik terdampak.

Pertanyaan wrapper berikut semuanya exit 0:

- “A26 isolated debug release test APK JVM and lint pass without a device?”
- “A26 physical purchase loss recovery harness compiles and passes lint?”
- “A26 large font keyboard Back assertions compile and pass lint?”
- “A26 opt-in-only guards and keyboard harness compile and pass lint?”

Semua workflow sudah di-finish; hanya log milik wrapper dibersihkan.
Ini build konfigurasi UID uji, bukan penerbitan release produk.
Regresi Finance/Inventory terdahulu tidak diulang; tidak ada emulator atau hosted CI.

Ada **11 PNG fisik nyata** di .cache/android-a26/physical/a2-evidence/.
Undo/finalisasi timbang, pembelian diterima server, popup panjang, keyboard
tanggal dengan aksi terlihat, serta error offline diperiksa langsung.
Ini visual pada satu POCO/font 160%, bukan bukti semua resolusi/OEM atau
penilaian ergonomi luar ruangan baru.

Artefak tersanitasi lainnya: local-verification.json, preflight-verification.json,
harness-build.json, keyboard-build.json, device.json, protected-before.json,
protected-after.json, log per metode, physical/a26-evidence/,
sql-after-weighing.json, sql-after-response-loss.json, sql-after-recovery.json,
sql-final.json, proxy-after-loss.json dan reconciliation-verification.json.
Tidak ada bearer atau data bisnis pilot dalam artefak.

## Percobaan awal dan batas

MIUI sempat menolak pemasangan streaming dengan INSTALL_FAILED_USER_RESTRICTED.
Fixture pertama dihentikan tanpa transaksi; tokennya tidak dipakai ulang.
Setelah izin USB dikonfirmasi, APK aplikasi terpasang dan APK pengujian berhasil
melalui install --no-streaming. Pengaturan keamanan tidak dinonaktifkan.
Tidak ada kegagalan transaksi fisik pada enam tahap A2.6.

Tidak ditemukan defect produksi baru: perubahan hanya harness Android dan
laporan ini. Backend, Web Admin, desain lokal, .gitignore, schema dan aturan
bisnis tetap utuh. Receipt bukan saldo terkini; ledger/posisi diperiksa terpisah.

PASS menutup gap timbang–pembelian, popup/Back dan laporan offline A2.5.
Tidak menyatakan production readiness, pengujian ADMIN, recovery perangkat hilang,
atau semua gangguan jaringan/OEM. **Sales/piutang tetap A2.7**, membutuhkan
grant, cutover dan otorisasi terpisah.
