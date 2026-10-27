import { Link, NavLink, Navigate, Route, Routes } from 'react-router-dom';
import { LameBrand, LameLinkButton } from './design-system/components';
import { TenantDirectory } from './tenants/TenantDirectory';

export function App() {
  return (
    <>
      <a className="skip-link" href="#main">
        Lewati ke konten
      </a>
      <header className="app-header">
        <Link
          className="brand-link"
          to="/tenants"
          aria-label="Lame daftar usaha"
        >
          <LameBrand compact />
        </Link>
        <span className="platform-label">Admin platform</span>
        <nav aria-label="Navigasi utama">
          <NavLink to="/tenants">Daftar Usaha</NavLink>
        </nav>
      </header>
      <main id="main" tabIndex={-1}>
        <Routes>
          <Route path="/" element={<Navigate to="/tenants" replace />} />
          <Route path="/login" element={<Navigate to="/tenants" replace />} />
          <Route path="/tenants" element={<TenantDirectory />} />
          <Route
            path="*"
            element={
              <div className="stack">
                <h1>Halaman tidak ditemukan</h1>
                <LameLinkButton to="/tenants" secondary>
                  Kembali ke Daftar Usaha
                </LameLinkButton>
              </div>
            }
          />
        </Routes>
      </main>
    </>
  );
}
