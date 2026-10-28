import { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { priceLabel, type Version } from '../plans/api';
import { displayDate } from '../tenants/format';
import {
  commercialEligible,
  publicationSession,
  validCommercialToken,
  policy,
  type Proposal,
} from './api';
import { commercialWriter } from './writer';
import { CommercialOutcome } from './CommercialOutcome';
const labels = {
  PENDING: 'Menunggu operator kedua',
  PUBLISHED: 'Dipublikasikan',
  EXPIRED: 'Kedaluwarsa',
  REVOKED: 'Grant pengusul dicabut',
  SUPERSEDED: 'Versi dipublikasikan melalui proposal lain',
};
export function PublicationPanel({
  token,
  version: v,
  writer,
  onDenied,
  onRefresh,
}: {
  token: string;
  version: Version;
  writer: ReturnType<typeof commercialWriter>;
  onDenied: () => void;
  onRefresh: () => void;
}) {
  const session = useMemo(() => publicationSession(token, v), [token, v]);
  const state = useSyncExternalStore(session.subscribe, session.snapshot),
    write = useSyncExternalStore(writer.subscribe, writer.snapshot);
  const [cursors, setCursors] = useState(['']),
    [form, setForm] = useState<'propose' | Proposal>(),
    [review, setReview] = useState<{
      credential: string;
      reason: string;
      zero: boolean;
      expires: string;
    }>(),
    [error, setError] = useState('');
  const cursor = cursors[cursors.length - 1];
  useEffect(() => {
    void session.load(cursor);
    return session.clear;
  }, [session, cursor]);
  useEffect(() => {
    if (state.kind === 'denied') onDenied();
  }, [state.kind, onDenied]);
  const refresh = () => {
    setForm(undefined);
    setReview(undefined);
    void session.load(cursor);
    onRefresh();
  };
  const zero = v.draft.price_rupiah === '0';
  return (
    <section className="stack decision-form" aria-label="Publikasi paket">
      <h3>Publikasi versi {v.version}</h3>
      <p className="detail-note">
        Dua operator independen menyetujui snapshot yang sama. Publikasi belum
        memberi akses operasional.
      </p>
      <p>
        {priceLabel(v.draft.price_rupiah)} /{' '}
        {v.draft.period
          ? `${v.draft.period.count} ${v.draft.period.unit === 'DAYS' ? 'hari' : 'bulan kalender'}`
          : 'Periode belum ditetapkan'}
      </p>
      <CommercialOutcome writer={writer} onDone={refresh} />
      {state.kind === 'ready' ? (
        <>
          <ul aria-label="Proposal publikasi">
            {state.page!.proposals.map((p) => (
              <li key={p.id}>
                <p>
                  <strong>{labels[p.state]}</strong>
                </p>
                <p className="mono">{p.id}</p>
                <p>
                  Pengusul: <span className="mono">{p.proposer_id}</span>
                </p>
                <p>{p.reason}</p>
                <p className="form-help">
                  Berlaku sampai {displayDate(p.expires_at)}
                </p>
                {p.state === 'PENDING' && write.kind === 'idle' && (
                  <button
                    className="button button--secondary"
                    onClick={() => {
                      setForm(p);
                      setReview(undefined);
                    }}
                  >
                    Review proposal {p.id}
                  </button>
                )}
              </li>
            ))}
          </ul>
          {!state.page!.proposals.length && (
            <p>Belum ada proposal publikasi.</p>
          )}
          <nav className="pagination" aria-label="Halaman proposal publikasi">
            <button
              className="button button--secondary"
              disabled={cursors.length === 1}
              onClick={() => setCursors(cursors.slice(0, -1))}
            >
              Proposal sebelumnya
            </button>
            <button
              className="button button--secondary"
              disabled={!state.page!.next_cursor}
              onClick={() => setCursors([...cursors, state.page!.next_cursor!])}
            >
              Proposal berikutnya
            </button>
          </nav>
          {v.status === 'DRAFT' &&
            write.kind === 'idle' &&
            commercialEligible(v) &&
            !form && (
              <button className="button" onClick={() => setForm('propose')}>
                Usulkan publikasi versi ini
              </button>
            )}
          {!commercialEligible(v) && (
            <p>
              Lengkapi harga, periode yang valid, fitur, dan batas
              pengguna/perangkat sebelum publikasi.
            </p>
          )}
        </>
      ) : (
        <p role={state.kind === 'error' ? 'alert' : 'status'}>
          {state.kind === 'error'
            ? 'Bukti publikasi belum dapat dimuat.'
            : 'Memuat bukti publikasi...'}
        </p>
      )}
      <button
        className="button button--secondary"
        onClick={() => {
          setForm(undefined);
          setReview(undefined);
          void session.load(cursor);
        }}
      >
        Muat ulang publikasi
      </button>
      {state.kind === 'ready' &&
        form &&
        write.kind === 'idle' &&
        (!review ? (
          <form
            className="stack"
            onSubmit={(e) => {
              e.preventDefault();
              const f = new FormData(e.currentTarget),
                credential = String(f.get('credential')).trim(),
                reason = String(f.get('reason')).trim(),
                zeroConfirmed = f.get('zero') === 'on',
                expires =
                  form === 'propose'
                    ? new Date(String(f.get('expiry')))
                    : undefined;
              if (
                !validCommercialToken(credential) ||
                !reason ||
                new TextEncoder().encode(reason).length > 500 ||
                (zero && !zeroConfirmed) ||
                (expires &&
                  (!Number.isFinite(expires.getTime()) ||
                    expires.getTime() <= Date.now()))
              ) {
                setError(
                  'Periksa akses, alasan, batas waktu, serta konfirmasi harga Rp0.',
                );
                return;
              }
              setError('');
              setReview({
                credential,
                reason,
                zero: zeroConfirmed,
                expires: expires?.toISOString() ?? '',
              });
            }}
          >
            <h4>
              {form === 'propose'
                ? 'Usulan publikasi'
                : 'Persetujuan operator kedua'}
            </h4>
            <p className="mono">Snapshot: {v.snapshot_digest}</p>
            <label>
              Alasan publikasi
              <textarea name="reason" required rows={3} maxLength={500} />
            </label>
            {form === 'propose' && (
              <label>
                Batas waktu proposal publikasi
                <input name="expiry" type="datetime-local" required />
              </label>
            )}
            {zero && (
              <label>
                <input type="checkbox" name="zero" required />
                Saya secara eksplisit menyetujui harga Rp0 untuk versi ini.
              </label>
            )}
            <label>
              Kredensial {form === 'propose' ? 'pengusul' : 'approver'}{' '}
              publikasi
              <input
                name="credential"
                type="password"
                required
                autoComplete="off"
                maxLength={80}
              />
            </label>
            {error && <p role="alert">{error}</p>}
            <button type="submit" className="button">
              Periksa{' '}
              {form === 'propose'
                ? 'usulan publikasi'
                : 'persetujuan publikasi'}
            </button>
            <button
              type="button"
              className="button button--secondary"
              onClick={() => setForm(undefined)}
            >
              Batal publikasi
            </button>
          </form>
        ) : (
          <div className="stack">
            <h4>
              Konfirmasi {form === 'propose' ? 'usulan' : 'persetujuan'}{' '}
              publikasi
            </h4>
            <p>
              {v.draft.name} / versi {v.version} /{' '}
              {priceLabel(v.draft.price_rupiah)}
            </p>
            <p>{review.reason}</p>
            {zero && (
              <p>Harga Rp0 disetujui secara eksplisit oleh operator ini.</p>
            )}
            <p>
              Kebijakan {policy}. Snapshot dan entitlement tetap:{' '}
              <span className="mono">{v.snapshot_digest}</span>
            </p>
            <button
              className="button"
              onClick={() => {
                const approval = form !== 'propose';
                writer.start(review.credential, () => ({
                  kind: approval ? 'PUBLISH' : 'PROPOSE',
                  path: approval
                    ? `/api/v1/platform/publication-proposals/${form.id}/approve`
                    : '/api/v1/platform/publication-proposals',
                  plan_id: v.plan_id,
                  version: v.version,
                  snapshot_digest: v.snapshot_digest,
                  ...(approval ? { proposal_id: form.id } : {}),
                  body: {
                    operation_id: crypto.randomUUID(),
                    snapshot_digest: v.snapshot_digest,
                    policy,
                    zero_price_confirmed: review.zero,
                    reason: review.reason,
                    ...(!approval
                      ? {
                          plan_id: v.plan_id,
                          version: v.version,
                          expires_at: review.expires,
                        }
                      : {}),
                  },
                }));
                setForm(undefined);
                setReview(undefined);
              }}
            >
              {form === 'propose'
                ? 'Kirim usulan publikasi'
                : 'Setujui dan publikasikan versi'}
            </button>
            <button
              className="button button--secondary"
              onClick={() => setReview(undefined)}
            >
              Kembali ke review publikasi
            </button>
          </div>
        ))}
    </section>
  );
}
