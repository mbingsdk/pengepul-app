import { useEffect, useState } from 'react';
import { authMessage, authRequest, type Session } from './api';
type TenantPage = {
  tenants: {
    id: string;
    name: string;
    timezone: string;
    lifecycle: { status: string };
  }[];
  next_cursor?: string;
  observed_at: string;
};
export function AccountDirectory({ session }: { session: Session }) {
  const [page, setPage] = useState<TenantPage | null>(null);
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const [search, setSearch] = useState('');
  const [query, setQuery] = useState('');
  const [cursor, setCursor] = useState('');
  useEffect(() => {
    const controller = new AbortController();
    let current = true;
    queueMicrotask(() => {
      if (current) {
        setBusy(true);
        setPage(null);
        setProblem('');
      }
    });
    authRequest<TenantPage>(
      `platform/tenants?q=${encodeURIComponent(query)}&cursor=${encodeURIComponent(cursor)}`,
      undefined,
      undefined,
      controller.signal,
    )
      .then((value) => {
        if (current) setPage(value);
      })
      .catch((e) => {
        if (current) setProblem(authMessage(e));
      })
      .finally(() => {
        if (current) setBusy(false);
      });
    return () => {
      current = false;
      controller.abort();
    };
  }, [query, cursor, session.session_id]);
  return (
    <section className="stack">
      <div className="page-heading">
        <div>
          <p className="eyebrow">Direktori</p>
          <h1>Daftar Usaha</h1>
          <p>Identitas dan status administratif.</p>
        </div>
      </div>
      <form
        className="directory-toolbar"
        onSubmit={(e) => {
          e.preventDefault();
          setCursor('');
          setQuery(search);
        }}
      >
        <label>
          Cari usaha
          <input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            maxLength={120}
          />
        </label>
        <button className="button">Cari</button>
      </form>
      {busy && <p role="status">Memuat usaha…</p>}
      {problem && <p role="alert">{problem}</p>}
      {page && (
        <>
          <div className="directory-card">
            <table className="tenant-table">
              <thead>
                <tr>
                  <th>Usaha</th>
                  <th>Zona waktu</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {page.tenants.map((t) => (
                  <tr key={t.id}>
                    <th scope="row">
                      {t.name}
                      <span className="tenant-id">{t.id}</span>
                    </th>
                    <td>{t.timezone}</td>
                    <td>
                      {t.lifecycle.status === 'UNSET'
                        ? 'Belum ditetapkan'
                        : t.lifecycle.status}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {page.tenants.length === 0 && (
              <p className="directory-note">Belum ada usaha yang sesuai.</p>
            )}
          </div>
          <div className="directory-footer">
            <button
              className="button secondary"
              disabled={!cursor}
              onClick={() => setCursor('')}
            >
              Halaman pertama
            </button>
            <button
              className="button secondary"
              disabled={!page.next_cursor}
              onClick={() => setCursor(page.next_cursor!)}
            >
              Berikutnya
            </button>
          </div>
          <p className="directory-note">
            Diamati {new Date(page.observed_at).toLocaleString('id-ID')}. Status
            usaha tidak mengaktifkan modul.
          </p>
        </>
      )}
    </section>
  );
}
