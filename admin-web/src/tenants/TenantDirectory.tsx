import { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import {
  LameCard,
  LameEmptyState,
  LameStatusChip,
} from '../design-system/components';
import {
  directorySession,
  validCredential,
  lifecycleLabels,
  isLifecycleStatus,
  type LifecycleFilter,
  type State,
} from './directory';

const displayDate = (value: string) =>
  new Intl.DateTimeFormat('id-ID', {
    dateStyle: 'medium',
    timeStyle: 'short',
  }).format(new Date(value));

export function DirectoryResult({ state }: { state: State }) {
  if (state.kind === 'loading' || state.kind === 'idle')
    return <p role="status">Memuat daftar usaha…</p>;
  if (state.kind === 'denied')
    return (
      <p role="alert">
        Akses ditolak atau telah berakhir. Minta akses operator platform yang
        baru.
      </p>
    );
  if (state.kind === 'error')
    return (
      <p role="alert">
        Daftar usaha belum dapat dimuat. Periksa koneksi lalu coba lagi.
      </p>
    );
  const page = state.page!;
  if (page.tenants.length === 0)
    return (
      <LameEmptyState title="Tidak ada usaha ditemukan">
        Ubah pencarian atau muat ulang daftar usaha.
      </LameEmptyState>
    );
  return (
    <div className="directory-results">
      <p>Diamati {displayDate(page.observed_at)} · Waktu perangkat ini</p>
      <ul className="tenant-list" aria-label="Daftar usaha">
        {page.tenants.map((tenant) => (
          <li key={tenant.id}>
            <details>
              <summary>
                <strong>{tenant.name}</strong>
                <span>{tenant.timezone}</span>
                <span>{lifecycleLabels[tenant.lifecycle.status]}</span>
                <span className="detail-label">Lihat identitas</span>
              </summary>
              <dl>
                <dt>ID usaha</dt>
                <dd className="mono">{tenant.id}</dd>
                <dt>Zona waktu</dt>
                <dd>{tenant.timezone}</dd>
                <dt>Dibuat</dt>
                <dd>{displayDate(tenant.created_at)}</dd>
                <dt>Status usaha</dt>
                <dd>
                  {lifecycleLabels[tenant.lifecycle.status]} (
                  {tenant.lifecycle.status})
                </dd>
                <dt>Dicatat pada</dt>
                <dd>{displayDate(tenant.lifecycle.recorded_at)}</dd>
                <dt>Asal pencatatan</dt>
                <dd>
                  {tenant.lifecycle.origin === 'MIGRATION_000016'
                    ? 'Migrasi awal lifecycle'
                    : 'Pembuatan usaha'}{' '}
                  · Sistem, bukan persetujuan operator
                </dd>
                <dt>Revisi lifecycle</dt>
                <dd>{tenant.lifecycle.revision}</dd>
              </dl>
            </details>
          </li>
        ))}
      </ul>
    </div>
  );
}

function AuthorizedDirectory({
  token,
  leave,
}: {
  token: string;
  leave: (denied?: boolean) => void;
}) {
  const session = useMemo(() => directorySession(token), [token]);
  const state = useSyncExternalStore(session.subscribe, session.snapshot);
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState<LifecycleFilter>('');
  const [cursors, setCursors] = useState(['']);
  const cursor = cursors[cursors.length - 1];
  useEffect(() => {
    const refresh = () => {
      if (!document.hidden) void session.load(search, cursor, status);
    };
    const visibility = () => {
      session.clear();
      refresh();
    };
    refresh();
    const interval = setInterval(refresh, 30_000);
    document.addEventListener('visibilitychange', visibility);
    window.addEventListener('online', refresh);
    window.addEventListener('offline', session.clear);
    return () => {
      clearInterval(interval);
      session.clear();
      document.removeEventListener('visibilitychange', visibility);
      window.removeEventListener('online', refresh);
      window.removeEventListener('offline', session.clear);
    };
  }, [session, search, cursor, status]);
  useEffect(() => {
    if (state.kind === 'denied') leave(true);
  }, [state.kind, leave]);
  return (
    <div className="stack directory">
      <div className="page-heading">
        <h1>Daftar Usaha</h1>
        <LameStatusChip>Hanya baca</LameStatusChip>
      </div>
      <p>
        Identitas usaha yang tercatat di Lame. Data transaksi dan informasi
        langganan tidak ditampilkan.
      </p>
      <p>
        Status administratif belum mengubah akses aplikasi, langganan, atau
        aktivasi modul. Perubahan status belum tersedia.
      </p>
      <div className="directory-toolbar">
        <form
          onSubmit={(event) => {
            event.preventDefault();
            const form = event.currentTarget;
            const next = String(new FormData(form).get('search') ?? '').trim();
            const selected = String(new FormData(form).get('status') ?? '');
            if (selected !== '' && !isLifecycleStatus(selected)) return;
            setSearch(next);
            setStatus(selected);
            setCursors(['']);
            void session.load(next, '', selected);
          }}
        >
          <div className="actions">
            <div>
              <label htmlFor="search">Cari nama usaha</label>
              <input id="search" name="search" maxLength={120} type="search" />
            </div>
            <div>
              <label htmlFor="status">Filter status</label>
              <select id="status" name="status" defaultValue="">
                <option value="">Semua status</option>
                {Object.entries(lifecycleLabels).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </select>
            </div>
            <button className="button" type="submit">
              Cari
            </button>
          </div>
        </form>
        <div className="actions">
          <button
            className="button button--secondary"
            onClick={() => void session.load(search, cursor, status)}
          >
            Muat ulang
          </button>
          <button
            className="button button--secondary"
            onClick={() => {
              session.clear();
              leave();
            }}
          >
            Keluar
          </button>
        </div>
      </div>
      <div
        aria-live="polite"
        aria-busy={state.kind === 'loading'}
        className="directory-results"
      >
        <DirectoryResult state={state} />
      </div>
      <div className="actions" aria-label="Halaman daftar">
        <button
          className="button button--secondary"
          disabled={cursors.length === 1 || state.kind !== 'ready'}
          onClick={() => setCursors(cursors.slice(0, -1))}
        >
          Sebelumnya
        </button>
        <button
          className="button button--secondary"
          disabled={!state.page?.next_cursor || state.kind !== 'ready'}
          onClick={() => setCursors([...cursors, state.page!.next_cursor!])}
        >
          Berikutnya
        </button>
      </div>
      <p>
        Hanya data yang berhasil dimuat dari server. Daftar dibersihkan saat
        akses berakhir; tidak tersedia offline.
      </p>
    </div>
  );
}

export function TenantDirectory() {
  const [token, setToken] = useState('');
  const [denied, setDenied] = useState(false);
  if (token)
    return (
      <AuthorizedDirectory
        token={token}
        leave={(expired) => {
          setToken('');
          setDenied(!!expired);
        }}
      />
    );
  return (
    <div className="login-shell">
      <LameCard>
        <h1>Akses operator platform</h1>
        <p>
          Daftar Usaha hanya tersedia untuk operator yang telah diberi akses
          khusus. Akses pemilik, admin usaha, dan petugas lapangan tidak berlaku
          di sini.
        </p>
        {denied && (
          <p role="alert">
            Akses ditolak atau telah berakhir. Minta akses operator platform
            yang baru.
          </p>
        )}
        <form
          className="stack credential-form"
          onSubmit={(event) => {
            event.preventDefault();
            const form = event.currentTarget;
            const candidate = String(
              new FormData(form).get('credential') ?? '',
            ).trim();
            form.reset();
            if (!validCredential(candidate)) {
              setDenied(true);
              return;
            }
            setDenied(false);
            setToken(candidate);
          }}
        >
          <label htmlFor="credential">Kredensial operator pilot</label>
          <input
            id="credential"
            name="credential"
            type="password"
            autoComplete="off"
            spellCheck={false}
            required
            maxLength={80}
            aria-describedby="credential-help"
          />
          <p id="credential-help">
            Gunakan token yang diserahkan secara privat oleh pengelola platform.
            Akses hanya disimpan dalam memori tab; muat ulang halaman memerlukan
            kredensial kembali.
          </p>
          <button className="button" type="submit">
            Buka Daftar Usaha
          </button>
        </form>
      </LameCard>
    </div>
  );
}
