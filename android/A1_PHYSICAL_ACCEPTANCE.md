# Android A1.5 — Physical Device Pilot Validation

**PASS dalam batas pilot**, 29 Oktober 2026 (Asia/Makassar).
Base aplikasi 5eef903; laporan awal BLOCKED pada b27c2e4 digantikan hasil ini.
HP fisik terhubung dan pengguna menyetujui usaha disposable baru serta
mengonfirmasi ergonomi langsung. Ini bukan sertifikasi production-ready.

## Perangkat dan APK

| Fakta | Hasil |
| --- | --- |
| Perangkat USB fisik | Xiaomi POCO X5 5G, model Android 22111317PG |
| Android | 12, API 31; ro.kernel.qemu kosong; bukan emulator |
| Layar / density | 1080 × 2400 px / 440 dpi; tidak diubah |
| Font | Awal 0,81; diuji 1,60; dipulihkan ke 0,81 |
| Airplane mode / keep-awake USB | Awal 0 / 0; sementara digunakan; dipulihkan ke 0 / 0 |
| Aplikasi | id.lame.app.debug, versi 0.0.1, target SDK 36 |
| Instalasi | adb -d install -r, tanpa uninstall atau pm clear |
| APK debug | 16.389.593 byte; SHA-256 eed681bbea10273b6b4bd851395c74ca461a931a7d9430e8266058f4059f8ae5 |

Tidak ada paket id.lame.app terdaftar pada pemeriksaan sebelum instalasi.
Saat pemeriksaan UI lanjutan ditemukan catatan di usaha disposable yang sama;
workspace diverifikasi sebelum test menambah data. Tiga kemasan yang sudah ada
dipertahankan dan dibandingkan dengan snapshot Room sebelum pengujian.
Tidak ada penggantian enrollment, penghapusan data aplikasi, atau tenant produksi.

## Perbaikan untuk HP

Debug sebelumnya mengunci API ke alamat emulator 10.0.2.2. Ditambahkan properti
build -PandroidApiHost=127.0.0.1 untuk koneksi USB melalui
adb reverse tcp:8080 tcp:<port-API-lokal>. Allowlist hanya 10.0.2.2, 127.0.0.1,
dan localhost, mengikuti network-security debug yang sudah ada.
Default emulator dan konfigurasi release tetap sama. Tidak ada perubahan
endpoint, aturan domain, schema server, atau dependensi produksi.

API Go yang ada dijalankan tanpa modifikasi pada loopback dengan PostgreSQL 17
disposable terpisah; 23 migration up diterapkan. Usaha uji menggunakan FIELD_WORKER,
tanpa grant finansial atau cutover. Credential hanya berada di memori harness dan
Keystore HP; tidak ditulis ke bukti, log, screenshot atau git.

## Acceptance dan assertion

PhysicalFieldPilotTest memakai UI MainActivity/Compose nyata, ViewModel, Room,
outbox, WorkManager dan transport HTTP yang sama dengan aplikasi. Tidak ada
seed Room atau fixture a1.disposable=true di HP. Opt-in physical.allowed dan UUID
usaha uji wajib cocok dengan workspace; enrollment berbeda ditolak.

| Pemeriksaan | Bukti / hasil |
| --- | --- |
| Workspace berizin | enrollThroughAuthorizedUI: PASS pada workspace disposable yang sudah terhubung; tidak mengganti enrollment |
| Alur petugas | offlineJourney: PASS (68,413 s), Beranda → pemasok → setup → timbang → Undo → grade berikutnya → Review → Finalisasi → Riwayat |
| Berat dan identitas | 21 original, satu koreksi Undo, 20 efektif; supplier tetap; 20 original pertama tetap grade semula, terakhir grade baru |
| Exact quantity | Efektif bruto 203.456 g − tara 40.000 g = bersih 163.456 g; original termasuk kemasan dibatalkan tetap 213.456 g / 42.000 g |
| Offline / double tap | Airplane mode aktif; 25 operasi sesi PENDING; double tap kemasan pertama menghasilkan satu original |
| Keyboard / sheet / Back | Keyboard HP nyata; Simpan diperiksa di atas IME; 12 grade digulir, sheet ditutup dengan Back lalu dipilih ulang; alur pada font 160% |
| Force-stop / reopen | restartPreservesRoomAndOutbox: PASS (4,434 s) setelah am force-stop; original, koreksi, total, final state dan PENDING bertahan |
| Online / response loss | recoverOnlineReceipts: PASS (69,109 s); satu respons POST diterima PostgreSQL lalu diputus proxy; WorkManager pulih dan seluruh outbox ACKNOWLEDGED |
| Replay eksplisit | replayExactSessionReceipts: PASS (12,863 s), mengirim ulang 25 payload sesi dengan operation/entity ID sama; receipt identity/revision dan Room tetap sama |
| Tanpa efek finansial/stok | PostgreSQL purchases = 0 dan inventory_movements = 0; tidak ada cutover |

Sebelum replay eksplisit terdapat 54 operasi unik dari 55 POST, termasuk retry
respons hilang: 14 operasi catatan awal dan 40 operasi baru (15 katalog + 25 sesi).
PostgreSQL menyimpan 24 original (3 awal + 21 baru), satu koreksi dan 54 receipt.
Effective total usaha 23 kemasan / 336.456 g mencakup catatan awal; total sesi
acceptance sendiri tetap 20 / 163.456 g.
Snapshot SQL sebelum/sesudah 25 replay identik: jumlah serta digest baris original,
koreksi dan receipt tidak berubah. Tidak ada transaksi tambahan akibat replay.

## Manual, screenshot dan evidence

Pengguna melaporkan setelah mencoba langsung: nyaman dengan satu tangan, angka
terbaca di luar ruangan, tombol mudah dijangkau, dan Simpan tidak tertutup keyboard.
Ini bukti manual pengguna, bukan pengukuran lux/brightness atau inferensi screenshot.
Screenshot HP diperiksa langsung untuk angka, IME, sheet panjang, review dan status
sinkronisasi, termasuk font 160%.

Bukti lokal di .cache/android-a1-physical/ (relatif root, tidak masuk git):

- device.json, restore-settings.json, manual.json dan native-results.json;
- room-result.json, server-reconciliation.json, sql-before-replay.json,
  sql-after-replay.json dan receipt-replay.json;
- a15-evidence/: screenshot nyata Beranda, pemasok, setup, sheet, keyboard, Undo,
  20 kemasan efektif, review, riwayat offline, restart dan ACK online.

## Build, percobaan awal dan batas

Wrapper gradle-run menjawab PASS untuk "Physical debug APK and checks?"
(assembleDebug, assembleDebugAndroidTest, 44 testDebugUnitTest, lintDebug),
"Physical pilot instrumentation?" (assembleDebugAndroidTest), dan
"Default debug APK preserved?" (assembleDebug tanpa override host).
Lima metode perangkat lulus dalam run terarah terpisah; tidak ada klaim satu
full device suite baru. [A1_VERIFICATION.md](A1_VERIFICATION.md) tetap evidence
lama dan tidak dihitung sebagai pengujian fisik baru.

Percobaan awal harness gagal karena import Espresso tidak tersedia, akses
ViewModel sebelum composition siap, serta startup/relaunch ActivityScenario saat
HP terkunci/AOD. Harness memakai UiAutomation yang sudah tersedia, menunggu layar
siap, dan memulai launcher Activity biasa dengan createEmptyComposeRule.
MIUI menolak input ADB lintas aplikasi (INJECT_EVENTS); interaksi Compose dilakukan
di aplikasi sendiri. Tidak ada izin produksi baru atau pelemahan assertion.

Server/database disposable dihentikan setelah bukti tersimpan; Room/Keystore HP
dipertahankan. Build loopback memerlukan USB reverse dan API lokal untuk sync
berikutnya. Ini validasi satu HP/IME dan real HTTP lokal melalui USB, bukan uji
deployment staging/TLS, semua OEM, atau ketahanan lapangan jangka panjang.
Kode backend, admin-web, folder desain dan .gitignore tidak diubah.
Hosted CI tidak dijalankan.
