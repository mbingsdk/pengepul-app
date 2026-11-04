import { useState } from 'react';
import { AuthApp } from './auth/AuthApp';
import './auth/auth.css';
import { Approvals } from './approvals/Approvals';
import { PlanCatalog } from './plans/PlanCatalog';
import { Billing } from './billing/Billing';
import {
  Link,
  NavLink,
  Navigate,
  Route,
  Routes,
  useLocation,
} from 'react-router-dom';
import { LameBrand, LameLinkButton } from './design-system/components';
import { Icon } from './design-system/Icon';
import { SidePanel } from './design-system/SidePanel';
import { TenantDirectory } from './tenants/TenantDirectory';

function Navigation({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <nav className="main-navigation" aria-label="Navigasi utama">
      <p className="eyebrow">Usaha</p>
      <NavLink to="/tenants" onClick={onNavigate}>
        <Icon name="business" />
        Daftar Usaha
      </NavLink>
      <NavLink to="/approvals" onClick={onNavigate}>
        <Icon name="shield" />
        Persetujuan
      </NavLink>
      <p className="eyebrow navigation-group">Layanan SaaS</p>
      <NavLink to="/plans" onClick={onNavigate}>
        <Icon name="catalog" />
        Paket SaaS
      </NavLink>
      <NavLink to="/invoices" onClick={onNavigate}>
        <Icon name="receipt" />
        Tagihan SaaS
      </NavLink>
    </nav>
  );
}

export function App() {
  const location = useLocation();
  const [navigationOpen, setNavigationOpen] = useState(false);
  if (
    location.pathname === '/' ||
    location.pathname === '/login' ||
    location.pathname === '/forgot-password' ||
    location.pathname.startsWith('/platform')
  )
    return <AuthApp />;
  return (
    <div className="admin-shell">
      <a className="skip-link" href="#main">
        Lewati ke konten
      </a>
      <aside className="sidebar">
        <Link
          className="brand-link"
          to="/tenants"
          aria-label="Lame daftar usaha"
        >
          <LameBrand compact />
        </Link>
        <p className="sidebar-caption">Administrasi platform</p>
        <Navigation />
        <div className="sidebar-footer">
          <Icon name="shield" />
          <span>
            Ruang operator
            <br />
            <small>Akses sesuai izin</small>
          </span>
        </div>
      </aside>
      <div className="workspace">
        <header className="topbar">
          <div className="topbar-location">
            <button
              className="icon-button navigation-toggle"
              aria-label="Buka navigasi"
              onClick={() => setNavigationOpen(true)}
            >
              <Icon name="menu" />
            </button>
            <span className="breadcrumb">
              Platform <span>/</span>{' '}
              {location.pathname.startsWith('/approvals')
                ? 'Persetujuan'
                : location.pathname.startsWith('/plans')
                  ? 'Paket SaaS'
                  : location.pathname.startsWith('/invoices')
                    ? 'Tagihan SaaS'
                    : 'Direktori'}
            </span>
            <Link
              className="mobile-brand"
              to="/tenants"
              aria-label="Lame daftar usaha"
            >
              <LameBrand compact />
            </Link>
          </div>
          <span className="operator-label">
            <Icon name="shield" />
            Operator platform
          </span>
        </header>
        <main id="main" tabIndex={-1}>
          <Routes>
            <Route path="/" element={<Navigate to="/tenants" replace />} />
            <Route path="/login" element={<Navigate to="/tenants" replace />} />
            <Route path="/tenants" element={<TenantDirectory />} />
            <Route path="/approvals" element={<Approvals />} />
            <Route path="/plans" element={<PlanCatalog />} />
            <Route path="/invoices" element={<Billing />} />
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
      </div>
      {navigationOpen && (
        <SidePanel
          title="Navigasi"
          navigation
          onDismiss={() => setNavigationOpen(false)}
        >
          <LameBrand compact />
          <Navigation onNavigate={() => setNavigationOpen(false)} />
        </SidePanel>
      )}
    </div>
  );
}
