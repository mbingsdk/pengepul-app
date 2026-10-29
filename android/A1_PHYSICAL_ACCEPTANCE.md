# Android A1.5 — Physical Device Pilot Validation

Status: **BLOCKED**, observasi 29 Oktober 2026 (Asia/Makassar).
Base aplikasi: `5eef903`. Tidak ada HP fisik terhubung pada pemeriksaan ini.

## Bukti yang benar-benar diperiksa

- `adb devices -l` mendeteksi satu perangkat: `emulator-5556`, state `device`,
  model `Android_SDK_built_for_x86_64`, product `sdk_phone64_x86_64`.
- `adb -s emulator-5556 shell getprop ro.kernel.qemu` menghasilkan `1`.
  Perangkat tersebut emulator dan tidak digunakan sebagai bukti fisik.
- APK debug tersedia di `app/build/outputs/apk/debug/app-debug.apk`, ukuran
  16.389.593 byte, SHA-256
  `3034c19895b2a802a4c1e2154342363f4f0b3d6964995ed463370abd627a1ac5`.
  Hash mengidentifikasi artefak lokal; tidak membuktikan instalasi atau perilaku HP.
- Metadata dan log deteksi tersanitasi disimpan di
  `.cache/android-a1-physical/detection.json` dan `detection.log`, relatif root repo,
  tanpa bearer, identitas tenant, transaksi, atau logcat aplikasi.

Model, versi Android, resolusi, density dan font scale HP fisik **belum tersedia**.
Tidak dilakukan instalasi APK, penghapusan data, perubahan airplane mode/font,
fixture `a1.disposable=true`, enrollment, atau transaksi pada perangkat pilot.

## Matriks acceptance fisik

| Pemeriksaan | Hasil / blocker |
| --- | --- |
| Instalasi debug dengan data lama dipertahankan | NOT RUN — HP uji berizin belum terhubung |
| Beranda → pemasok → setup → 20+ kemasan → Undo → grade berikutnya → Review → Finalisasi → Riwayat | NOT RUN — memerlukan HP dan usaha pengujian berizin |
| Airplane mode, Room/outbox, force-stop dan restart | NOT RUN pada HP fisik |
| Keyboard, Simpan di atas IME, sheet panjang, scroll, Back dan double tap | NOT RUN pada HP fisik |
| Font 160% dan pemulihan pengaturan semula | NOT RUN pada HP fisik |
| Satu tangan, angka di luar ruangan dan ergonomi tombol | NOT RUN — memerlukan observasi manual manusia di perangkat fisik |
| Kembali online, receipt, idempotency dan tidak ada duplikasi server | NOT RUN — HP belum tersedia; staging disposable serta kredensial uji belum diverifikasi |
| Screenshot fisik dan log aplikasi tersanitasi | Tidak ada; hanya bukti deteksi yang tersedia |

## Batas hasil dan syarat melanjutkan

Bukti emulator/build A1 tetap dirujuk pada [A1_VERIFICATION.md](A1_VERIFICATION.md)
sebagai hasil sebelumnya; tidak dijalankan ulang dan tidak dihitung sebagai PASS
fisik atau API A1.5. Tidak ada perubahan kode produksi atau defect fisik terbukti.
Build, tes Kotlin/instrumentation dan hosted CI tidak dijalankan pada A1.5 ini.

Untuk melanjutkan diperlukan HP fisik terdeteksi `device` melalui ADB, izin memakai
HP dan usaha pengujian tertentu, serta konfirmasi bahwa data bukan tenant produksi.
Catat spesifikasi dan pengaturan awal sebelum instalasi `adb -s <HP> install -r`
agar data tetap dipertahankan; jangan gunakan `pm clear`, uninstall, atau fixture
emulator pada HP pilot. Usaha/enrollment yang belum diketahui tidak boleh dipakai
untuk finalisasi uji. Uji sinkronisasi memerlukan staging disposable dan kredensial
uji yang disediakan melalui jalur privat; jangan menyimpan bearer dalam laporan.
Penilaian satu tangan dan luar ruangan membutuhkan hasil manual, bukan inferensi
dari screenshot atau otomasi ADB. Acceptance tetap BLOCKED sampai bukti tersebut ada.
