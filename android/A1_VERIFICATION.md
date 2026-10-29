# Android A1 — Lame v2 dan alur timbang petugas

Implementasi native Compose berdasarkan referensi lokal `Lame Design v2/src/index.css`,
`Field.tsx`, `WeighWorkspace.tsx`, `ui.tsx`, `LAME_NEUMORPHIC_UX.md`, dan
`PILOT_UX_STABILIZATION.md`. Folder referensi tidak diubah atau disertakan dalam commit.

## Perubahan

- Token merah Lame, canvas matte, radius 16/20 dp, tipografi angka, raised/inset,
  tombol, input, chip, dan navigasi bersama; logo resmi tetap dipakai.
- Beranda petugas, pencarian pemasok, setup, timbang aktif, review dan riwayat.
  Pemasok dikunci sepanjang sesi; komoditas dan grade dipilih terpisah.
- Nomor kemasan mengikuti urutan asli, termasuk kemasan yang dibatalkan.
  Simpan dan total tetap di atas IME; Undo tetap membuat koreksi auditable.
- Pilihan panjang memakai bottom sheet yang dapat digulir. Layar memakai inset
  status bar/IME dan `adjustResize`, tanpa WebView atau scrollbar dekoratif.
- Composable menerima state/callback; repository, Room, outbox, API, arithmetic,
  dan protokol idempotency tidak berubah. Tidak ada dependensi baru.

Katalog timbang yang berwenang saat ini tidak memiliki harga. UI tidak mengambil
harga dari contoh React atau grant Pembelian; data harga Pembelian tidak diubah.

## Bukti lokal, 29 Oktober 2026

| Pemeriksaan | Hasil |
| --- | --- |
| `:app:compileDebugKotlin` | PASS |
| `:app:assembleDebug`, `:app:assembleRelease`, `:app:assembleDebugAndroidTest` | PASS |
| `:app:testDebugUnitTest` | PASS, 44 tes, tanpa gagal/error/skip |
| `:app:lintDebug` | PASS, konfigurasi lint dan warnings-as-errors dipertahankan |
| `FieldRedesignAcceptanceTest` | PASS pada 360/393/420 dp, font 100%; 360 dp font 160% |
| Regresi instrumentation terarah | PASS, 38 tes dalam satu run |

Gradle dijalankan lewat wrapper skill `gradle-run`, entrypoint `gradlew.bat`,
dengan toolchain JDK 17 lokal. Pertanyaan wrapper `"Compose compile?"` dan
`"Build/JVM/lint?"` terjawab PASS. Build diulang setelah perbaikan inset dan depth;
tidak ada pelemahan lint atau assertion domain.

Regresi 38 tes mencakup `WeighingPersistenceTest`, `PurchaseScreenTest`,
`PurchaseWorkspaceTest`, `FinanceUiTest`, `InventoryUiTest`, `SalesUiTest`,
`OwnerUiTest`, `DailyUiTest`, `DocumentUiTest`, dan `DocumentPrintUiTest`.
Termasuk reopen Room, migrasi lama timbang, retry/lost-response/concurrent sync,
otorisasi, nominal, konflik, font besar, serta system print handoff.

`FieldPresentationTest` menambahkan pemeriksaan status offline/pending/unknown
dan kontras tombol/status. `FieldRedesignAcceptanceTest` memakai MainActivity,
navigasi, ViewModel, Room, dan outbox nyata pada AVD disposable API 35, airplane
mode, tanpa bearer/enrollment server. Fixture hanya dibuat jika aplikasi kosong
dan argumen `a1.disposable=true` diberikan; jangan jalankan pada perangkat pilot.

Alur ini menimbang 21 kemasan asli, membatalkan satu melalui Undo, mengganti grade
hanya untuk kemasan berikutnya, lalu review/finalisasi. Assertion akhir: 20 kemasan
efektif, bruto 203.456 g, tara 40.000 g, bersih 163.456 g, satu koreksi, pemasok
tetap dan seluruh outbox PENDING. Double tap tidak menggandakan kemasan. Sheet
40 grade, keyboard nyata, batas tombol Simpan terhadap IME, scroll, pembatalan
konfirmasi, navigasi dan activity recreation diperiksa.

Pemeriksaan ADB terpisah melakukan force-stop dan membuka ulang proses aplikasi:
riwayat tetap menunjukkan pemasok yang sama, 20 kemasan / 163,456 kg dan 70
record outbox menunggu sinkronisasi. Screenshot tambahan
`.cache/android-a1/360-process-restart.png` dan `360-setup-full.png` memuat bukti
restart serta setup tanpa keyboard. Tidak ada sesi baru dibuat pada pemeriksaan setup.

Run pertama menemukan asumsi tes restart yang keliru: navigasi mengembalikan
Riwayat, bukan Beranda. Ekspektasi diperbaiki tanpa mengubah assertion data.
Inspeksi screenshot juga menemukan window pan yang menyembunyikan Simpan;
resize/inset diperbaiki dan alur dijalankan kembali pada konfigurasi di tabel.

## Screenshot dan batas

36 PNG asli berada di `.cache/android-a1/{360,393,420,360-large}/a1-evidence/`
(artefak lokal yang tidak masuk git): Beranda, pemasok, grade sheet, setup,
timbang dengan keyboard, Undo, review, riwayat, dan recreate. Ukuran aktual
1080/1179/1260 × 1920 px pada density 480, yakni lebar 360/393/420 dp.
Screenshot diperiksa terhadap token dan struktur referensi lokal: logo, warna,
raised/inset, pilihan terpisah, angka besar, Simpan, scroll dan navigasi.
Font besar tetap dapat digulir; seluruh konten tidak harus muat dalam satu layar.

Tidak mengklaim pengujian perangkat fisik/OEM, keterbacaan di bawah matahari,
API live atau penerimaan server pada alur A1 offline. Harness HTTP Pembelian hanya
diperbarui selector-nya dan tidak dijalankan ulang. Backend, web, schema Room,
data pilot dan hosted CI tidak diubah/dijalankan.
