import { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { LameCard } from '../design-system/components';
import { SidePanel } from '../design-system/SidePanel';
import { Icon } from '../design-system/Icon';
import { displayDate } from '../tenants/format';
import {
  planSession,
  priceLabel,
  limitLabel,
  validPlanToken,
  type Version,
  type Draft,
} from './api';
import { PlanForm } from './PlanForm';
import { PublicationPanel } from '../commercial/PublicationPanel';
import { CommercialOutcome } from '../commercial/CommercialOutcome';
import { commercialWriter } from '../commercial/writer';
import { planWriter } from './writer';

export function PlanEvidence({ version: v }: { version: Version }) {
  const e = v.draft.entitlements;
  return (
    <div className="stack">
      <h3>{v.draft.name}</h3>
      <p className="mono">
        {v.draft.code} / versi {v.version}
      </p>
      <span className="lifecycle-chip">
        {v.status === 'PUBLISHED' ? 'Dipublikasikan' : 'Draft'}
      </span>
      <p>{v.draft.description || 'Deskripsi belum diisi.'}</p>
      <dl>
        <dt>Harga IDR</dt>
        <dd>{priceLabel(v.draft.price_rupiah)}</dd>
        <dt>Periode</dt>
        <dd>
          {v.draft.period
            ? `${v.draft.period.count} ${v.draft.period.unit === 'DAYS' ? 'hari (24 jam)' : 'bulan kalender'}`
            : 'Belum ditetapkan'}
        </dd>
        <dt>Batas pengguna</dt>
        <dd>{limitLabel(e.users)}</dd>
        <dt>Batas perangkat</dt>
        <dd>{limitLabel(e.devices)}</dd>
        <dt>Dicatat</dt>
        <dd>{displayDate(v.recorded_at)}</dd>
        <dt>Alasan versi</dt>
        <dd>{v.reason}</dd>
      </dl>
      <h4>Ketersediaan fitur</h4>
      {e.features.length ? (
        <ul>
          {e.features.map((f) => (
            <li key={f.code}>
              {f.code}: {f.available ? 'Tersedia' : 'Tidak tersedia'}
            </li>
          ))}
        </ul>
      ) : (
        <p>Belum ditetapkan.</p>
      )}
      <h4>Kapasitas penggunaan</h4>
      {e.usage.length ? (
        <ul>
          {e.usage.map((u) => (
            <li key={u.code}>
              {u.code}: {limitLabel(u.limit)} {u.unit},{' '}
              {u.window === 'PER_PERIOD'
                ? 'per periode subscription'
                : 'sepanjang subscription'}
            </li>
          ))}
        </ul>
      ) : (
        <p>Belum ditetapkan.</p>
      )}
      <details>
        <summary>Referensi audit</summary>
        <dl>
          <dt>ID paket</dt>
          <dd className="mono">{v.plan_id}</dd>
          <dt>ID operasi</dt>
          <dd className="mono">{v.operation_id}</dd>
          <dt>Operator</dt>
          <dd className="mono">{v.principal_id}</dd>
          <dt>Digest snapshot</dt>
          <dd className="mono">{v.snapshot_digest}</dd>
        </dl>
      </details>
    </div>
  );
}
function PlanDetail({
  token,
  id,
  onEdit,
  onDenied,
  commercial,
}: {
  token: string;
  id: string;
  onEdit: (v: Version) => void;
  commercial: ReturnType<typeof commercialWriter>;
  onDenied: () => void;
}) {
  const latest = useMemo(() => planSession(token, id), [token, id]),
    history = useMemo(() => planSession(token, id, true), [token, id]);
  const current = useSyncExternalStore(latest.subscribe, latest.snapshot),
    past = useSyncExternalStore(history.subscribe, history.snapshot);
  const [cursors, setCursors] = useState(['']),
    [shown, setShown] = useState<Version>();
  const cursor = cursors[cursors.length - 1];
  useEffect(() => {
    void latest.load();
    return latest.clear;
  }, [latest]);
  useEffect(() => {
    void history.load(cursor);
    return history.clear;
  }, [history, cursor]);
  useEffect(() => {
    if (current.kind === 'denied' || past.kind === 'denied') onDenied();
  }, [current.kind, past.kind, onDenied]);
  const v = current.kind === 'ready' ? current.page?.plans[0] : undefined;
  if (!v)
    return (
      <div className="stack">
        <p role={current.kind === 'error' ? 'alert' : 'status'}>
          {current.kind === 'error'
            ? 'Detail paket belum dapat dimuat.'
            : 'Memuat paket...'}
        </p>
        <button
          className="button button--secondary"
          onClick={() => {
            setShown(undefined);
            void latest.load();
          }}
        >
          Muat ulang detail paket
        </button>
      </div>
    );
  return (
    <div className="stack">
      <PlanEvidence version={shown ?? v} />
      <PublicationPanel
        token={token}
        version={shown ?? v}
        writer={commercial}
        onDenied={onDenied}
        onRefresh={() => {
          setShown(undefined);
          void latest.load();
          void history.load(cursor);
        }}
      />
      <button className="button" onClick={() => onEdit(v)}>
        {v.status === 'PUBLISHED'
          ? 'Buat draft berikutnya dari'
          : 'Edit draft terbaru'}{' '}
        (versi {v.version})
      </button>
      <section className="stack decision-form">
        <h3>Riwayat versi</h3>
        {past.kind === 'ready' ? (
          <>
            <ol>
              {past.page!.plans.map((p) => (
                <li key={p.operation_id}>
                  <button className="tenant-name" onClick={() => setShown(p)}>
                    Lihat versi {p.version}
                  </button>
                  <p className="form-help">{displayDate(p.recorded_at)}</p>
                </li>
              ))}
            </ol>
            <nav className="pagination" aria-label="Halaman versi paket">
              <button
                className="button button--secondary"
                disabled={cursors.length === 1}
                onClick={() => setCursors(cursors.slice(0, -1))}
              >
                Versi sebelumnya
              </button>
              <button
                className="button button--secondary"
                disabled={!past.page!.next_cursor}
                onClick={() =>
                  setCursors([...cursors, past.page!.next_cursor!])
                }
              >
                Versi berikutnya
              </button>
            </nav>
          </>
        ) : (
          <p role={past.kind === 'error' ? 'alert' : 'status'}>
            {past.kind === 'error'
              ? 'Riwayat versi belum tersedia.'
              : 'Memuat versi...'}
          </p>
        )}
        <button
          className="button button--secondary"
          onClick={() => {
            setShown(undefined);
            void history.load(cursor);
          }}
        >
          Muat ulang riwayat versi
        </button>
      </section>
    </div>
  );
}
function AuthorizedPlans({
  token,
  leave,
}: {
  token: string;
  leave: (id?: string) => void;
}) {
  const reader = useMemo(() => planSession(token), [token]),
    writer = useMemo(() => planWriter(), []),
    commercial = useMemo(() => commercialWriter(), []);
  const state = useSyncExternalStore(reader.subscribe, reader.snapshot),
    write = useSyncExternalStore(writer.subscribe, writer.snapshot),
    commercialState = useSyncExternalStore(
      commercial.subscribe,
      commercial.snapshot,
    );
  const [cursors, setCursors] = useState(['']),
    [search, setSearch] = useState(''),
    [status, setStatus] = useState(''),
    [panel, setPanel] = useState<
      | { kind: 'new' }
      | { kind: 'detail'; id: string }
      | { kind: 'edit'; version: Version }
    >(),
    [recovery, setRecovery] = useState('');
  const cursor = cursors[cursors.length - 1];
  useEffect(() => {
    void reader.load(cursor, search, status);
    return reader.clear;
  }, [reader, cursor, search, status]);
  useEffect(() => () => writer.dispose(), [writer]);
  useEffect(() => () => commercial.dispose(), [commercial]);
  useEffect(() => {
    if (state.kind === 'denied') leave(write.intent?.operation_id);
  }, [state.kind, leave, write.intent]);
  useEffect(() => {
    const clear = () => {
      reader.clear();
      setPanel(undefined);
    };
    const refresh = () => {
      if (!document.hidden) {
        setPanel(undefined);
        void reader.load(cursor, search, status);
      }
    };
    const visible = () => {
      clear();
      refresh();
    };
    const timer = setInterval(() => {
      if (
        !panel &&
        writer.snapshot().kind === 'idle' &&
        commercial.snapshot().kind === 'idle'
      )
        refresh();
    }, 30000);
    document.addEventListener('visibilitychange', visible);
    window.addEventListener('offline', clear);
    window.addEventListener('online', refresh);
    return () => {
      clearInterval(timer);
      document.removeEventListener('visibilitychange', visible);
      window.removeEventListener('offline', clear);
      window.removeEventListener('online', refresh);
    };
  }, [reader, writer, commercial, cursor, search, status, panel]);
  const save = (credential: string, draft: Draft, reason: string) => {
    const initial = panel?.kind === 'edit' ? panel.version : undefined;
    writer.start(credential, () => ({
      plan_id: initial?.plan_id ?? crypto.randomUUID(),
      operation_id: crypto.randomUUID(),
      expected_version: initial?.version ?? '0',
      reason,
      draft,
    }));
    setPanel(undefined);
  };
  const page = state.kind === 'ready' ? state.page : undefined;
  return (
    <div className="directory">
      <div className="page-heading">
        <div>
          <p className="eyebrow">Katalog platform</p>
          <h1>Paket SaaS</h1>
          <p>Draft paket dan entitlement berversi.</p>
        </div>
        <button
          className="button button--secondary"
          onClick={() => leave(write.intent?.operation_id)}
        >
          Keluar
        </button>
      </div>
      <p className="detail-note approval-gate">
        Publikasi memerlukan dua operator independen. Subscription dan katalog
        belum mengubah akses operasional.
      </p>
      {!panel && (
        <CommercialOutcome
          writer={commercial}
          onDone={() => void reader.load(cursor, search, status)}
        />
      )}
      {write.kind !== 'idle' && (
        <section
          className="write-outcome stack"
          aria-label="Hasil penyimpanan paket"
        >
          <h2>
            {write.kind === 'accepted'
              ? 'Versi draft tersimpan'
              : write.kind === 'sending'
                ? 'Menyimpan versi draft...'
                : write.kind === 'denied'
                  ? 'Akses tulis diperlukan'
                  : write.kind === 'rejected'
                    ? 'Draft perlu diperiksa'
                    : 'Hasil penyimpanan belum diketahui'}
          </h2>
          <p className="mono">ID operasi: {write.intent?.operation_id}</p>
          {write.error && (
            <p>
              {write.error === 'PLAN_VERSION_STALE'
                ? 'Versi telah berubah. Muat ulang draft terbaru dan periksa perubahan.'
                : 'Periksa akses atau pulihkan receipt operasi yang sama sebelum membuat pengganti.'}
            </p>
          )}
          {(write.kind === 'unknown' || write.kind === 'denied') && (
            <>
              <div className="approval-actions">
                <button
                  className="button"
                  onClick={() => void writer.recover()}
                >
                  Periksa hasil paket
                </button>
                <button
                  className="button button--secondary"
                  onClick={() => void writer.retry()}
                >
                  Kirim ulang operasi paket yang sama
                </button>
              </div>
              <label>
                Akses pemulihan paket
                <input
                  type="password"
                  autoComplete="off"
                  maxLength={80}
                  value={recovery}
                  onChange={(e) => setRecovery(e.target.value)}
                />
              </label>
              <button
                className="button button--secondary"
                disabled={!validPlanToken(recovery)}
                onClick={() => {
                  void writer.recover(recovery);
                  setRecovery('');
                }}
              >
                Pulihkan paket dengan akses baru
              </button>
            </>
          )}
          {(write.kind === 'accepted' || write.kind === 'rejected') && (
            <button
              className="button"
              onClick={() => {
                writer.reset();
                void reader.load(cursor, search, status);
              }}
            >
              Selesai dan muat ulang paket
            </button>
          )}
        </section>
      )}
      <section className="directory-card">
        <div className="directory-toolbar">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const f = new FormData(e.currentTarget);
              const q = String(f.get('search')).trim(),
                s = String(f.get('status'));
              setSearch(q);
              setStatus(s);
              setCursors(['']);
              void reader.load('', q, s);
            }}
          >
            <div className="search-field">
              <label htmlFor="plan-search">Cari paket</label>
              <input
                id="plan-search"
                name="search"
                type="search"
                maxLength={120}
                placeholder="Kode atau nama paket"
              />
            </div>
            <div className="status-field">
              <label htmlFor="plan-status">Status paket</label>
              <select id="plan-status" name="status">
                <option value="">Semua status</option>
                <option value="DRAFT">Draft</option>
                <option value="PUBLISHED">Dipublikasikan</option>
                <option value="ARCHIVED">Diarsipkan</option>
              </select>
            </div>
            <button className="button" type="submit">
              Cari paket
            </button>
          </form>
          <button
            className="icon-button"
            aria-label="Muat ulang paket"
            onClick={() => void reader.load(cursor, search, status)}
          >
            <Icon name="refresh" />
          </button>
        </div>
        {page && (
          <div className="approval-new">
            <button
              className="button"
              disabled={
                write.kind !== 'idle' || commercialState.kind !== 'idle'
              }
              onClick={() => setPanel({ kind: 'new' })}
            >
              Tambah draft paket
            </button>
          </div>
        )}
        {state.kind === 'idle' || state.kind === 'loading' ? (
          <div role="status" className="result-state">
            Memuat paket...
          </div>
        ) : !page ? (
          <div role="alert" className="result-state">
            <h2>Katalog belum dapat dimuat</h2>
            <p>Periksa akses dan koneksi.</p>
          </div>
        ) : !page.plans.length ? (
          <div className="result-state">
            <h2>Belum ada paket</h2>
            <p>Belum ada draft yang sesuai pencarian.</p>
          </div>
        ) : (
          <table className="tenant-table" aria-label="Daftar paket SaaS">
            <thead>
              <tr>
                <th>Paket</th>
                <th>Harga IDR</th>
                <th>Status / versi</th>
                <th>
                  <span className="sr-only">Detail</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {page.plans.map((p) => (
                <tr key={p.plan_id}>
                  <th scope="row">
                    <button
                      className="tenant-name"
                      onClick={() =>
                        setPanel({ kind: 'detail', id: p.plan_id })
                      }
                    >
                      {p.draft.name}
                    </button>
                    <span className="tenant-id">{p.draft.code}</span>
                  </th>
                  <td>{priceLabel(p.draft.price_rupiah)}</td>
                  <td>
                    <span className="lifecycle-chip">
                      {p.status === 'PUBLISHED' ? 'Dipublikasikan' : 'Draft'} /{' '}
                      {p.version}
                    </span>
                  </td>
                  <td>
                    <button
                      className="icon-button"
                      aria-label={`Detail paket ${p.draft.code}`}
                      onClick={() =>
                        setPanel({ kind: 'detail', id: p.plan_id })
                      }
                    >
                      <Icon name="arrow" />
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        <footer className="directory-footer">
          <p>
            {page
              ? `Diamati ${displayDate(page.observed_at)}`
              : 'Katalog tersedia saat terhubung.'}
          </p>
          <nav className="pagination" aria-label="Halaman paket">
            <button
              className="icon-button"
              aria-label="Paket sebelumnya"
              disabled={!page || cursors.length === 1}
              onClick={() => setCursors(cursors.slice(0, -1))}
            >
              <Icon name="back" />
            </button>
            <span>Halaman {cursors.length}</span>
            <button
              className="icon-button"
              aria-label="Paket berikutnya"
              disabled={!page?.next_cursor}
              onClick={() => setCursors([...cursors, page!.next_cursor!])}
            >
              <Icon name="arrow" />
            </button>
          </nav>
        </footer>
      </section>
      {page && panel && (
        <SidePanel
          title={
            panel.kind === 'detail'
              ? 'Detail paket'
              : panel.kind === 'new'
                ? 'Tambah draft paket'
                : 'Edit draft paket'
          }
          onDismiss={() => setPanel(undefined)}
        >
          {panel.kind === 'detail' ? (
            <PlanDetail
              key={panel.id}
              token={token}
              commercial={commercial}
              id={panel.id}
              onDenied={() => leave(write.intent?.operation_id)}
              onEdit={(v) => setPanel({ kind: 'edit', version: v })}
            />
          ) : (
            <PlanForm
              key={panel.kind === 'edit' ? panel.version.operation_id : 'new'}
              initial={panel.kind === 'edit' ? panel.version : undefined}
              onSave={save}
            />
          )}
        </SidePanel>
      )}
    </div>
  );
}
export function PlanCatalog() {
  const [token, setToken] = useState(''),
    [denied, setDenied] = useState(false),
    [operation, setOperation] = useState('');
  if (token)
    return (
      <AuthorizedPlans
        token={token}
        leave={(id) => {
          setToken('');
          setDenied(true);
          setOperation(id ?? '');
        }}
      />
    );
  return (
    <div className="login-shell">
      <LameCard>
        <span className="state-symbol">
          <Icon name="shield" />
        </span>
        <p className="eyebrow">Katalog platform</p>
        <h1>Akses Paket SaaS</h1>
        <p>Gunakan grant baca paket yang terpisah.</p>
        {denied && <p role="alert">Akses baca berakhir atau ditolak.</p>}
        {operation && (
          <p className="mono">
            Periksa receipt operasi {operation} setelah akses pulih.
          </p>
        )}
        <form
          className="stack credential-form"
          onSubmit={(e) => {
            e.preventDefault();
            const form = e.currentTarget,
              candidate = String(new FormData(form).get('token')).trim();
            form.reset();
            if (!validPlanToken(candidate)) {
              setDenied(true);
              return;
            }
            setDenied(false);
            setToken(candidate);
          }}
        >
          <label htmlFor="plan-reader">Kredensial baca paket</label>
          <input
            id="plan-reader"
            name="token"
            type="password"
            autoComplete="off"
            required
            maxLength={80}
          />
          <p className="form-help">
            Hanya di memori tab. Grant direktori dan trial tidak berlaku.
          </p>
          <button className="button" type="submit">
            Buka Paket SaaS
          </button>
        </form>
      </LameCard>
    </div>
  );
}
