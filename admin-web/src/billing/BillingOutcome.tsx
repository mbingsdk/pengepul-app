import { useState, useSyncExternalStore } from 'react';
import { billingWriter } from './writer';
import { validBillingToken } from './api';
import { displayDate } from '../tenants/format';
export function BillingOutcome({
  writer,
  onDone,
}: {
  writer: ReturnType<typeof billingWriter>;
  onDone: () => void;
}) {
  const state = useSyncExternalStore(writer.subscribe, writer.snapshot),
    [recovery, setRecovery] = useState('');
  if (state.kind === 'idle') return null;
  return (
    <section className="write-outcome stack" aria-label="Hasil operasi tagihan">
      <h3>
        {state.kind === 'accepted'
          ? 'Operasi tagihan diterima'
          : state.kind === 'sending'
            ? 'Mengirim operasi tagihan...'
            : state.kind === 'rejected'
              ? 'Operasi tagihan ditolak'
              : state.kind === 'denied'
                ? 'Akses tagihan diperlukan'
                : 'Hasil operasi tagihan belum diketahui'}
      </h3>
      <p className="mono">ID operasi: {state.intent?.body.operation_id}</p>
      {state.receipt && (
        <p>
          Dicatat {displayDate(state.receipt.recorded_at)}. Enforcement tetap
          OFF.
        </p>
      )}
      {state.error && (
        <p>
          {state.error === 'BILLING_STATE_CONFLICT'
            ? 'Periksa assignment, invoice yang sudah ada, atau sisa tagihan.'
            : state.kind === 'rejected'
              ? 'Periksa jumlah, bukti pembayaran unik, dan sisa tagihan.'
              : 'Periksa receipt asli sebelum membuat operasi pengganti.'}
        </p>
      )}
      {(state.kind === 'unknown' || state.kind === 'denied') && (
        <>
          <button className="button" onClick={() => void writer.recover()}>
            Periksa hasil tagihan
          </button>
          <button
            className="button button--secondary"
            onClick={() => void writer.retry()}
          >
            Kirim ulang operasi tagihan yang sama
          </button>
          <label>
            Akses pemulihan tagihan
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
            disabled={!validBillingToken(recovery)}
            onClick={() => {
              void writer.recover(recovery);
              setRecovery('');
            }}
          >
            Pulihkan dengan akses tagihan baru
          </button>
        </>
      )}
      {(state.kind === 'accepted' || state.kind === 'rejected') && (
        <button
          className="button"
          onClick={() => {
            writer.reset();
            onDone();
          }}
        >
          Selesai dan muat ulang tagihan
        </button>
      )}
    </section>
  );
}
