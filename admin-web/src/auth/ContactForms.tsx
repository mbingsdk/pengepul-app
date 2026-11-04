import { useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { LameBrand } from '../design-system/components';
import { authMessage, authRequest, type Session } from './api';
type Challenge = { challenge_id: string; delivery: string };

export function Profile({
  session,
  onSession,
  onLogout,
}: {
  session: Session;
  onSession: (s: Session | null) => void;
  onLogout: () => void;
}) {
  const [challenge, setChallenge] = useState<Challenge | null>(null);
  const [code, setCode] = useState('');
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const [phone, setPhone] = useState('');
  async function request(purpose: string, channel: string) {
    if (busy) return;
    setBusy(true);
    setProblem('');
    setCode('');
    try {
      const result = await authRequest<Challenge>(
        'challenges',
        { purpose, channel, contact: purpose === 'CHANGE_PHONE' ? phone : '' },
        session.csrf,
      );
      if (result.delivery === 'BLOCKED') {
        setChallenge(null);
        setProblem(
          'Pengiriman verifikasi belum tersedia (BLOCKED). Tidak ada kontak yang dianggap terverifikasi.',
        );
      } else setChallenge(result);
    } catch (e) {
      setProblem(authMessage(e));
    } finally {
      setBusy(false);
    }
  }
  async function verify(e: FormEvent) {
    e.preventDefault();
    if (!challenge || busy) return;
    setBusy(true);
    try {
      await authRequest(
        'challenges/verify',
        { challenge_id: challenge.challenge_id, code },
        session.csrf,
      );
      setCode('');
      setChallenge(null);
      try {
        onSession(await authRequest<Session>('session'));
      } catch {
        onSession(null);
      }
    } catch (error) {
      setProblem(authMessage(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="stack auth-form">
      <h1>Profil & keamanan</h1>
      <dl className="auth-identity">
        <dt>Email</dt>
        <dd>
          {session.account.email} ·{' '}
          {session.account.email_verified
            ? 'Terverifikasi'
            : 'Belum diverifikasi'}
        </dd>
        <dt>Nomor HP</dt>
        <dd>
          {session.account.phone} ·{' '}
          {session.account.phone_verified
            ? 'Terverifikasi'
            : 'Belum diverifikasi'}
        </dd>
      </dl>
      {!session.account.email_verified && (
        <button
          className="button secondary"
          disabled={busy}
          onClick={() => void request('VERIFY_EMAIL', 'EMAIL')}
        >
          Verifikasi email
        </button>
      )}
      {!session.account.phone_verified && (
        <button
          className="button secondary"
          disabled={busy}
          onClick={() => void request('VERIFY_PHONE', 'WHATSAPP')}
        >
          Verifikasi nomor HP
        </button>
      )}
      {session.account.phone_verified && (
        <>
          <h2>Ubah nomor HP</h2>
          <p>
            Verifikasi nomor lama terlebih dahulu, lalu verifikasi nomor baru.
            Perubahan mengakhiri seluruh session.
          </p>
          <button
            className="button secondary"
            disabled={busy}
            onClick={() => void request('STEP_UP', 'WHATSAPP')}
          >
            Verifikasi nomor lama
          </button>
          <label>
            Nomor baru (E.164)
            <input
              type="tel"
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
              placeholder="+62…"
            />
          </label>
          <button
            className="button secondary"
            disabled={busy || !/^\+[1-9]\d{7,14}$/.test(phone)}
            onClick={() => void request('CHANGE_PHONE', 'WHATSAPP')}
          >
            Verifikasi nomor baru
          </button>
        </>
      )}
      {challenge && (
        <form className="stack" onSubmit={(e) => void verify(e)}>
          <label>
            Kode verifikasi
            <input
              inputMode="numeric"
              autoComplete="one-time-code"
              value={code}
              onChange={(e) => setCode(e.target.value)}
              maxLength={8}
              required
            />
          </label>
          <button className="button" disabled={busy}>
            Konfirmasi kode
          </button>
          <p className="directory-note">
            Kode berlaku 5 menit. Pengiriman ulang dibatasi 60 detik.
          </p>
        </form>
      )}
      {problem && <p role="alert">{problem}</p>}
      <h2>Session</h2>
      <p>
        Berlaku sampai {new Date(session.expires_at).toLocaleString('id-ID')}.
      </p>
      <button className="button secondary" onClick={onLogout}>
        Keluar dari semua session akun
      </button>
      <p className="directory-note">Data transaksi offline tidak dihapus.</p>
    </section>
  );
}

export function Recovery() {
  const [email, setEmail] = useState('');
  const [challenge, setChallenge] = useState<Challenge | null>(null);
  const [code, setCode] = useState('');
  const [password, setPassword] = useState('');
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setMessage('');
    try {
      if (!challenge) {
        const result = await authRequest<Challenge>('challenges', {
          purpose: 'RESET_PASSWORD',
          channel: 'EMAIL',
          contact: email,
        });
        if (result.delivery === 'BLOCKED')
          setMessage(
            'Pengiriman email belum tersedia. Hubungi pengelola untuk pemulihan terkontrol.',
          );
        else {
          setChallenge(result);
          setMessage('Jika kontak memenuhi syarat, kode akan dikirim.');
        }
      } else {
        await authRequest('challenges/verify', {
          challenge_id: challenge.challenge_id,
          code,
          password,
        });
        setChallenge(null);
        setCode('');
        setPassword('');
        setMessage(
          'Password diperbarui. Masuk kembali; session lama telah dicabut.',
        );
      }
    } catch (error) {
      setMessage(authMessage(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="login-shell">
      <LameBrand />
      <div className="card stack">
        <h1>Pulihkan akun</h1>
        <p>Gunakan email yang sudah diverifikasi.</p>
        <form className="stack" onSubmit={(e) => void submit(e)}>
          {!challenge ? (
            <label>
              Email
              <input
                type="email"
                autoComplete="username"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                required
              />
            </label>
          ) : (
            <>
              <label>
                Kode verifikasi
                <input
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  value={code}
                  onChange={(e) => setCode(e.target.value)}
                  required
                  maxLength={8}
                />
              </label>
              <label>
                Password baru
                <input
                  type="password"
                  autoComplete="new-password"
                  minLength={15}
                  maxLength={256}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                />
              </label>
            </>
          )}
          <button className="button" disabled={busy}>
            {challenge ? 'Simpan password baru' : 'Kirim kode pemulihan'}
          </button>
        </form>
        {message && <p role="status">{message}</p>}
        <Link to="/login">Kembali masuk</Link>
      </div>
    </main>
  );
}
