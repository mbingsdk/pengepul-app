import { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { useSearchParams } from 'react-router-dom';
import { LameCard } from '../design-system/components';
import { Icon } from '../design-system/Icon';
import { SidePanel } from '../design-system/SidePanel';
import { displayDate } from '../tenants/format';
import { lifecycleLabels } from '../tenants/directory';
import {
  approvalScopes,
  approvalsSession,
  stateLabels,
  validApprovalToken,
  uuid,
  type ApprovalPage,
  type Intent,
  type Proposal,
  type ProposalBody,
} from './api';
import { approvalWriter, type WriteState } from './writer';
import { PreflightPanel } from './PreflightPanel';

function ProposalForm({
  business,
  revision,
  expiry,
  onSubmit,
}: {
  business: string;
  revision: string;
  expiry: string;
  onSubmit: (body: Omit<ProposalBody, 'operation_id'>) => void;
}) {
  const [preview, setPreview] = useState<Omit<ProposalBody, 'operation_id'>>();
  const [error, setError] = useState('');
  return (
    <div className="stack">
      <p className="detail-note">
        Proposal dan persetujuan belum mengubah status usaha.
      </p>
      <form
        className="stack"
        hidden={!!preview}
        onSubmit={(event) => {
          event.preventDefault();
          const form = new FormData(event.currentTarget);
          const id = String(form.get('business'));
          const expected = Number(form.get('revision'));
          const reason = String(form.get('reason')).trim();
          const end = new Date(String(form.get('expiry')));
          if (
            !uuid(id) ||
            !Number.isSafeInteger(expected) ||
            expected < 1 ||
            !reason ||
            reason.length > 500 ||
            !Number.isFinite(end.getTime()) ||
            end.getTime() <= Date.now() ||
            end.getTime() > Date.parse(expiry)
          ) {
            setError(
              'Periksa ID, revisi, alasan, dan batas waktu dalam masa akses.',
            );
            return;
          }
          setError('');
          setPreview({
            business_id: id,
            expected_revision: expected,
            target_status: String(
              form.get('target'),
            ) as Proposal['target_status'],
            reason,
            expires_at: end.toISOString(),
          });
        }}
      >
        <div>
          <label htmlFor="proposal-business">Usaha (ID)</label>
          <input
            id="proposal-business"
            name="business"
            defaultValue={business}
            required
            maxLength={36}
          />
        </div>
        <div>
          <label htmlFor="proposal-revision">Revisi yang diperiksa</label>
          <input
            id="proposal-revision"
            name="revision"
            defaultValue={revision}
            type="number"
            min="1"
            step="1"
            required
          />
        </div>
        <div>
          <label htmlFor="proposal-target">Status tujuan</label>
          <select id="proposal-target" name="target">
            <option value="ACTIVE">Aktif</option>
            <option value="SUSPENDED">Ditangguhkan</option>
            <option value="CLOSED">Ditutup</option>
          </select>
        </div>
        <div>
          <label htmlFor="proposal-reason">Alasan proposal</label>
          <textarea
            id="proposal-reason"
            name="reason"
            required
            maxLength={500}
            rows={3}
          />
        </div>
        <div>
          <label htmlFor="proposal-expiry">Batas waktu proposal</label>
          <input
            id="proposal-expiry"
            name="expiry"
            type="datetime-local"
            required
          />
          <p className="form-help">
            Sebelum {displayDate(expiry)} / waktu perangkat.
          </p>
        </div>
        {error && <p role="alert">{error}</p>}
        <button className="button" type="submit">
          Periksa proposal
        </button>
      </form>
      {preview && (
        <div className="stack">
          <h3>Periksa proposal</h3>
          <dl>
            <dt>Usaha</dt>
            <dd className="mono">{preview.business_id}</dd>
            <dt>Status tujuan</dt>
            <dd>{lifecycleLabels[preview.target_status]}</dd>
            <dt>Revisi</dt>
            <dd>{preview.expected_revision}</dd>
            <dt>Alasan</dt>
            <dd>{preview.reason}</dd>
            <dt>Berlaku sampai</dt>
            <dd>{displayDate(preview.expires_at)}</dd>
          </dl>
          <button className="button" onClick={() => onSubmit(preview)}>
            Kirim proposal
          </button>
          <button
            className="button button--secondary"
            onClick={() => setPreview(undefined)}
          >
            Ubah isian
          </button>
        </div>
      )}
    </div>
  );
}

export function ProposalEvidence({ proposal: p }: { proposal: Proposal }) {
  return (
    <div className="tenant-detail">
      <div className="detail-heading">
        <h3>{p.business_name}</h3>
        <span className="lifecycle-chip">{stateLabels[p.state]}</span>
      </div>
      <dl>
        <dt>ID proposal / operasi</dt>
        <dd className="mono">{p.id}</dd>
        <dt>ID usaha</dt>
        <dd className="mono">{p.business_id}</dd>
        <dt>Status tujuan</dt>
        <dd>{lifecycleLabels[p.target_status]}</dd>
        <dt>Revisi yang diperiksa</dt>
        <dd>{p.expected_revision}</dd>
        <dt>Pengusul</dt>
        <dd>
          {p.proposer_name}
          <br />
          <span className="mono">{p.proposer_id}</span>
        </dd>
        <dt>Alasan</dt>
        <dd>{p.reason}</dd>
        <dt>Dicatat</dt>
        <dd>{displayDate(p.recorded_at)}</dd>
        <dt>Berlaku sampai</dt>
        <dd>{displayDate(p.expires_at)}</dd>
      </dl>
      {p.decision && (
        <section>
          <h3>Keputusan tersimpan</h3>
          <dl>
            <dt>Keputusan</dt>
            <dd>
              {p.decision.kind === 'APPROVE'
                ? 'Disetujui, belum diterapkan'
                : 'Ditolak'}
            </dd>
            <dt>Approver</dt>
            <dd>
              {p.decision.principal_name}
              <br />
              <span className="mono">{p.decision.principal_id}</span>
            </dd>
            <dt>Alasan</dt>
            <dd>{p.decision.reason}</dd>
            <dt>Dicatat</dt>
            <dd>{displayDate(p.decision.recorded_at)}</dd>
            <dt>ID operasi keputusan</dt>
            <dd className="mono">{p.decision.operation_id}</dd>
          </dl>
        </section>
      )}
      <p className="detail-note">
        Tidak ada perubahan status tenant atau akses aplikasi.
      </p>
    </div>
  );
}

function ProposalDetail({
  token,
  id,
  blocked,
  onDenied,
  onSubmit,
}: {
  token: string;
  id: string;
  blocked: boolean;
  onDenied: () => void;
  onSubmit: (intent: () => Intent, identity: ApprovalPage) => void;
}) {
  const session = useMemo(() => approvalsSession(token, id), [token, id]);
  const state = useSyncExternalStore(session.subscribe, session.snapshot);
  const [choice, setChoice] = useState<'APPROVE' | 'REJECT'>();
  const [reason, setReason] = useState('');
  useEffect(() => {
    void session.load('');
    return session.clear;
  }, [session]);
  useEffect(() => {
    if (state.kind === 'denied') onDenied();
  }, [state.kind, onDenied]);
  if (state.kind === 'idle' || state.kind === 'loading')
    return <p role="status">Memuat proposal...</p>;
  if (state.kind !== 'ready')
    return (
      <div className="stack">
        <p role="alert">Proposal belum dapat dimuat.</p>
        <button
          className="button button--secondary"
          onClick={() => void session.load('')}
        >
          Muat ulang proposal
        </button>
      </div>
    );
  const page = state.page!;
  const p = page.proposals[0];
  return (
    <div className="stack">
      <ProposalEvidence proposal={p} />
      {p.decision?.kind === 'APPROVE' && (
        <PreflightPanel
          token={token}
          onDenied={onDenied}
          identity={{
            proposal_id: p.id,
            business_id: p.business_id,
            principal_id: page.principal_id,
            grant_id: page.grant_id,
            target_status: p.target_status,
          }}
        />
      )}
      {p.can_decide && !blocked ? (
        <form
          className="stack decision-form"
          onSubmit={(event) => {
            event.preventDefault();
            if (!choice || !reason.trim()) return;
            onSubmit(
              () => ({
                proposalId: p.id,
                body: {
                  operation_id: crypto.randomUUID(),
                  business_id: p.business_id,
                  decision: choice,
                  proposal_digest: p.digest,
                  reason: reason.trim(),
                },
              }),
              page,
            );
          }}
        >
          <div>
            <label htmlFor="decision-reason">Alasan keputusan</label>
            <textarea
              id="decision-reason"
              required
              rows={3}
              maxLength={500}
              value={reason}
              onChange={(e) => {
                setReason(e.target.value);
                setChoice(undefined);
              }}
            />
          </div>
          {!choice ? (
            <div className="approval-actions">
              <button
                type="button"
                className="button"
                disabled={!reason.trim()}
                onClick={() => setChoice('APPROVE')}
              >
                Setujui proposal
              </button>
              <button
                type="button"
                className="button button--secondary"
                disabled={!reason.trim()}
                onClick={() => setChoice('REJECT')}
              >
                Tolak proposal
              </button>
            </div>
          ) : (
            <>
              <p>
                {choice === 'APPROVE'
                  ? 'Catat persetujuan atas proposal ini? Status tenant tetap tidak berubah.'
                  : 'Catat penolakan final atas proposal ini?'}
              </p>
              <button className="button" type="submit">
                {choice === 'APPROVE'
                  ? 'Konfirmasi persetujuan'
                  : 'Konfirmasi penolakan'}
              </button>
              <button
                className="button button--secondary"
                type="button"
                onClick={() => setChoice(undefined)}
              >
                Kembali
              </button>
            </>
          )}
        </form>
      ) : (
        <p className="form-help">
          {p.proposer_id === page.principal_id
            ? 'Keputusan memerlukan approver dengan identitas berbeda.'
            : 'Tindakan keputusan tidak tersedia pada akses atau keadaan ini.'}
        </p>
      )}
    </div>
  );
}

export function WriteOutcome({
  state,
  onRetry,
  onRecover,
  onDone,
}: {
  state: WriteState;
  onRetry: () => void;
  onRecover: () => void;
  onDone: () => void;
}) {
  if (state.kind === 'idle') return null;
  return (
    <section
      className="write-outcome stack"
      aria-label="Status operasi"
      aria-live="polite"
    >
      <h2>
        {state.kind === 'accepted'
          ? 'Diterima server, belum diterapkan'
          : state.kind === 'sending'
            ? 'Mengirim operasi...'
            : state.kind === 'rejected'
              ? 'Operasi ditolak'
              : state.kind === 'denied'
                ? 'Akses diperlukan'
                : 'Hasil belum dapat dipastikan'}
      </h2>
      <p className="mono">ID operasi: {state.intent?.body.operation_id}</p>
      {state.receipt && (
        <p>
          Receipt {state.receipt.kind} /{' '}
          {displayDate(state.receipt.recorded_at)}. Tidak ada perubahan status
          tenant.
        </p>
      )}
      {state.error && (
        <p>
          {state.kind === 'rejected'
            ? 'Periksa proposal, revisi, masa berlaku, dan identitas approver.'
            : 'Periksa hasil atau kirim ulang operasi yang sama. Jangan membuat pengganti sebelum hasil diketahui.'}
        </p>
      )}
      {state.kind === 'unknown' && (
        <div className="approval-actions">
          <button className="button button--secondary" onClick={onRecover}>
            Periksa hasil
          </button>
          <button className="button" onClick={onRetry}>
            Kirim ulang operasi yang sama
          </button>
        </div>
      )}
      {(state.kind === 'accepted' || state.kind === 'rejected') && (
        <button className="button button--secondary" onClick={onDone}>
          Tutup hasil dan muat ulang
        </button>
      )}
    </section>
  );
}

function AuthorizedApprovals({
  token,
  leave,
}: {
  token: string;
  leave: (operationId?: string) => void;
}) {
  const session = useMemo(() => approvalsSession(token), [token]);
  const writer = useMemo(() => approvalWriter(token), [token]);
  const state = useSyncExternalStore(session.subscribe, session.snapshot);
  const write = useSyncExternalStore(writer.subscribe, writer.snapshot);
  const [cursors, setCursors] = useState(['']);
  const cursor = cursors[cursors.length - 1];
  const [business, setBusiness] = useState('');
  const [selected, setSelected] = useState<string>();
  const [create, setCreate] = useState(false);
  const [params] = useSearchParams();
  useEffect(() => {
    void session.load(cursor, business);
    return session.clear;
  }, [session, cursor, business]);
  useEffect(() => () => writer.dispose(), [writer]);
  useEffect(() => {
    if (state.kind === 'denied' || write.kind === 'denied')
      leave(write.intent?.body.operation_id);
  }, [state.kind, write.kind, write.intent, leave]);
  useEffect(() => {
    const clear = () => {
      session.clear();
      setSelected(undefined);
      setCreate(false);
    };
    const refresh = () => {
      if (!document.hidden) void session.load(cursor, business);
    };
    const visibility = () => {
      clear();
      refresh();
    };
    const interval = setInterval(() => {
      if (!selected && !create && writer.snapshot().kind === 'idle') refresh();
    }, 30000);
    document.addEventListener('visibilitychange', visibility);
    window.addEventListener('offline', clear);
    window.addEventListener('online', refresh);
    return () => {
      clearInterval(interval);
      document.removeEventListener('visibilitychange', visibility);
      window.removeEventListener('offline', clear);
      window.removeEventListener('online', refresh);
    };
  }, [session, writer, cursor, business, selected, create]);
  const submit = (factory: () => Intent, identity: ApprovalPage) => {
    writer.start(factory, identity);
    setSelected(undefined);
    setCreate(false);
  };
  const refresh = () => {
    setSelected(undefined);
    setCreate(false);
    void session.load(cursor, business);
  };
  const page = state.kind === 'ready' ? state.page : undefined;
  return (
    <div className="directory">
      <div className="page-heading">
        <div>
          <p className="eyebrow">Kontrol administratif</p>
          <h1>Persetujuan tenant</h1>
          <p>Dua identitas, satu keputusan tercatat.</p>
        </div>
        <button
          className="button button--secondary"
          onClick={() => leave(write.intent?.body.operation_id)}
        >
          Keluar
        </button>
      </div>
      <p className="approval-gate detail-note">
        Persetujuan belum menerapkan ACTIVE, SUSPENDED, atau CLOSED.
      </p>
      {page && (
        <>
          <p className="approval-role">
            {page.scope === approvalScopes.propose
              ? 'Akses pengusul / proposal Anda'
              : 'Akses approver / pemeriksaan independen'}
          </p>
          <WriteOutcome
            state={write}
            onRetry={() => void writer.retry()}
            onRecover={() => void writer.recover()}
            onDone={() => {
              writer.reset();
              refresh();
            }}
          />
        </>
      )}
      <section className="directory-card">
        <div className="directory-toolbar">
          <form
            onSubmit={(event) => {
              event.preventDefault();
              const value = String(
                new FormData(event.currentTarget).get('business') ?? '',
              ).trim();
              if (value && !uuid(value)) return;
              setBusiness(value);
              setCursors(['']);
              setSelected(undefined);
              void session.load('', value);
            }}
          >
            <div className="search-field">
              <label htmlFor="approval-filter">Filter ID usaha</label>
              <input
                id="approval-filter"
                name="business"
                placeholder="Semua usaha"
                maxLength={36}
                pattern="[0-9a-f-]{36}"
              />
            </div>
            <button className="button" type="submit">
              Cari
            </button>
          </form>
          <button
            className="icon-button"
            aria-label="Muat ulang persetujuan"
            onClick={refresh}
          >
            <Icon name="refresh" />
          </button>
        </div>
        {page && page.scope === approvalScopes.propose && (
          <div className="approval-new">
            <button
              className="button"
              disabled={write.kind !== 'idle'}
              onClick={() => setCreate(true)}
            >
              Buat proposal
            </button>
          </div>
        )}
        <div aria-live="polite" aria-busy={state.kind === 'loading'}>
          {state.kind === 'loading' || state.kind === 'idle' ? (
            <div className="result-state" role="status">
              Memuat proposal...
            </div>
          ) : !page ? (
            <div className="result-state" role="alert">
              <h2>Daftar proposal belum dapat dimuat</h2>
              <p>Periksa akses dan koneksi, lalu muat ulang.</p>
            </div>
          ) : page.proposals.length === 0 ? (
            <div className="result-state">
              <h2>Belum ada proposal</h2>
              <p>Proposal yang sesuai akses akan tampil di sini.</p>
            </div>
          ) : (
            <table
              className="tenant-table approval-table"
              aria-label="Daftar proposal"
            >
              <thead>
                <tr>
                  <th>Usaha / tujuan</th>
                  <th>Keadaan proposal</th>
                  <th className="column-date">Dicatat</th>
                  <th>
                    <span className="sr-only">Detail</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {page.proposals.map((p) => (
                  <tr key={p.id}>
                    <th scope="row">
                      <button
                        className="tenant-name"
                        onClick={() => setSelected(p.id)}
                      >
                        {p.business_name}
                      </button>
                      <span className="tenant-id">
                        {lifecycleLabels[p.target_status]} / rev.{' '}
                        {p.expected_revision}
                      </span>
                    </th>
                    <td>
                      <span className="lifecycle-chip">
                        {stateLabels[p.state]}
                      </span>
                    </td>
                    <td className="column-date">
                      {displayDate(p.recorded_at, true)}
                    </td>
                    <td className="detail-cell">
                      <button
                        className="icon-button"
                        aria-label={`Lihat proposal ${p.id}`}
                        onClick={() => setSelected(p.id)}
                      >
                        <Icon name="arrow" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
        <footer className="directory-footer">
          <p>
            {page
              ? `Diamati ${displayDate(page.observed_at)}`
              : 'Data tidak tersedia offline.'}
          </p>
          <nav className="pagination" aria-label="Halaman proposal">
            <button
              className="icon-button"
              aria-label="Proposal sebelumnya"
              disabled={!page || cursors.length === 1}
              onClick={() => setCursors(cursors.slice(0, -1))}
            >
              <Icon name="back" />
            </button>
            <span>Halaman {cursors.length}</span>
            <button
              className="icon-button"
              aria-label="Proposal berikutnya"
              disabled={!page?.next_cursor}
              onClick={() => setCursors([...cursors, page!.next_cursor!])}
            >
              <Icon name="arrow" />
            </button>
          </nav>
        </footer>
      </section>
      {page && create && (
        <SidePanel
          title="Proposal lifecycle"
          onDismiss={() => setCreate(false)}
        >
          <ProposalForm
            business={params.get('business_id') ?? ''}
            revision={params.get('revision') ?? ''}
            expiry={page.access_expires_at}
            onSubmit={(body) =>
              submit(
                () => ({
                  proposalId: '',
                  body: { operation_id: crypto.randomUUID(), ...body },
                }),
                page,
              )
            }
          />
        </SidePanel>
      )}
      {page && selected && (
        <SidePanel
          title="Rincian proposal"
          onDismiss={() => setSelected(undefined)}
        >
          <ProposalDetail
            token={token}
            id={selected}
            blocked={write.kind !== 'idle'}
            onDenied={() => leave(write.intent?.body.operation_id)}
            onSubmit={submit}
          />
        </SidePanel>
      )}
    </div>
  );
}

export function Approvals() {
  const [token, setToken] = useState('');
  const [denied, setDenied] = useState(false);
  const [unknown, setUnknown] = useState('');
  if (token)
    return (
      <AuthorizedApprovals
        token={token}
        leave={(id) => {
          setToken('');
          setDenied(true);
          setUnknown(id ?? '');
        }}
      />
    );
  return (
    <div className="login-shell">
      <LameCard>
        <span className="state-symbol">
          <Icon name="shield" />
        </span>
        <p className="eyebrow">Kontrol administratif</p>
        <h1>Akses persetujuan</h1>
        <p>Gunakan grant pengusul atau approver terpisah.</p>
        {denied && (
          <p role="alert">Sesi berakhir. Gunakan akses yang masih berlaku.</p>
        )}
        {unknown && (
          <p className="mono">
            Periksa receipt operasi {unknown} setelah akses pulih.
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
            if (!validApprovalToken(candidate)) {
              setDenied(true);
              return;
            }
            setDenied(false);
            setToken(candidate);
          }}
        >
          <label htmlFor="approval-credential">Kredensial persetujuan</label>
          <input
            id="approval-credential"
            name="credential"
            type="password"
            autoComplete="off"
            spellCheck={false}
            required
            maxLength={80}
          />
          <p className="form-help">
            Hanya di memori tab. Token direktori tidak berlaku di sini.
          </p>
          <button className="button" type="submit">
            Buka persetujuan
          </button>
        </form>
      </LameCard>
    </div>
  );
}
