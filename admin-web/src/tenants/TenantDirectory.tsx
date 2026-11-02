import { Link } from 'react-router-dom';
import { LifecycleHistory } from './LifecycleHistory';
import { TrialPanel } from '../trials/TrialPanel';
import { trialWriter } from '../trials/writer';
import { SubscriptionPanel } from '../commercial/SubscriptionPanel';
import { commercialWriter } from '../commercial/writer';
import { EntitlementPanel } from '../entitlements/EntitlementPanel';
import { displayDate } from './format';
import {
  useEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from 'react';
import { LameCard } from '../design-system/components';
import { Icon } from '../design-system/Icon';
import { SidePanel } from '../design-system/SidePanel';
import { DirectoryResult, TenantDetails } from './DirectoryPresentation';
import {
  directorySession,
  validCredential,
  lifecycleLabels,
  isLifecycleStatus,
  type LifecycleFilter,
} from './directory';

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
  const [selectedId, setSelectedId] = useState<string>();
  const selectedRef = useRef(selectedId);
  useEffect(() => {
    selectedRef.current = selectedId;
  }, [selectedId]);
  const trial = useMemo(() => trialWriter(), []);
  const commercial = useMemo(() => commercialWriter(), []);
  useEffect(() => () => trial.dispose(), [trial]);
  useEffect(() => () => commercial.dispose(), [commercial]);
  const selectedTenant =
    state.kind === 'ready'
      ? state.page?.tenants.find((tenant) => tenant.id === selectedId)
      : undefined;
  useEffect(() => {
    const refresh = () => {
      if (!document.hidden) {
        setSelectedId(undefined);
        void session.load(search, cursor, status);
      }
    };
    const visibility = () => {
      session.clear();
      refresh();
    };
    refresh();
    const interval = setInterval(() => {
      if (!selectedRef.current) refresh();
    }, 30_000);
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
    <div className="directory">
      <div className="page-heading">
        <div>
          <p className="eyebrow">Direktori platform</p>
          <h1>Daftar Usaha</h1>
          <p>Identitas dan status usaha di Lame.</p>
        </div>
        <button
          className="button button--secondary"
          onClick={() => {
            session.clear();
            leave();
          }}
        >
          <Icon name="logout" />
          Keluar
        </button>
      </div>
      <section className="directory-card" aria-label="Direktori usaha">
        <div className="directory-toolbar">
          <form
            onSubmit={(event) => {
              event.preventDefault();
              const form = event.currentTarget;
              const next = String(
                new FormData(form).get('search') ?? '',
              ).trim();
              const selected = String(new FormData(form).get('status') ?? '');
              if (selected !== '' && !isLifecycleStatus(selected)) return;
              setSelectedId(undefined);
              setSearch(next);
              setStatus(selected);
              setCursors(['']);
              void session.load(next, '', selected);
            }}
          >
            <div className="search-field">
              <label htmlFor="search">Cari nama usaha</label>
              <div className="input-with-icon">
                <Icon name="search" />
                <input
                  id="search"
                  name="search"
                  maxLength={120}
                  type="search"
                  placeholder="Nama usaha..."
                />
              </div>
            </div>
            <div className="status-field">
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
          </form>
          <button
            className="icon-button refresh-button"
            aria-label="Muat ulang"
            title="Muat ulang"
            onClick={() => {
              setSelectedId(undefined);
              void session.load(search, cursor, status);
            }}
          >
            <Icon name="refresh" />
          </button>
        </div>
        <div className="result-heading">
          <h2>Usaha terdaftar</h2>
          {state.kind === 'ready' && (
            <span>{state.page?.tenants.length} usaha pada halaman ini</span>
          )}
        </div>
        <div
          aria-live="polite"
          aria-busy={state.kind === 'loading'}
          className="directory-results"
        >
          <DirectoryResult state={state} onSelect={setSelectedId} />
        </div>
        <footer className="directory-footer">
          <p>
            {state.kind === 'ready' ? (
              <>
                Diamati {displayDate(state.page!.observed_at)}
                <span className="observation-zone"> / Waktu perangkat</span>
              </>
            ) : (
              'Data hanya tersedia saat terhubung.'
            )}
          </p>
          <nav className="pagination" aria-label="Halaman daftar">
            <button
              className="icon-button"
              aria-label="Sebelumnya"
              title="Sebelumnya"
              disabled={cursors.length === 1 || state.kind !== 'ready'}
              onClick={() => {
                setSelectedId(undefined);
                setCursors(cursors.slice(0, -1));
              }}
            >
              <Icon name="back" />
            </button>
            <span>Halaman {cursors.length}</span>
            <button
              className="icon-button"
              aria-label="Berikutnya"
              title="Berikutnya"
              disabled={!state.page?.next_cursor || state.kind !== 'ready'}
              onClick={() => {
                setSelectedId(undefined);
                setCursors([...cursors, state.page!.next_cursor!]);
              }}
            >
              <Icon name="arrow" />
            </button>
          </nav>
        </footer>
      </section>
      <p className="directory-note">
        <Icon name="shield" />
        Status usaha belum mengubah akses modul.
      </p>
      {selectedTenant && (
        <SidePanel
          title="Detail usaha"
          onDismiss={() => setSelectedId(undefined)}
        >
          <TenantDetails tenant={selectedTenant} />
          <details className="detail-disclosure">
            <summary>
              Entitlement & langganan<span>Periode dan hak paket</span>
            </summary>
            <EntitlementPanel
              key={selectedTenant.id}
              businessId={selectedTenant.id}
            />
            <SubscriptionPanel
              readerToken={token}
              businessId={selectedTenant.id}
              writer={commercial}
              onDenied={() => {
                session.clear();
                leave(true);
              }}
            />
          </details>
          <details className="detail-disclosure">
            <summary>
              Trial<span>Periode uji coba</span>
            </summary>
            <TrialPanel
              readerToken={token}
              businessId={selectedTenant.id}
              writer={trial}
              onDenied={() => {
                session.clear();
                leave(true);
              }}
            />
          </details>
          <details className="detail-disclosure">
            <summary>
              Riwayat & persetujuan<span>Catatan administratif usaha</span>
            </summary>
            <Link
              className="button button--secondary"
              to={`/approvals?business_id=${selectedTenant.id}&revision=${selectedTenant.lifecycle.revision}`}
            >
              Usulkan lifecycle
            </Link>
            <LifecycleHistory
              key={selectedTenant.id}
              token={token}
              businessId={selectedTenant.id}
              onDenied={() => {
                session.clear();
                leave(true);
              }}
            />
          </details>
        </SidePanel>
      )}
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
        <span className="state-symbol">
          <Icon name="shield" />
        </span>
        <p className="eyebrow">Admin platform</p>
        <h1>Akses operator</h1>
        <p>Masuk ke direktori usaha Lame dengan akses operator.</p>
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
            Akses berlaku di tab ini. Muat ulang halaman memerlukan kredensial
            kembali.
          </p>
          <button className="button" type="submit">
            Buka Daftar Usaha <Icon name="arrow" />
          </button>
        </form>
      </LameCard>
    </div>
  );
}
