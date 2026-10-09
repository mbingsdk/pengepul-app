import { Link, NavLink, Route, Routes } from 'react-router-dom';
import {
  LameBrand,
  LameCard,
  LameEmptyState,
  LameLinkButton,
  LameStatusChip,
} from './design-system/components';

export function App() {
  return (
    <>
      <a className="skip-link" href="#main">
        Lewati ke konten
      </a>
      <header className="app-header">
        <Link className="brand-link" to="/" aria-label="Lame beranda">
          <LameBrand compact />
        </Link>
        <span className="platform-label">Admin platform</span>
        <nav aria-label="Navigasi utama">
          <NavLink to="/" end>
            Beranda
          </NavLink>
          <NavLink to="/about">Tentang</NavLink>
        </nav>
      </header>
      <main id="main" tabIndex={-1}>
        <Routes>
          <Route
            path="/"
            element={
              <div className="stack">
                <div className="page-heading">
                  <h1>Ruang kerja admin</h1>
                  <LameStatusChip>Pratinjau aplikasi</LameStatusChip>
                </div>
                <LameCard>
                  <LameEmptyState title="Ruang kerja sedang disiapkan">
                    Fitur administrasi belum tersedia pada versi ini. Belum ada
                    data usaha atau transaksi yang ditampilkan.
                  </LameEmptyState>
                  <div>
                    <LameLinkButton to="/login" secondary>
                      Lihat tampilan masuk
                    </LameLinkButton>
                  </div>
                </LameCard>
              </div>
            }
          />
          <Route
            path="/login"
            element={
              <div className="login-shell">
                <LameCard>
                  <LameBrand />
                  <h1>Masuk ke Lame Admin</h1>
                  <LameStatusChip>Pratinjau aplikasi</LameStatusChip>
                  <p>
                    Fitur masuk belum tersedia. Tampilan ini tidak meminta atau
                    menyimpan informasi akun.
                  </p>
                  <div>
                    <LameLinkButton to="/">Lihat tampilan admin</LameLinkButton>
                  </div>
                </LameCard>
              </div>
            }
          />
          <Route
            path="/about"
            element={
              <div className="stack about-shell">
                <LameBrand />
                <h1>Tentang Lame</h1>
                <p>
                  Platform operasional untuk usaha pengumpulan hasil pertanian.
                </p>
                <p>Lame berarti kentang dalam konteks bahasa lokal.</p>
                <LameStatusChip>Pratinjau aplikasi</LameStatusChip>
                <p>
                  Versi awal ini belum menyediakan masuk akun atau pencatatan
                  transaksi.
                </p>
                <div>
                  <LameLinkButton to="/" secondary>
                    Kembali ke beranda
                  </LameLinkButton>
                </div>
              </div>
            }
          />
          <Route
            path="*"
            element={
              <div className="stack">
                <h1>Halaman tidak ditemukan</h1>
                <div>
                  <LameLinkButton to="/" secondary>
                    Kembali ke beranda
                  </LameLinkButton>
                </div>
              </div>
            }
          />
        </Routes>
      </main>
    </>
  );
}
