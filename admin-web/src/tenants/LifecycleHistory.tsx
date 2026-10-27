import { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { historySession, type HistoryPage } from './history';
import type { ReadState } from './readSession';
import { LifecycleChip } from './DirectoryPresentation';
import { displayDate } from './format';
import { Icon } from '../design-system/Icon';

export function HistoryResult({ state }: { state: ReadState<HistoryPage> }) {
  if (state.kind === 'idle' || state.kind === 'loading')
    return <p role="status">Memuat riwayat...</p>;
  if (state.kind === 'denied')
    return <p role="alert">Akses riwayat telah berakhir.</p>;
  if (state.kind === 'error')
    return <p role="alert">Riwayat belum dapat dimuat. Coba lagi.</p>;
  const page = state.page!;
  if (!page.events.length) return <p>Tidak ada catatan berikutnya.</p>;
  return (
    <>
      <ol className="lifecycle-timeline" aria-label="Riwayat lifecycle">
        {page.events.map((event) => (
          <li key={event.revision}>
            <div className="timeline-heading">
              <LifecycleChip status={event.status} />
              <span>Revisi {event.revision}</span>
            </div>
            <p className="timeline-time">
              <time dateTime={event.recorded_at}>
                {displayDate(event.recorded_at)}
              </time>
            </p>
            <p>
              {event.origin === 'MIGRATION_000016'
                ? 'Baseline migrasi'
                : 'Usaha dibuat'}
            </p>
            <p className="timeline-note">
              Dicatat sistem. Belum ada keputusan operator.
            </p>
          </li>
        ))}
      </ol>
      <p className="timeline-observed">
        Diamati {displayDate(page.observed_at)} / waktu perangkat
      </p>
    </>
  );
}

export function LifecycleHistory({
  token,
  businessId,
  onDenied,
}: {
  token: string;
  businessId: string;
  onDenied: () => void;
}) {
  const session = useMemo(
    () => historySession(token, businessId),
    [token, businessId],
  );
  const state = useSyncExternalStore(session.subscribe, session.snapshot);
  const [cursors, setCursors] = useState(['']);
  const cursor = cursors[cursors.length - 1];
  useEffect(() => {
    void session.load(cursor);
    return session.clear;
  }, [session, cursor]);
  useEffect(() => {
    if (state.kind === 'denied') onDenied();
  }, [state.kind, onDenied]);
  return (
    <section className="lifecycle-history" aria-labelledby="history-title">
      <div className="history-heading">
        <h3 id="history-title">Riwayat lifecycle</h3>
        <button
          className="icon-button"
          aria-label="Muat ulang riwayat"
          title="Muat ulang riwayat"
          onClick={() => void session.load(cursor)}
        >
          <Icon name="refresh" />
        </button>
      </div>
      <div
        className="history-result"
        aria-live="polite"
        aria-busy={state.kind === 'loading'}
      >
        <HistoryResult state={state} />
      </div>
      <nav className="pagination" aria-label="Halaman riwayat">
        <button
          className="icon-button"
          aria-label="Riwayat sebelumnya"
          disabled={cursors.length === 1 || state.kind !== 'ready'}
          onClick={() => setCursors(cursors.slice(0, -1))}
        >
          <Icon name="back" />
        </button>
        <span>Halaman {cursors.length}</span>
        <button
          className="icon-button"
          aria-label="Riwayat berikutnya"
          disabled={!state.page?.next_cursor || state.kind !== 'ready'}
          onClick={() => setCursors([...cursors, state.page!.next_cursor!])}
        >
          <Icon name="arrow" />
        </button>
      </nav>
    </section>
  );
}
