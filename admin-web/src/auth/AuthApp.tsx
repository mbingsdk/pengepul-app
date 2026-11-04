import { useEffect, useState, type FormEvent } from 'react';
import { Link, Navigate, useLocation, useNavigate } from 'react-router-dom';
import { LameBrand } from '../design-system/components';
import { authMessage, authRequest, type Session } from './api';
import { Profile, Recovery } from './ContactForms';
import { AccountDirectory } from './AccountDirectory';
import { Applications } from './Onboarding';

export function AuthApp() {
  const [session, setSession] = useState<Session | null>(null);
  const [ready, setReady] = useState(false);
  const [problem, setProblem] = useState('');
  const location = useLocation();
  const navigate = useNavigate();
  useEffect(() => {
    const controller = new AbortController();
    authRequest<Session>('session', undefined, undefined, controller.signal)
      .then((value) => {
        if (!controller.signal.aborted) setSession(value);
      })
      .catch(() => {
        if (!controller.signal.aborted) setSession(null);
      })
      .finally(() => {
        if (!controller.signal.aborted) setReady(true);
      });
    return () => controller.abort();
  }, [location.pathname]);
  const sessionID = session?.session_id;
  const sessionExpiry = session?.expires_at;
  useEffect(() => {
    if (!sessionID || !sessionExpiry) return;
    const controller = new AbortController();
    const remaining = Date.parse(sessionExpiry) - Date.now();
    const timer = window.setTimeout(
      () => setSession(null),
      Number.isFinite(remaining) ? Math.max(0, remaining) : 0,
    );
    const refresh = () => {
      authRequest<Session>('session', undefined, undefined, controller.signal)
        .then((value) => {
          if (!controller.signal.aborted) setSession(value);
        })
        .catch(() => {
          if (!controller.signal.aborted) setSession(null);
        });
    };
    window.addEventListener('focus', refresh);
    return () => {
      clearTimeout(timer);
      controller.abort();
      window.removeEventListener('focus', refresh);
    };
  }, [sessionID, sessionExpiry]);
  async function logout(all = false) {
    if (!session) return;
    try {
      await authRequest(all ? 'sessions/revoke' : 'logout', {}, session.csrf);
      setSession(null);
      navigate('/login');
    } catch (error) {
      setProblem(authMessage(error));
    }
  }
  const accept = (value: Session) => {
    setSession(value);
    setProblem('');
    navigate('/platform');
  };
  if (!ready)
    return (
      <main className="login-shell" aria-busy="true">
        <LameBrand />
        <p>Memeriksa akses…</p>
      </main>
    );
  if (location.pathname === '/forgot-password') return <Recovery />;
  if (!session) {
    if (location.pathname !== '/login') return <Navigate to="/login" replace />;
    return <Login onLogin={accept} />;
  }
  if (location.pathname === '/login' || location.pathname === '/')
    return <Navigate to="/platform" replace />;
  return (
    <div className="admin-shell">
      <aside className="sidebar">
        <Link to="/platform" className="brand-link">
          <LameBrand compact />
        </Link>
        <p className="sidebar-caption">Pemilik platform</p>
        <nav className="main-navigation" aria-label="Navigasi akun">
          <Link to="/platform">Ringkasan</Link>
          <Link to="/platform/tenants">Daftar Usaha</Link>
          <Link to="/platform/applications">Pengajuan Usaha</Link>
          <Link to="/platform/profile">Profil & keamanan</Link>
        </nav>
        <div className="sidebar-footer">
          <Link to="/tenants">Akses operator pilot</Link>
        </div>
      </aside>
      <div className="workspace">
        <header className="topbar">
          <Link to="/platform" className="mobile-brand">
            <LameBrand compact />
          </Link>
          <span>{session.account.name}</span>
          <button className="button secondary" onClick={() => void logout()}>
            Keluar
          </button>
        </header>
        <main id="main">
          <nav className="auth-mobile-nav" aria-label="Navigasi akun ringkas">
            <Link to="/platform">Ringkasan</Link>
            <Link to="/platform/tenants">Usaha</Link>
            <Link to="/platform/applications">Pengajuan</Link>
            <Link to="/platform/profile">Profil</Link>
          </nav>
          {problem && <p role="alert">{problem}</p>}
          {session.account.kind !== 'PLATFORM_OWNER' ? (
            <section>
              <h1>Akses platform tidak tersedia</h1>
              <p>Akun usaha digunakan pada aplikasi Lame.</p>
            </section>
          ) : location.pathname === '/platform/profile' ? (
            <Profile
              session={session}
              onSession={setSession}
              onLogout={() => void logout(true)}
            />
          ) : location.pathname === '/platform/applications' ? (
            <Applications
              key={session.account.permissions.join()}
              session={session}
            />
          ) : location.pathname === '/platform/tenants' ? (
            <AccountDirectory
              key={session.account.permissions.join()}
              session={session}
            />
          ) : (
            <section className="stack">
              <div className="page-heading">
                <div>
                  <p className="eyebrow">Ruang pemilik platform</p>
                  <h1>Selamat datang di Lame</h1>
                  <p>Kelola identitas usaha sesuai izin akun Anda.</p>
                </div>
              </div>
              {(!session.account.phone_verified ||
                !session.account.email_verified) && (
                <div className="detail-note">
                  <strong>Lengkapi verifikasi kontak</strong>
                  <p>
                    Akun sudah dibuat. Verifikasi nomor dan email sebelum
                    tindakan onboarding.
                  </p>
                  <Link to="/platform/profile">Verifikasi kontak</Link>
                </div>
              )}
              <Link className="button" to="/platform/tenants">
                Buka Daftar Usaha
              </Link>
              <p className="directory-note">
                Login tidak mengaktifkan modul, trial, langganan, atau saldo
                usaha.
              </p>
            </section>
          )}
        </main>
      </div>
    </div>
  );
}

function Login({ onLogin }: { onLogin: (s: Session) => void }) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setProblem('');
    try {
      onLogin(await authRequest<Session>('login', { email, password }));
      setPassword('');
    } catch (error) {
      setProblem(authMessage(error));
      setPassword('');
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="login-shell">
      <LameBrand />
      <div className="card stack">
        <p className="eyebrow">Administrasi platform</p>
        <h1>Masuk ke Lame</h1>
        <p>Gunakan akun pemilik platform.</p>
        <form className="stack" onSubmit={(e) => void submit(e)}>
          <label>
            Email
            <input
              type="email"
              autoComplete="username"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              required
              maxLength={254}
            />
          </label>
          <label>
            Password
            <input
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
              maxLength={256}
            />
          </label>
          {problem && <p role="alert">{problem}</p>}
          <button className="button" disabled={busy}>
            {busy ? 'Memeriksa…' : 'Masuk'}
          </button>
        </form>
        <Link to="/forgot-password">Lupa password</Link>
        <Link className="directory-note" to="/tenants">
          Akses operator pilot
        </Link>
      </div>
    </main>
  );
}
