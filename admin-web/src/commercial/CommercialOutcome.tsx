import { useState, useSyncExternalStore } from 'react';
import { commercialWriter } from './writer';
import { validCommercialToken } from './api';
import { displayDate } from '../tenants/format';
export function CommercialOutcome({
  writer,
  onDone,
}: {
  writer: ReturnType<typeof commercialWriter>;
  onDone: () => void;
}) {
  const state = useSyncExternalStore(writer.subscribe, writer.snapshot),
    [recovery, setRecovery] = useState('');
  if (state.kind === 'idle') return null;
  return (
    <section
      className="write-outcome stack"
      aria-label="Hasil operasi komersial"
    >
      <h3>
        {state.kind === 'accepted'
          ? 'Operasi komersial diterima'
          : state.kind === 'sending'
            ? 'Mengirim operasi komersial...'
            : state.kind === 'rejected'
              ? 'Operasi komersial ditolak'
              : state.kind === 'denied'
                ? 'Akses komersial diperlukan'
                : 'Hasil operasi komersial belum diketahui'}
      </h3>
      <p className="mono">ID operasi: {state.intent?.body.operation_id}</p>
      {state.receipt && (
        <p>
          Dicatat {displayDate(state.receipt.recorded_at)}. Enforcement tetap
          OFF.
        </p>
      )}
      {state.receipt?.started_at && (
        <p>
          Periode {displayDate(state.receipt.started_at)} sampai{' '}
          {displayDate(state.receipt.ends_at!)}.
        </p>
      )}
      {state.error && (
        <p>
          {state.error === 'INDEPENDENT_OPERATOR_REQUIRED'
            ? 'Approver harus memiliki identitas berbeda dari pengusul.'
            : state.kind === 'rejected'
              ? 'Periksa snapshot, persetujuan, masa berlaku, dan pendaftaran sebelumnya.'
              : 'Periksa receipt asli sebelum membuat operasi pengganti.'}
        </p>
      )}
      {(state.kind === 'unknown' || state.kind === 'denied') && (
        <>
          <button className="button" onClick={() => void writer.recover()}>
            Periksa hasil komersial
          </button>
          <button
            className="button button--secondary"
            onClick={() => void writer.retry()}
          >
            Kirim ulang operasi komersial yang sama
          </button>
          <label>
            Akses pemulihan komersial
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
            disabled={!validCommercialToken(recovery)}
            onClick={() => {
              void writer.recover(recovery);
              setRecovery('');
            }}
          >
            Pulihkan dengan akses komersial baru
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
          Selesai dan muat ulang komersial
        </button>
      )}
    </section>
  );
}
