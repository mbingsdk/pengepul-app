import { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { priceLabel, type Version } from '../plans/api';
import { displayDate } from '../tenants/format';
import { commercialWriter } from './writer';
import { CommercialOutcome } from './CommercialOutcome';
import {
  publicationSession,
  subscriptionSession,
  validCommercialToken,
  type SubscriptionPage,
} from './api';
const labels = {
  NOT_ASSIGNED: 'Belum terdaftar',
  ACTIVE: 'Subscription berjalan',
  EXPIRED: 'Subscription berakhir',
  UNKNOWN: 'Status belum diketahui',
};
export function SubscriptionEvidence({ page }: { page: SubscriptionPage }) {
  return (
    <div className="stack">
      <span className="lifecycle-chip">{labels[page.status]}</span>
      <p className="form-help">Diamati {displayDate(page.observed_at)}.</p>
      {page.history.map((r) => (
        <details key={r.operation_id} open>
          <summary>Riwayat subscription</summary>
          <dl>
            <dt>Paket / versi</dt>
            <dd>
              {page.offer!.draft.name} / {r.version}
            </dd>
            <dt>Harga pada snapshot</dt>
            <dd>{priceLabel(page.offer!.draft.price_rupiah)}</dd>
            <dt>Mulai server</dt>
            <dd>{displayDate(r.started_at!)}</dd>
            <dt>Akhir server</dt>
            <dd>{displayDate(r.ends_at!)}</dd>
            <dt>ID operasi</dt>
            <dd className="mono">{r.operation_id}</dd>
            <dt>ID publikasi</dt>
            <dd className="mono">{r.publication_id}</dd>
            <dt>Digest snapshot</dt>
            <dd className="mono">{r.snapshot_digest}</dd>
          </dl>
        </details>
      ))}
    </div>
  );
}
function PublishedChoices({
  token,
  onSelect,
  onUnavailable,
}: {
  token: string;
  onSelect: (v: Version) => void;
  onUnavailable: () => void;
}) {
  const session = useMemo(() => publicationSession(token), [token]),
    state = useSyncExternalStore(session.subscribe, session.snapshot);
  const [cursors, setCursors] = useState(['']);
  const cursor = cursors[cursors.length - 1];
  useEffect(() => {
    void session.load(cursor);
    onUnavailable();
    return session.clear;
  }, [session, cursor, onUnavailable]);
  useEffect(() => {
    if (state.kind !== 'ready') onUnavailable();
  }, [state.kind, onUnavailable]);
  return (
    <div className="stack">
      <h4>Versi paket terpublikasi</h4>
      {state.kind === 'ready' ? (
        <>
          <p className="form-help">
            Pilih versi secara eksplisit; draft terbaru tidak mengganti
            penawaran ini.
          </p>
          <ul>
            {state.page!.offers.map((v) => (
              <li key={v.publication!.operation_id}>
                <button className="tenant-name" onClick={() => onSelect(v)}>
                  Pilih {v.draft.code} versi {v.version}
                </button>
                <p>
                  {v.draft.name} / {priceLabel(v.draft.price_rupiah)}
                </p>
              </li>
            ))}
          </ul>
          {!state.page!.offers.length && (
            <p>Belum ada versi paket terpublikasi.</p>
          )}
          <nav className="pagination" aria-label="Halaman penawaran">
            <button
              className="button button--secondary"
              disabled={cursors.length === 1}
              onClick={() => setCursors(cursors.slice(0, -1))}
            >
              Penawaran sebelumnya
            </button>
            <button
              className="button button--secondary"
              disabled={!state.page!.next_cursor}
              onClick={() => setCursors([...cursors, state.page!.next_cursor!])}
            >
              Penawaran berikutnya
            </button>
          </nav>
        </>
      ) : (
        <p
          role={
            state.kind === 'error' || state.kind === 'denied'
              ? 'alert'
              : 'status'
          }
        >
          {state.kind === 'denied'
            ? 'Akses baca paket diperlukan.'
            : state.kind === 'error'
              ? 'Penawaran belum dapat dimuat.'
              : 'Memuat penawaran...'}
        </p>
      )}
      <button
        className="button button--secondary"
        onClick={() => {
          onUnavailable();
          void session.load(cursor);
        }}
      >
        Muat ulang penawaran
      </button>
    </div>
  );
}
export function SubscriptionPanel({
  readerToken,
  businessId,
  writer,
  onDenied,
}: {
  readerToken: string;
  businessId: string;
  writer: ReturnType<typeof commercialWriter>;
  onDenied: () => void;
}) {
  const session = useMemo(
      () => subscriptionSession(readerToken, businessId),
      [readerToken, businessId],
    ),
    state = useSyncExternalStore(session.subscribe, session.snapshot),
    write = useSyncExternalStore(writer.subscribe, writer.snapshot);
  const [catalogToken, setCatalogToken] = useState(''),
    [offer, setOffer] = useState<Version>(),
    [review, setReview] = useState<{ credential: string; reason: string }>(),
    [error, setError] = useState('');
  useEffect(() => {
    void session.load();
    return session.clear;
  }, [session]);
  useEffect(() => {
    if (state.kind === 'denied') onDenied();
  }, [state.kind, onDenied]);
  useEffect(() => {
    if (state.kind !== 'ready' || review || write.kind !== 'idle') return;
    const end = state.page!.history[0]?.ends_at;
    const delay =
      state.page!.status === 'ACTIVE' && end
        ? Math.max(
            50,
            Math.min(
              30000,
              Date.parse(end) - Date.parse(state.page!.observed_at) + 50,
            ),
          )
        : 30000;
    const timer = setTimeout(() => void session.load(), delay);
    return () => clearTimeout(timer);
  }, [state, review, write.kind, session]);
  const page = state.kind === 'ready' ? state.page : undefined;
  const clearSelection = useMemo(
    () => () => {
      setOffer(undefined);
      setReview(undefined);
    },
    [],
  );
  return (
    <section className="stack decision-form" aria-label="Subscription usaha">
      <h3>Subscription SaaS</h3>
      <p className="detail-note">
        Pendaftaran awal saja. Enforcement OFF; trial, lifecycle dan akses modul
        tidak berubah.
      </p>
      {page ? (
        <SubscriptionEvidence page={page} />
      ) : (
        <p role={state.kind === 'error' ? 'alert' : 'status'}>
          {state.kind === 'error'
            ? 'Subscription belum dapat dimuat.'
            : 'Memuat subscription...'}
        </p>
      )}
      <CommercialOutcome
        writer={writer}
        onDone={() => {
          clearSelection();
          void session.load();
        }}
      />
      <button
        className="button button--secondary"
        onClick={() => {
          clearSelection();
          void session.load();
        }}
      >
        Muat ulang subscription
      </button>
      {page?.status === 'NOT_ASSIGNED' && write.kind === 'idle' && (
        <div className="stack">
          <form
            className="stack"
            onSubmit={(e) => {
              e.preventDefault();
              const f = e.currentTarget;
              setCatalogToken(String(new FormData(f).get('catalog')).trim());
              clearSelection();
              f.reset();
            }}
          >
            <label>
              Akses baca paket terpublikasi
              <input
                name="catalog"
                type="password"
                autoComplete="off"
                required
                maxLength={80}
              />
            </label>
            <button className="button button--secondary" type="submit">
              Buka penawaran terpublikasi
            </button>
          </form>
          {catalogToken && (
            <PublishedChoices
              token={catalogToken}
              onSelect={(v) => {
                setOffer(v);
                setReview(undefined);
              }}
              onUnavailable={clearSelection}
            />
          )}
          {offer &&
            (!review ? (
              <form
                className="stack"
                onSubmit={(e) => {
                  e.preventDefault();
                  const f = new FormData(e.currentTarget),
                    credential = String(f.get('credential')).trim(),
                    reason = String(f.get('reason')).trim();
                  if (
                    !validCommercialToken(credential) ||
                    !reason ||
                    new TextEncoder().encode(reason).length > 500
                  ) {
                    setError('Periksa grant assignment dan alasan.');
                    return;
                  }
                  setError('');
                  setReview({ credential, reason });
                }}
              >
                <h4>Pendaftaran subscription awal</h4>
                <p>
                  {offer.draft.name} / versi {offer.version} /{' '}
                  {priceLabel(offer.draft.price_rupiah)}
                </p>
                <label>
                  Alasan assignment subscription
                  <textarea name="reason" required rows={3} maxLength={500} />
                </label>
                <label>
                  Kredensial assignment subscription
                  <input
                    name="credential"
                    type="password"
                    autoComplete="off"
                    required
                    maxLength={80}
                  />
                </label>
                {error && <p role="alert">{error}</p>}
                <button className="button" type="submit">
                  Periksa assignment subscription
                </button>
              </form>
            ) : (
              <div className="stack">
                <h4>Konfirmasi subscription awal</h4>
                <p>
                  {offer.draft.name} / versi {offer.version} /{' '}
                  {priceLabel(offer.draft.price_rupiah)}
                </p>
                <p>
                  Periode {offer.draft.period!.count}{' '}
                  {offer.draft.period!.unit === 'DAYS'
                    ? 'hari UTC'
                    : 'bulan kalender UTC, dengan penyesuaian akhir bulan'}
                  . Mulai saat diterima server.
                </p>
                <p>{review.reason}</p>
                <p>
                  Satu assignment sepanjang umur usaha; tanpa tagihan atau
                  aktivasi operasional.
                </p>
                <button
                  className="button"
                  onClick={() => {
                    writer.start(review.credential, () => ({
                      kind: 'ASSIGN',
                      path: `/api/v1/platform/tenants/${businessId}/subscription`,
                      plan_id: offer.plan_id,
                      version: offer.version,
                      snapshot_digest: offer.snapshot_digest,
                      business_id: businessId,
                      publication_id: offer.publication!.operation_id,
                      body: {
                        operation_id: crypto.randomUUID(),
                        plan_id: offer.plan_id,
                        version: offer.version,
                        publication_id: offer.publication!.operation_id,
                        snapshot_digest: offer.snapshot_digest,
                        reason: review.reason,
                      },
                    }));
                    setReview(undefined);
                    setOffer(undefined);
                  }}
                >
                  Daftarkan subscription awal
                </button>
                <button
                  className="button button--secondary"
                  onClick={() => setReview(undefined)}
                >
                  Kembali ke review subscription
                </button>
              </div>
            ))}
        </div>
      )}
    </section>
  );
}
