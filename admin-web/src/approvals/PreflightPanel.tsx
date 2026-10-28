import { useEffect, useMemo, useSyncExternalStore } from 'react';
import { displayDate } from '../tenants/format';
import {
  preflightLabels,
  preflightSession,
  type PreflightIdentity,
  type PreflightReport,
} from './preflight';

const statusLabels = {
  PASS: 'Terverifikasi',
  BLOCKED: 'Terhalang',
  UNKNOWN: 'Belum terverifikasi',
};
export function PreflightEvidence({ report }: { report: PreflightReport }) {
  return (
    <div className="stack">
      <p>
        <strong>Belum dapat diterapkan</strong>
      </p>
      <p className="form-help">
        Diamati {displayDate(report.observed_at)}. Hasil ini bukan izin mengubah
        akses usaha.
      </p>
      <ul>
        {report.checks
          .filter((c) => c.status !== 'PASS')
          .map((c) => (
            <li key={c.code}>
              {preflightLabels[c.code]} — {statusLabels[c.status]}
            </li>
          ))}
      </ul>
      <details>
        <summary>Rincian pemeriksaan</summary>
        <dl>
          {report.checks.map((c) => (
            <div key={c.code}>
              <dt>{preflightLabels[c.code]}</dt>
              <dd>{statusLabels[c.status]}</dd>
            </div>
          ))}
        </dl>
      </details>
    </div>
  );
}
export function PreflightPanel({
  token,
  identity,
  onDenied,
}: {
  token: string;
  identity: PreflightIdentity;
  onDenied: () => void;
}) {
  const { proposal_id, business_id, principal_id, grant_id, target_status } =
    identity;
  const session = useMemo(
    () =>
      preflightSession(token, {
        proposal_id,
        business_id,
        principal_id,
        grant_id,
        target_status,
      }),
    [token, proposal_id, business_id, principal_id, grant_id, target_status],
  );
  const state = useSyncExternalStore(session.subscribe, session.snapshot);
  useEffect(() => {
    void session.load();
    return session.clear;
  }, [session]);
  useEffect(() => {
    if (state.kind === 'denied') onDenied();
  }, [state.kind, onDenied]);
  return (
    <section
      className="stack decision-form"
      aria-label="Pemeriksaan kesiapan lifecycle"
    >
      <h3>Pemeriksaan kesiapan</h3>
      {state.kind === 'ready' && state.page ? (
        <PreflightEvidence report={state.page} />
      ) : state.kind === 'idle' || state.kind === 'loading' ? (
        <p role="status">Memeriksa bukti persetujuan...</p>
      ) : (
        <p role="alert">
          Pemeriksaan belum tersedia. Kesiapan tidak dapat dipastikan.
        </p>
      )}
      <button
        className="button button--secondary"
        disabled={state.kind === 'loading'}
        onClick={() => void session.load()}
      >
        Periksa ulang kesiapan
      </button>
    </section>
  );
}
