# Android A2 — Owner/Admin Lame v2

**Status: PASS dalam batas verifikasi UI/pilot di bawah.**

Base: `2968d24`. Referensi visual lokal: `Lame Design v2/src/Owner.tsx`,
`src/ui.tsx`, `src/index.css`, `LAME_NEUMORPHIC_UX.md`,
[DESIGN.md](../docs/DESIGN.md), dan komponen Compose A1. Folder referensi tidak diubah.

## Implementasi

- Beranda Pemilik memakai navigasi Beranda/Transaksi/Saldo/Stok/Laporan,
  ringkasan sesuai sumber asli, filter singkat dan popup filter rinci.
  Pada font >130%, navigasi dapat digeser agar label tetap utuh. Timbang A1
  mempertahankan navigasi tiga bagiannya dan akses kembali ke Pemilik.
- Raised surfaces dibatasi pada ringkasan saldo/stok; transaksi memakai baris
  terstruktur. Utang, kasbon, posisi bersih pemasok dan piutang pelanggan tetap
  terpisah. Nominal bertanda minus dipertahankan tanpa pemotongan nilai.
- `LameActionRow`, `LameValue`, `LameSectionHeading`, `LameModuleBar` dan
  `LameInfoDialog` memakai token/ikon/logo A1. Dialog memiliki body scrollable,
  inset sistem/IME dan tombol Tutup yang tetap terjangkau. Form dan review
  memakai alur lama; tidak ada tahapan transaksi baru.
- Daftar/detail Pembelian, pemasok, stok, Penjualan/Piutang dan Laporan memakai
  hierarki angka/status yang konsisten. Label kg ganda di laporan diperbaiki;
  formatter gram dan perhitungannya tidak berubah.
- `OwnerViewModel.canOpen`, pengikatan usaha/aktor, grant modul independen,
  repository, Room schema 8, outbox, receipt, sinkronisasi dan API tetap berlaku.
  Tidak ada agregat kas, saldo optimistis, angka simulasi di aplikasi, grant baru,
  cutover atau SaaS enforcement. UNKNOWN/akses tidak tersedia tidak menjadi nol.

## Verifikasi lokal — 29 Oktober 2026

| Pemeriksaan | Bukti / hasil |
| --- | --- |
| Debug/release/test APK dan lint | PASS; `assembleDebug`, `assembleRelease`, `assembleDebugAndroidTest`, `lintDebug`, tanpa mengubah aturan lint |
| JVM | PASS, 44 tes; 0 failure/error/skip |
| Regresi instrumentation lintas modul | PASS, satu run 53 tes pada AVD API 35 |
| Owner setelah penyederhanaan filter | PASS, dua tes terarah; assertion akses, ID asli, offline, revocation dan tanpa fallback nol dipertahankan |
| Screenshot final / navigasi font besar | PASS, 7 tes per konfigurasi: 360/393/420dp font normal dan 360dp font 160%; 92 PNG asli |
| Pemeriksaan visual POCO | PASS, 1 tes opt-in akses/popup; 2 screenshot 1080x2400 diperiksa langsung; database dan WAL identik |
| Regresi setelah navigasi font besar | PASS, 6 tes Owner/Timbang terarah; tanpa mengulang run 53 tes |

Run 53 tes mencakup `OwnerUiTest`, `OwnerPersistenceTest`, `DailyUiTest`,
`DailyRepositoryTest`, `PurchaseScreenTest`, `PurchaseWorkspaceTest`,
`FinanceUiTest`, `FinancePersistenceTest`, `InventoryUiTest`,
`InventoryPersistenceTest`, `SalesUiTest`, dan `SalesPersistenceTest`.
Termasuk migrasi/preservasi lama, partial payment, kasbon, sortir/susut, scope
write-only, stale cache, inactive cutover, konflik, double tap, restart,
concurrent workers dan response-loss/receipt recovery. Regresi lengkap ini
tidak diulang untuk penyempurnaan navigasi/filter berikutnya. Enam tes terakhir
adalah dua `OwnerUiTest` dan empat `WeighingPersistenceTest` (Room/restart,
migrasi lama, idempotency/concurrency dan konflik).

`OwnerRedesignTest` menggunakan composable produksi, ViewModel/repository dan
Room terpisah dengan controlled transport/fixture yang sudah ada. Kasusnya:
navigasi/referensi asli, signed credit, akses ditolak, pembayaran sebagian,
keyboard, status pending tanpa perubahan saldo, stok/detail/review susut,
piutang terpisah dan laporan online-only. Popup panjang diuji dengan body uji.
Fixture transaksi hanya dijalankan pada emulator. Ini **bukan** pengujian
Compose-click ke Go/PostgreSQL; acceptance domain sebelumnya tetap bukti terpisah.

Gradle memakai skill wrapper `gradle-run`, entrypoint `gradlew.bat`, JDK 17 dan
SDK yang sudah terpasang. Pertanyaan dan hasil bounded:

- `Owner Compose compiles?`: PASS setelah penulisan entrypoint Windows diperbaiki.
- `A2 debug release JVM lint and test APK pass?`: awalnya FAIL karena import
  `Text` pada tes baru belum ada; diperbaiki tanpa mengurangi assertion.
- `A2 final builds JVM lint and instrumentation compile pass?`: PASS pada
  workflow pemulihan. Satu run lama kehilangan owner/hasil terminal setelah
  sesi hilang; statusnya UNKNOWN, tidak dihitung PASS atau dibersihkan.
- `Latest visual fixtures and numeric hierarchy compile?`: PASS.
- `Screenshot frame synchronization compiles?`: PASS. Screenshot pertama yang
  kosong tidak dianggap bukti visual; capture menunggu frame, memastikan jendela aplikasi memiliki fokus dan menolak
  gambar kosong. Satu pengambilan ulang tertutup ANR launcher Quickstep AVD;
  launcher disposable dipulihkan dan bukti final diambil ulang. Tidak ada
  penonaktifan dialog crash atau assertion aplikasi.
- `Physical debug host preserved?`: PASS, `-PandroidApiHost=127.0.0.1` seperti A1.5;
  default emulator dan konfigurasi release tidak diubah.

Reproduksi build melalui wrapper: `gradlew.bat :app:assembleDebug
:app:assembleRelease :app:testDebugUnitTest :app:lintDebug
:app:assembleDebugAndroidTest`. Gunakan toolchain dari
[DEVELOPMENT.md](../docs/DEVELOPMENT.md). Screenshot: runner
`id.lame.app.debug.test/androidx.test.runner.AndroidJUnitRunner`, argumen
`class=id.lame.app.owner.OwnerRedesignTest` dan `a2.capture=true`, melalui ADB
yang menunjuk **AVD disposable secara eksplisit**. Dua screenshot review/harga
menggunakan kasus `PurchaseScreenTest` yang sudah ada.

## Artefak dan batas

Artefak lokal di `.cache/android-a2/` tidak masuk git. Screenshot emulator
memakai density 480 dan lebar 1080/1179/1260 px = 360/393/420dp; font normal
serta 360dp/font 160%. Header PNG dan jumlah file diperiksa. Sampel Beranda,
Transaksi, Saldo/detail, Stok/detail, keyboard, popup panjang, review Pembelian,
akses ditolak dan laporan offline diperiksa langsung terhadap referensi lokal.
Konten panjang harus digulir, bukan dipaksa muat sekaligus. Navigasi font besar
menggulir horizontal dengan label satu baris; semua tab diuji dapat dijangkau.

Lokasi: `.cache/android-a2/{360,393,420,360-large}/a2-evidence/`.
Log hasil dan `screenshot-manifest.json` berada di direktori induknya.
Tidak ada klaim screenshot baseline otomatis atau pixel-diff terhadap React.

Pemeriksaan POCO hanya presentasi akses/popup tanpa fixture, enrollment atau
operasi bisnis. Percobaan awal test Activity tertahan pada MIUI; harness diganti
ke launcher normal seperti A1.5. Setelah foreground dikonfirmasi, capture masih
menolak frame sebagai kosong. Sampling piksel yang lebih rapat untuk font kecil
serta penantian layar awal sebelum penggantian presentasi mengatasi kegagalan
harness. Fokus jendela, penolakan frame kosong dan assertion akses tetap berlaku.
Tidak ada kode produksi atau invariant transaksi yang dilonggarkan.

Run terakhir `PhysicalOwnerVisualTest#physicalReadOnlyOwnerAccessPresentation`
PASS. Dua PNG di `.cache/android-a2/physical/physical-owner-denied.png` dan
`physical-popup.png` memperlihatkan logo, navigasi, akses tidak tersedia dan
popup dengan tombol Tutup yang terjangkau. Keduanya diperiksa secara visual.
Percobaan sebelumnya tidak dihitung sebagai PASS; hasil akhirnya menggantikan
status BLOCKED sementara. Pemeriksaan ini memakai state presentasi tanpa data
keuangan pada MainActivity native, bukan alur transaksi dengan grant Owner nyata.

POCO X5 5G / 22111317PG, Android 12/API 31, 1080x2400, density 440, font 0.81.
APK diperbarui dengan `install -r`, tanpa uninstall/clear. SHA-256 database
`lame.db` **dan WAL** sebelum/sesudah identik; reverse kosong dan font tidak berubah.
Bukti read-only/sanitasi: `.cache/android-a2/physical/{before,result}.json`.
Tidak ada fixture `a1.disposable=true`, grant baru, penggantian usaha atau aksi
transaksi di HP. `PhysicalOwnerVisualTest` adalah opt-in presentasi tanpa data
keuangan, bukan validasi grant/saldo nyata.

Tidak mengklaim transaksi Owner dengan grant
fisik, sinkronisasi API baru, keterbacaan luar ruangan A2, atau semua OEM.
Backend, admin-web, desain lokal, konfigurasi lint dan `.gitignore` pengguna
tidak diubah. Commit memakai `[skip ci]` agar push tidak memicu workflow hosted;
tidak ada trigger manual atau polling CI. Workflow Gradle sukses ditutup hanya
dengan pembersihan log miliknya; run lama UNKNOWN tetap utuh. Ini validasi UI dalam batas pilot,
bukan sertifikasi produksi.
