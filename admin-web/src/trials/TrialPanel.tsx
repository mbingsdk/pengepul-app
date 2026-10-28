import { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { displayDate } from '../tenants/format';
import {
  trialLabels,
  trialSession,
  validTrialToken,
  type TrialPage,
} from './api';
import { trialWriter } from './writer';

export function TrialHistory({ page }: { page: TrialPage }) {
  return (
    <div className="stack">
      <p>
        <span className="lifecycle-chip">{trialLabels[page.status]}</span>
      </p>
      <p className="form-help">Diamati {displayDate(page.observed_at)}.</p>
      {page.history.map((event) => (
        <details key={event.operation_id} open>
          <summary>Riwayat trial</summary>
          <dl>
            <dt>Dimulai</dt>
            <dd>{displayDate(event.started_at)}</dd>
            <dt>Berakhir</dt>
            <dd>{displayDate(event.ends_at)}</dd>
            <dt>Durasi</dt>
            <dd>{event.duration_days} hari (24 jam per hari)</dd>
            <dt>Alasan</dt>
            <dd>{event.reason}</dd>
            <dt>Operator</dt>
            <dd className="mono">{event.principal_id}</dd>
            <dt>ID operasi</dt>
            <dd className="mono">{event.operation_id}</dd>
          </dl>
        </details>
      ))}
    </div>
  );
}
export function TrialPanel({
  readerToken,
  businessId,
  writer,
  onDenied,
}: {
  readerToken: string;
  businessId: string;
  writer: ReturnType<typeof trialWriter>;
  onDenied: () => void;
}) {
  const session = useMemo(
    () => trialSession(readerToken, businessId),
    [readerToken, businessId],
  );
  const state = useSyncExternalStore(session.subscribe, session.snapshot),
    write = useSyncExternalStore(writer.subscribe, writer.snapshot);
  const [preview, setPreview] = useState<{
      token: string;
      days: number;
      reason: string;
    }>(),
    [error, setError] = useState(''),
    [recovery, setRecovery] = useState('');
  useEffect(() => {
    void session.load();
    return session.clear;
  }, [session]);
  useEffect(() => {
    if (state.kind === 'denied') onDenied();
  }, [state.kind, onDenied]);
  // Derive refresh delay from server timestamps, not the workstation wall clock.
  useEffect(() => {
    if (state.kind !== 'ready' || preview || write.kind !== 'idle') return;
    const page = state.page!;
    const end = page.history[0]?.ends_at;
    const delay =
      page.status === 'ACTIVE' && end
        ? Math.max(
            50,
            Math.min(
              30000,
              Date.parse(end) - Date.parse(page.observed_at) + 50,
            ),
          )
        : 30000;
    const timer = setTimeout(() => void session.load(), delay);
    return () => clearTimeout(timer);
  }, [session, state, preview, write.kind]);
  const page = state.kind === 'ready' ? state.page : undefined;
  const isOwn = write.intent?.business_id === businessId;
  return (
    <section className="stack decision-form" aria-label="Trial usaha">
      <h3>Trial SaaS</h3>
      <p className="detail-note">
        Pencatatan trial tidak mengubah akses usaha. Trial berakhir tanpa
        pemblokiran otomatis.
      </p>
      {page ? (
        <TrialHistory page={page} />
      ) : state.kind === 'loading' || state.kind === 'idle' ? (
        <p role="status">Memuat trial...</p>
      ) : (
        <p role="alert">
          Trial belum dapat dimuat. Status tidak dapat dipastikan.
        </p>
      )}
      <button
        className="button button--secondary"
        disabled={state.kind === 'loading'}
        onClick={() => {
          setPreview(undefined);
          void session.load();
        }}
      >
        Muat ulang trial
      </button>
      {write.kind !== 'idle' && (
        <div className="write-outcome stack" aria-live="polite">
          <h3>
            {write.kind === 'accepted'
              ? 'Trial tercatat di server'
              : write.kind === 'sending'
                ? 'Mengirim permintaan trial...'
                : write.kind === 'rejected'
                  ? 'Permintaan trial ditolak'
                  : write.kind === 'denied'
                    ? 'Akses mulai trial diperlukan'
                    : 'Hasil trial belum diketahui'}
          </h3>
          <p className="mono">ID operasi: {write.intent?.operation_id}</p>
          {!isOwn && (
            <p>
              Operasi ini milik usaha lain. Selesaikan pemeriksaan hasil sebelum
              memulai trial baru.
            </p>
          )}
          {write.receipt && (
            <p>
              Mulai {displayDate(write.receipt.started_at)}, akhir{' '}
              {displayDate(write.receipt.ends_at)}. Muat ulang status untuk
              melihat kondisi saat ini.
            </p>
          )}
          {(write.kind === 'unknown' || write.kind === 'denied') && (
            <>
              <p>
                Periksa receipt atau kirim ulang ID yang sama. Jangan membuat
                pengganti saat hasil belum diketahui.
              </p>
              <div className="stack">
                <button
                  className="button"
                  onClick={() => void writer.recover()}
                >
                  Periksa hasil trial
                </button>
                {write.kind === 'unknown' && (
                  <button
                    className="button button--secondary"
                    onClick={() => void writer.retry()}
                  >
                    Kirim ulang trial yang sama
                  </button>
                )}
                <label htmlFor="trial-recovery">
                  Kredensial pemulihan trial
                </label>
                <input
                  id="trial-recovery"
                  type="password"
                  autoComplete="off"
                  value={recovery}
                  onChange={(e) => setRecovery(e.target.value)}
                  maxLength={80}
                />
                <button
                  className="button button--secondary"
                  disabled={!validTrialToken(recovery)}
                  onClick={() => {
                    void writer.recover(recovery);
                    setRecovery('');
                  }}
                >
                  Pulihkan dengan akses baru
                </button>
              </div>
            </>
          )}
          {(write.kind === 'accepted' || write.kind === 'rejected') && (
            <button
              className="button"
              onClick={() => {
                writer.reset();
                void session.load();
              }}
            >
              Selesai dan muat ulang trial
            </button>
          )}
        </div>
      )}
      {page?.status === 'NOT_STARTED' &&
        write.kind === 'idle' &&
        (!preview ? (
          <form
            className="stack"
            onSubmit={(e) => {
              e.preventDefault();
              const form = e.currentTarget,
                data = new FormData(form);
              const token = String(data.get('token')).trim(),
                days = Number(data.get('days')),
                reason = String(data.get('reason')).trim();
              if (
                !validTrialToken(token) ||
                !Number.isSafeInteger(days) ||
                days < 1 ||
                days > 90 ||
                !reason ||
                new TextEncoder().encode(reason).length > 500 ||
                Array.from(reason).some((c) => {
                  const code = c.codePointAt(0)!;
                  return code < 32 || (code >= 127 && code <= 159);
                })
              ) {
                setError('Periksa akses trial, durasi 1–90 hari, dan alasan.');
                return;
              }
              setError('');
              setPreview({ token, days, reason });
              form.reset();
            }}
          >
            <label htmlFor="trial-token">Kredensial mulai trial</label>
            <input
              id="trial-token"
              name="token"
              type="password"
              autoComplete="off"
              required
              maxLength={80}
            />
            <p className="form-help">
              Grant trial terpisah; akses direktori tidak dapat memulai trial.
            </p>
            <label htmlFor="trial-days">Durasi trial (hari)</label>
            <input
              id="trial-days"
              name="days"
              type="number"
              min="1"
              max="90"
              step="1"
              required
              inputMode="numeric"
            />
            <label htmlFor="trial-reason">Alasan mulai trial</label>
            <textarea
              id="trial-reason"
              name="reason"
              rows={3}
              maxLength={500}
              required
            />
            {error && <p role="alert">{error}</p>}
            <button className="button" type="submit">
              Periksa mulai trial
            </button>
          </form>
        ) : (
          <div className="stack">
            <h3>Konfirmasi mulai trial</h3>
            <p>
              Satu trial untuk usaha ini, selama {preview.days} hari. Periode
              dimulai saat diterima server dan tidak dapat diperpanjang di sini.
            </p>
            <p>{preview.reason}</p>
            <p>Tidak mengaktifkan akses modul atau paket berbayar.</p>
            <button
              className="button"
              onClick={() => {
                writer.start(preview.token, () => ({
                  business_id: businessId,
                  operation_id: crypto.randomUUID(),
                  duration_days: preview.days,
                  reason: preview.reason,
                }));
                setPreview(undefined);
              }}
            >
              Mulai trial sekarang
            </button>
            <button
              className="button button--secondary"
              onClick={() => setPreview(undefined)}
            >
              Kembali ke isian
            </button>
          </div>
        ))}
    </section>
  );
}
