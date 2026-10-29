# A2.5 — Physical Owner acceptance

**PARTIAL — 29 Oktober 2026, WITA.** Base `0f50a7d`.
Finance, kasbon, susut, dan receipt recovery terbukti pada HP fisik melalui
Compose/repository produksi → Go HTTP → PostgreSQL disposable. Finalisasi
timbang/pembelian serta penjualan/piutang belum lulus acceptance fisik.

## Perangkat dan perlindungan data

- POCO X5 5G / `22111317PG`, Android 12/API 31, 1080×2400, density 440.
  Font awal 0,81; form Finance, susut dan popup diperiksa pada font 160%.
- APK uji memakai UID terpisah, `id.lame.app.a25.debug`, label **Lame A25 Uji**.
  Instalasi asli `id.lame.app.debug` tidak diperbarui, dihapus, atau di-enroll ulang.
- Audit awal/akhir asli PASS: SHA-256 database, WAL dan berkas credential identik;
  workspace, tabel dan metadata grant juga identik. Tetap 2 sesi, 24 entry,
  1 koreksi, 54 outbox dan 23 katalog. Kunci timbang dapat didekripsi;
  alias Purchase/Finance/Inventory/Sales dan grant Owner asli tetap tidak ada.
- Font kembali 0,81, stay-awake kembali 0, reverse uji dilepas. Tidak ada
  penghapusan Room, penggantian credential lama, atau cutover development/pilot.

## Fixture dan otorisasi

PostgreSQL 17 memakai container baru dan tmpfs; seluruh 23 migrasi diterapkan
dengan transaksi. Percobaan pertama harness gagal karena `LOCK TABLE` dijalankan
tanpa transaksi; container itu dibuang dan migrasi lengkap berhasil pada fixture baru.
Database development tidak dipakai.

Empat grant OWNER independen dibuat melalui fungsi `Provision` produksi di
`purchase`, `supplierfinance`, `inventoryapi`, dan `salesapi`. Identitas usaha/aktor
sama, device grant berbeda, scope diverifikasi melalui capabilities dan bearer
disimpan pada alias Keystore masing-masing. Delivery bearer berlangsung di memori
seperti fixture integrasi existing; tidak ada INSERT grant lewat SQL atau bearer
di artefak. Ini tidak memverifikasi CLI provisioning produksi dengan private file.

Penulisan fixture diizinkan eksplisit oleh pengguna. Finance dan Inventory memakai
`DryRun`/`Activate` internal dengan opening yang disetujui untuk tenant disposable
saja. Piutang tetap INACTIVE: tidak dipaksa melalui SQL aktivasi fixture.
Grant berlaku kurang dari dua jam, sampai **16:53:52 +08:00**. Setelah jeda sesi,
layanan fixture telah berhenti dan grant kedaluwarsa; tidak diperpanjang atau diganti.

Server ephemeral meregistrasikan handler Go produksi dengan pool PostgreSQL nyata;
bukan staging publik. Credential instalasi lama tidak diarahkan menjadi akses fixture.

## Bukti yang dijalankan

Nama di bawah merujuk ke `PhysicalOwnerPilotTest`, dijalankan per metode,
**bukan seluruh class sekaligus**. Semua metode memerlukan opt-in fisik dan
operasi/enrollment dibatasi ke UID uji terpisah serta ID fixture.

| Pemeriksaan | Hasil dan batas bukti |
| --- | --- |
| `auditExistingInstallationWithoutChangingEnrollment` | PASS awal dan akhir; database/WAL/credential serta metadata lama identik |
| `enrollIndependentDisposableOwnerGrants` | PASS, capabilities HTTP nyata, 4 grant OWNER dan 4 device independen, TTL ≤2 jam |
| `realOwnerReadNavigation` | PASS, 6 section server dan observed_at; cache awal UNKNOWN pada repository, kemudian UI Beranda, Transaksi, Finance/detail pemasok, Stok/katalog, Penjualan INACTIVE dan Daily/Closing Review |
| `financeIntentThroughRealComposeWhileOffline` | PASS, pembayaran Rp200 dikonfirmasi melalui UI; double tap tetap 1 intent, tanpa receipt atau perubahan saldo cache Rp1.000 |
| `committedPaymentWithResponseLostRemainsUnacknowledged` | PASS, respons diputus setelah commit; cache tetap Rp1.000, receipt lokal belum ada |
| `recoverOriginalFinanceOperationAfterRestart` | PASS, force-stop/restart, ID operasi/sumber asli dan receipt cocok, utang di-refresh menjadi Rp800 |
| `advanceAndApplicationThroughRealCompose` | PASS, kasbon Rp150 lalu aplikasi Rp100; font 160%, keyboard dan review nyata |
| `shrinkageThroughRealCompose` | PASS, susut 123 gram, receipt Room cocok dengan operasi server |
| `foreignTenantRejectedByRealApi` | PASS, payload tenant asing mendapat HTTP 403 tanpa identitas transaksi bocor; intent asli tidak berubah |
| `expiredOwnerGrantsHideCachedFinancialData` | PASS dengan waktu aktual setelah expiry; 0 identitas Owner eligible, cache finansial tersembunyi dan launcher menampilkan Field, tanpa tab Saldo. Expiry server tidak diuji ulang karena layanan telah berhenti |
| `OwnerPersistenceTest` | PASS, 6 tes Room fisik terisolasi termasuk migrasi 7→8, preservasi lama, snapshot, scope, race grant, expiry/revocation, actor/tenant dan regresi rute baru |
| JVM | PASS, 45 tes, 0 failure/error/skip; termasuk regresi pagination baru |
| Build/lint | PASS, debug dan release standar, test APK terisolasi dan lint; tidak ada pelonggaran aturan lint |

Gangguan offline disimulasikan dengan melepas `adb reverse`, bukan airplane mode.
Respons POST dihilangkan setelah handler produksi menyelesaikan commit.
Konfirmasi UI menyimpan intent melalui repository produksi; pengiriman/pemulihan
receipt memakai `FinanceSync.flush`/`InventorySync.flush` nyata. Dua pemanggilan
sync bersamaan diuji saat recovery. Ini bukan bukti dua proses worker WorkManager
atau seluruh jadwal retry/backoff otomatis. Tidak ada transfer uang/bank nyata.

## Rekonsiliasi PostgreSQL

Snapshot akhir diambil dalam transaksi repeatable-read read-only:

| Sumber | Hasil eksak |
| --- | --- |
| Utang pemasok | Rp1.000 opening − Rp200 pembayaran − Rp100 aplikasi kasbon = **Rp700** |
| Kasbon tersedia | Rp150 − Rp100 = **Rp50** |
| Posisi bersih | Rp700 − Rp50 = **Rp650**, bukan saldo kas |
| Finance | 3 operasi, 3 source, 3 receipt; 4 financial effects termasuk opening, 5 baris ledger |
| Stok | 10.000 gram opening − 123 gram susut = **9.877 gram** |
| Inventory | 2 source/movement, 1 operasi susut, 1 receipt |
| Timbang | 1 sesi IN_PROGRESS revisi 4, 3 entry, 0 koreksi, 4 receipt server |
| Pembelian | 0 operasi/final/receipt; tidak ada efek pembelian yang diklaim |
| Piutang | Cutover tidak ada: **INACTIVE**, bukan saldo nol |
| Tenant asing | 0 operasi Finance dan 0 movement Inventory |

Saat respons pembayaran hilang, SQL sudah menunjukkan satu operasi dan utang
Rp800. Setelah restart/retry tetap satu operasi pembayaran. Operation/source ID
sebelum dan sesudah recovery sama; kemudian kasbon/aplikasinya menambah dua operasi
terpisah yang memang dikonfirmasi secara eksplisit.

## Defect yang diperbaiki

Refresh capabilities mengubah binding cache Overview. Sebelumnya `OwnerApp`
memakai validitas Overview itu untuk mempertahankan rute, sehingga refresh di
Finance dapat melepaskan modul yang izinnya masih sah. Rute yang sudah dibuka kini
memakai eligibility grant modul saat ini, terikat actor/tenant, scope, expiry dan
revocation. Navigasi baru tetap membutuhkan snapshot/referensi yang tervalidasi;
repository modul dan otorisasi server tetap berlaku.

Regresi `openModuleSurvivesMetadataRefreshButNotScopeLossRevocationExpiryOrIdentityChange`
PASS secara terarah lalu dalam run 6 tes Room. Penggantian actor/tenant,
write-only scope, revocation dan expiry tetap menutup rute. Schema, outbox,
receipt, aritmetika dan aturan transaksi tidak berubah.

Audit juga menemukan pembaca katalog Finance masih memakai ukuran halaman 100,
sedangkan `ListWeighingCatalog` Go mengembalikan sampai 200 baris. Tes JVM
`FinanceCatalogTest.supplierAfterAFullServerCatalogPageIsNotDropped` terlebih
dahulu gagal: pemasok setelah 200 komoditas hilang. Batas diselaraskan ke 200;
tes memeriksa hasil pemasok dan cursor halaman kedua. Perbaikan reader ini diuji
JVM, bukan diulang pada HP setelah grant kedaluwarsa. Scope/penulisan tidak berubah.

## Gap dan percobaan yang tidak dihitung PASS

- `weighingSourceThroughRealOwnerCompose` berhasil membuat tiga kemasan pada sesi
  yang sama, lalu timeout menunggu koreksi Undo pada font besar. SQL membuktikan
  koreksi belum tercatat. Harness diperbaiki untuk menutup IME dan memastikan
  Undo terlihat; upaya melanjutkan sesi asli setelah jeda tertahan grant expiry.
  Undo/finalisasi sumber dan `purchaseFromAcceptedWeighingThroughRealCompose`
  **belum PASS**. Sesi/operation pengganti tidak dibuat.
- Penjualan final, pembayaran/piutang pelanggan dan keterkaitannya ke stok belum
  diuji fisik; cutover piutang dipertahankan nonaktif.
- `largeFontPopupBackAndNavigation` menunjukkan popup font besar yang dapat
  digulir dengan tombol Tutup terlihat, tetapi assertion Back awal mendahului
  pengiriman event asinkron. Harness sudah menunggu event; rerun penuh sesudah
  perubahan itu belum dilakukan. `offlineDailyNeverClaimsLoadedOrClosed` belum
  dijalankan. Back lintas modul pada run baca berhasil; bukan bukti semua popup.
- Percobaan awal baca terkena pergantian metadata grant saat startup, tap pemasok
  mendahului selesainya refresh, dan elemen LazyColumn font besar belum terkomposisi.
  Penantian/scroll/refresh UI eksplisit diperbaiki tanpa menghapus assertion akses.
  Compile harness sempat gagal pada assertion Compose yang tidak tersedia; sudah
  diperbaiki dan kompilasi/lint akhir PASS. Tidak ada klaim satu full run semuanya PASS.
- OWNER diuji; ADMIN dan OEM/perangkat fisik lain tidak diulang. Bukti A1/A2 dan
  acceptance domain sebelumnya tetap bukti terdahulu, bukan run fisik A2.5 baru.

## Artefak dan reproduksi terbatas

Artefak tersanitasi berada di `.cache/android-a25/`: log per tahap, 20 PNG nyata,
`original-*.json`, `reconciliation-after-loss.json`,
`reconciliation-after-recovery.json`, `sql-reconciliation.json`, serta PNG di
`physical/a2-evidence/`. Sampel Beranda, input kasbon/keyboard 160%, popup dan form
susut diperiksa langsung. Nama lama screenshot `*-accepted.png` merekam state UI
pending sebelum reload ViewModel; bukti accepted adalah receipt Room dan SQL,
bukan nama file atau frame itu. Screenshot diagnostik tidak dihitung visual PASS.

Gunakan fixture/UID disposable baru, provisioning resmi dan persetujuan cutover
fixture sebelum menjalankan tahap tulis. Jangan menjalankan harness emulator lama
yang menghapus credential preferences pada instalasi pilot. Test baru memakai
argumen runner di memori; jangan memasukkan bearer ke file input/log/screenshot.

Build standar melalui skill wrapper `gradle-run` dengan entrypoint `gradlew.bat`:
`:app:assembleDebug :app:assembleRelease :app:testDebugUnitTest :app:lintDebug`.
Test APK fisik memakai konfigurasi UID terpisah dan debug loopback; konfigurasi
produk tidak diubah. Rincian pertanyaan/exit wrapper tersanitasi disimpan dalam
`.cache/android-a25/gradle-results.json`. Pertanyaan aggregate
**“Final A25 standard debug release JVM and lint pass after the owner route fix?”**
dan **“A25 expiry harness waits for native activity and passes lint?”**: PASS.
Sesudah perbaikan pagination, **“Final A25 pagination fix debug release all 45 JVM
tests and lint pass?”**: PASS, lint 0 error/warning/fatal; red/green tersimpan pada
`catalog-gradle-results.json` dan `catalog-before.xml`.
Full regression emulator/backend tidak diulang; hosted CI tidak dijalankan.

Container PostgreSQL uji sudah dihentikan setelah rekonsiliasi; container
development tetap berjalan. Aplikasi uji ditutup tanpa menghapus datanya.
Log mentah workflow utama dibersihkan oleh wrapper setelah ringkasan diekspor.

Keputusan tetap **PARTIAL**, bukan kesiapan produksi atau persetujuan pilot penuh.
