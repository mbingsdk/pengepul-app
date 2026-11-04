import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { authMessage, authRequest, type Session } from './api';
import { OnboardingCommand, type Receipt } from './onboarding-command';

export function StepUp({ session }: { session: Session }) {
  const [id, setID] = useState('');
  const [code, setCode] = useState('');
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  async function request() {
    setBusy(true);
    setMessage('');
    try {
      const r = await authRequest<{ challenge_id: string; delivery: string }>(
        'challenges',
        { purpose: 'STEP_UP', channel: 'WHATSAPP', contact: '' },
        session.csrf,
      );
      if (r.delivery === 'BLOCKED')
        setMessage('Pengiriman kode belum tersedia (BLOCKED).');
      else setID(r.challenge_id);
    } catch (e) {
      setMessage(authMessage(e));
    } finally {
      setBusy(false);
    }
  }
  async function verify(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    try {
      await authRequest(
        'challenges/verify',
        { challenge_id: id, code },
        session.csrf,
      );
      setID('');
      setCode('');
      setMessage('Verifikasi tindakan berlaku 5 menit.');
    } catch (error) {
      setMessage(authMessage(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <details className="detail-note">
      <summary>Verifikasi tindakan</summary>
      <p>Konfirmasi nomor terverifikasi sebelum mengelola akses usaha.</p>
      {!session.account.phone_verified || !session.account.email_verified ? (
        <Link to="/platform/profile">Lengkapi verifikasi kontak</Link>
      ) : (
        <button
          className="button secondary"
          disabled={busy}
          onClick={() => void request()}
        >
          Kirim kode konfirmasi
        </button>
      )}
      {id && (
        <form className="stack" onSubmit={(e) => void verify(e)}>
          <label>
            Kode tindakan
            <input
              value={code}
              onChange={(e) => setCode(e.target.value)}
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={8}
              required
            />
          </label>
          <button className="button" disabled={busy}>
            Verifikasi tindakan
          </button>
        </form>
      )}
      {message && <p role="status">{message}</p>}
    </details>
  );
}

export function CreateBusiness({
  session,
  onCreated,
}: {
  session: Session;
  onCreated: (r: Receipt) => void;
}) {
  const [name, setName] = useState('');
  const [owner, setOwner] = useState('');
  const [phone, setPhone] = useState('');
  const [email, setEmail] = useState('');
  const [zone, setZone] = useState('Asia/Makassar');
  const [method, setMethod] = useState('WHATSAPP_OTP');
  const [reason, setReason] = useState('');
  const [confirmed, setConfirmed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [attempted, setAttempted] = useState(false);
  const [problem, setProblem] = useState('');
  const command = useRef<OnboardingCommand | null>(null);
  const permitted = ['platform.tenants.create', 'platform.owners.invite'].every(
    (s) => session.account.permissions.includes(s),
  );
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy || !confirmed || !permitted) return;
    setBusy(true);
    setProblem('');
    try {
      command.current ??= new OnboardingCommand(
        `lame-onboard:${session.account.id}:create`,
        sessionStorage,
      );
      const recovered = await command.current.recover();
      const r =
        recovered ??
        (await command.current.send(
          'platform/tenants',
          {
            name,
            timezone: zone,
            owner_name: owner,
            phone,
            email,
            activation_method: method,
            reason,
          },
          session.csrf,
        ));
      command.current.complete();
      onCreated(r);
    } catch (error) {
      setAttempted(true);
      setProblem(authMessage(error));
    } finally {
      setBusy(false);
    }
  }
  if (!permitted) return <p>Akses membuat usaha belum tersedia.</p>;
  return (
    <section className="stack auth-form">
      <h2>Tambah Usaha</h2>
      <StepUp session={session} />
      <form className="stack" onSubmit={(e) => void submit(e)}>
        <fieldset disabled={busy || attempted} className="auth-fields">
          <label>
            Nama usaha
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={160}
              required
            />
          </label>
          <label>
            Zona waktu
            <select value={zone} onChange={(e) => setZone(e.target.value)}>
              <option>Asia/Makassar</option>
              <option>Asia/Jakarta</option>
              <option>Asia/Jayapura</option>
            </select>
          </label>
          <label>
            Nama pemilik
            <input
              value={owner}
              onChange={(e) => setOwner(e.target.value)}
              maxLength={160}
              required
            />
          </label>
          <label>
            WhatsApp pemilik
            <input
              type="tel"
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
              placeholder="+628…"
              pattern="\+[1-9][0-9]{7,14}"
              required
            />
          </label>
          <label>
            Email pemilik (opsional)
            <input
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              maxLength={254}
              required={method === 'EMAIL_PASSWORD'}
            />
          </label>
          <label>
            Aktivasi akun
            <select value={method} onChange={(e) => setMethod(e.target.value)}>
              <option value="WHATSAPP_OTP">Verifikasi WhatsApp</option>
              <option value="EMAIL_PASSWORD">WhatsApp, email & password</option>
            </select>
          </label>
          <label>
            Alasan
            <textarea
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              minLength={8}
              maxLength={500}
              required
            />
          </label>
          <label className="auth-confirm">
            <input
              type="checkbox"
              checked={confirmed}
              onChange={(e) => setConfirmed(e.target.checked)}
              required
            />
            Saya mengonfirmasi identitas usaha dan pemilik. Akses aktif setelah
            verifikasi pemilik.
          </label>
        </fieldset>
        {attempted && (
          <p role="status">
            Hasil belum dipastikan. Periksa kembali dengan ID operasi yang sama;
            jangan membuat pengganti.
          </p>
        )}
        {problem && <p role="alert">{problem}</p>}
        <button className="button" disabled={busy || !confirmed}>
          {busy
            ? 'Memeriksa…'
            : attempted
              ? 'Periksa / kirim ulang'
              : 'Buat usaha & undangan'}
        </button>
      </form>
    </section>
  );
}

type Invite = {
  id: string;
  owner_name: string;
  phone: string;
  email: string;
  status: string;
  delivery: string;
  expires_at: string;
  activation_method: string;
};
export function Invitations({
  session,
  business,
}: {
  session: Session;
  business: string;
}) {
  const [items, setItems] = useState<Invite[] | null>(null);
  const [problem, setProblem] = useState('');
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const c = new AbortController();
    authRequest<{ items: Invite[] }>(
      `platform/invitations?business_id=${business}`,
      undefined,
      undefined,
      c.signal,
    )
      .then((r) => {
        if (!c.signal.aborted) {
          setItems(r.items);
          setProblem('');
        }
      })
      .catch((e) => {
        if (!c.signal.aborted) {
          setItems(null);
          setProblem(authMessage(e));
        }
      });
    return () => c.abort();
  }, [business, revision, session.session_id]);
  return (
    <section className="stack">
      <h2>Pemilik & undangan</h2>
      {!items && !problem && <p>Memuat undangan…</p>}
      {problem && <p role="alert">{problem}</p>}
      <StepUp session={session} />
      {items?.length === 0 && <p>Belum ada undangan dari alur akun ini.</p>}
      {items?.map((i) => (
        <article className="detail-note stack" key={i.id}>
          <h3>{i.owner_name}</h3>
          <p>
            {i.phone}
            {i.email && ` · ${i.email}`}
          </p>
          <p>
            {i.status === 'ACTIVATED'
              ? 'Sudah diaktifkan'
              : i.status === 'EXPIRED'
                ? 'Undangan kedaluwarsa'
                : 'Menunggu aktivasi'}
          </p>
          <p>
            Pengiriman: {i.delivery}. Berlaku hingga{' '}
            {new Date(i.expires_at).toLocaleString('id-ID')}.
          </p>
          <p className="tenant-id">Kode undangan: {i.id}</p>
          {i.status === 'INVITED' &&
            session.account.permissions.includes('platform.owners.invite') && (
              <Resend
                session={session}
                invitation={i.id}
                onSent={() => setRevision((v) => v + 1)}
              />
            )}
        </article>
      ))}
    </section>
  );
}
function Resend({
  session,
  invitation,
  onSent,
}: {
  session: Session;
  invitation: string;
  onSent: () => void;
}) {
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const command = useRef<OnboardingCommand | null>(null);
  async function send(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    try {
      command.current ??= new OnboardingCommand(
        `lame-onboard:${session.account.id}:resend:${invitation}`,
        sessionStorage,
      );
      await command.current.send(
        'platform/invitations/resend',
        { invitation_id: invitation, reason },
        session.csrf,
      );
      command.current.complete();
      command.current = null;
      setMessage(
        'Permintaan dicatat. Periksa status pengiriman; masa undangan tidak diperpanjang.',
      );
      onSent();
    } catch (error) {
      setMessage(authMessage(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <form className="stack" onSubmit={(e) => void send(e)}>
      <label>
        Alasan pengiriman
        <input
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          minLength={8}
          maxLength={500}
          required
        />
      </label>
      <button className="button secondary" disabled={busy}>
        Kirim / ulang kode aktivasi
      </button>
      {message && <p role="status">{message}</p>}
    </form>
  );
}

type Application = {
  id: string;
  name: string;
  owner_name: string;
  timezone: string;
  status: string;
  reason: string;
  business_id: string;
  submitted_at: string;
};
export function Applications({ session }: { session: Session }) {
  const [page, setPage] = useState<{
    items: Application[];
    next_cursor: string;
  } | null>(null);
  const [cursor, setCursor] = useState('');
  const [problem, setProblem] = useState('');
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const c = new AbortController();
    authRequest<{ items: Application[]; next_cursor: string }>(
      `platform/applications?cursor=${cursor}`,
      undefined,
      undefined,
      c.signal,
    )
      .then((r) => {
        if (!c.signal.aborted) {
          setPage(r);
          setProblem('');
        }
      })
      .catch((e) => {
        if (!c.signal.aborted) {
          setPage(null);
          setProblem(authMessage(e));
        }
      });
    return () => c.abort();
  }, [cursor, revision, session.session_id]);
  return (
    <section className="stack">
      <div className="page-heading">
        <h1>Pengajuan Usaha</h1>
      </div>
      <StepUp session={session} />
      {problem && <p role="alert">{problem}</p>}
      {!page && !problem && <p>Memuat pengajuan…</p>}
      {page?.items.length === 0 && <p>Belum ada pengajuan.</p>}
      {page?.items.map((a) => (
        <article className="detail-note stack" key={a.id}>
          <h2>{a.name}</h2>
          <p>
            {a.owner_name} · {a.timezone}
          </p>
          <p>
            {a.status} · {new Date(a.submitted_at).toLocaleString('id-ID')}
          </p>
          {a.reason && <p>{a.reason}</p>}
          {a.status === 'PENDING' && (
            <Decision
              key={a.id}
              session={session}
              application={a.id}
              onDecided={() => setRevision((v) => v + 1)}
            />
          )}
        </article>
      ))}
      <div className="directory-footer">
        <button
          className="button secondary"
          disabled={!cursor}
          onClick={() => setCursor('')}
        >
          Halaman pertama
        </button>
        <button
          className="button secondary"
          disabled={!page?.next_cursor}
          onClick={() => setCursor(page!.next_cursor)}
        >
          Berikutnya
        </button>
      </div>
    </section>
  );
}
function Decision({
  session,
  application,
  onDecided,
}: {
  session: Session;
  application: string;
  onDecided: () => void;
}) {
  const [reason, setReason] = useState('');
  const [decision, setDecision] = useState('APPROVED');
  const [confirmed, setConfirmed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const [attempted, setAttempted] = useState(false);
  const command = useRef<OnboardingCommand | null>(null);
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy || !confirmed) return;
    setBusy(true);
    try {
      command.current ??= new OnboardingCommand(
        `lame-onboard:${session.account.id}:decide:${application}`,
        sessionStorage,
      );
      const recovered = await command.current.recover();
      if (!recovered)
        await command.current.send(
          'platform/applications/decide',
          { application_id: application, decision, reason },
          session.csrf,
        );
      command.current.complete();
      onDecided();
    } catch (error) {
      setAttempted(true);
      setMessage(authMessage(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <form className="stack auth-form" onSubmit={(e) => void submit(e)}>
      <fieldset className="auth-fields" disabled={busy || attempted}>
        <label>
          Keputusan
          <select
            value={decision}
            onChange={(e) => setDecision(e.target.value)}
          >
            <option value="APPROVED">Setujui</option>
            <option value="REJECTED">Tolak</option>
          </select>
        </label>
        <label>
          Alasan keputusan
          <textarea
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            minLength={8}
            maxLength={500}
            required
          />
        </label>
        <label className="auth-confirm">
          <input
            type="checkbox"
            checked={confirmed}
            onChange={(e) => setConfirmed(e.target.checked)}
            required
          />
          Konfirmasi keputusan. Persetujuan tidak mengaktifkan modul atau
          langganan.
        </label>
      </fieldset>
      {message && <p role="alert">{message}</p>}
      <button className="button" disabled={busy || !confirmed}>
        {attempted ? 'Periksa / ulang keputusan' : 'Simpan keputusan'}
      </button>
    </form>
  );
}
