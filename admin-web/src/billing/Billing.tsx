import { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { LameCard } from '../design-system/components';
import { Icon } from '../design-system/Icon';
import { SidePanel } from '../design-system/SidePanel';
import { decimal, priceLabel } from '../plans/api';
import { displayDate } from '../tenants/format';
import {
  billingSession,
  methodLabel,
  statusLabel,
  validBillingToken,
  type Candidate,
  type Invoice,
} from './api';
import { billingWriter } from './writer';
import { BillingOutcome } from './BillingOutcome';
type Writer = ReturnType<typeof billingWriter>;

export function InvoicePrint({
  invoice: i,
  observed,
}: {
  invoice: Invoice;
  observed: string;
}) {
  return (
    <section className="invoice-print stack" aria-label="Invoice internal">
      <p className="eyebrow">Lame · Invoice SaaS internal</p>
      <h2>{i.reference}</h2>
      <p>
        <strong>Bukan faktur pajak.</strong> Pencatatan manual, bukan bukti
        verifikasi bank.
      </p>
      <dl>
        <dt>Usaha</dt>
        <dd>{i.business_name}</dd>
        <dt>Paket / versi</dt>
        <dd>
          {i.plan_name} / {i.version}
        </dd>
        <dt>Periode subscription</dt>
        <dd>
          {displayDate(i.started_at)} – {displayDate(i.ends_at)}
        </dd>
        <dt>Diterbitkan</dt>
        <dd>{displayDate(i.issued_at)}</dd>
        <dt>Nilai invoice</dt>
        <dd>{priceLabel(i.amount_rupiah)}</dd>
        <dt>Pembayaran tercatat</dt>
        <dd>{priceLabel(i.paid_rupiah)}</dd>
        <dt>Sisa tagihan</dt>
        <dd>{priceLabel(i.outstanding_rupiah)}</dd>
        <dt>Status</dt>
        <dd>
          {statusLabel[i.status]}
          {i.amount_rupiah === '0' ? ' · Rp0, tanpa pembayaran' : ''}
        </dd>
      </dl>
      <p>
        Diamati {displayDate(observed)}. Status pembayaran terakhir diketahui
        saat dimuat.
      </p>
      <details>
        <summary>Referensi audit invoice</summary>
        <dl className="mono">
          <dt>Usaha</dt>
          <dd>{i.business_id}</dd>
          <dt>Assignment</dt>
          <dd>{i.subscription_id}</dd>
          <dt>Publikasi</dt>
          <dd>{i.publication_id}</dd>
          <dt>Snapshot</dt>
          <dd>{i.snapshot_digest}</dd>
          <dt>Pencatat</dt>
          <dd>{i.principal_id}</dd>
          <dt>Alasan</dt>
          <dd>{i.reason}</dd>
        </dl>
      </details>
    </section>
  );
}
function ReadMessage({ kind }: { kind: string }) {
  return (
    <p role={kind === 'error' || kind === 'denied' ? 'alert' : 'status'}>
      {kind === 'denied'
        ? 'Akses tagihan berakhir atau ditolak.'
        : kind === 'error'
          ? 'Tagihan gagal dimuat. Coba muat ulang.'
          : 'Memuat tagihan...'}
    </p>
  );
}
function IssuePanel({
  token,
  writer,
  onDenied,
}: {
  token: string;
  writer: Writer;
  onDenied: () => void;
}) {
  const reader = useMemo(() => billingSession(token, undefined, true), [token]);
  const state = useSyncExternalStore(reader.subscribe, reader.snapshot),
    write = useSyncExternalStore(writer.subscribe, writer.snapshot);
  const [cursors, setCursors] = useState(['']),
    [review, setReview] = useState<{
      candidate: Candidate;
      credential: string;
      reason: string;
    }>();
  const cursor = cursors[cursors.length - 1];
  useEffect(() => {
    void reader.load(cursor);
    return reader.clear;
  }, [reader, cursor]);
  useEffect(() => {
    if (state.kind === 'denied') onDenied();
  }, [state.kind, onDenied]);
  return (
    <div className="stack">
      <p className="detail-note">
        Satu invoice awal per assignment. Tidak menagih otomatis dan tidak
        mengubah akses usaha.
      </p>
      <BillingOutcome
        writer={writer}
        onDone={() => {
          setReview(undefined);
          void reader.load(cursor);
        }}
      />
      {state.kind !== 'ready' ? (
        <ReadMessage kind={state.kind} />
      ) : write.kind !== 'idle' ? null : review ? (
        <section className="stack decision-form">
          <h3>Review penerbitan invoice</h3>
          <p>
            {review.candidate.business_name} · {review.candidate.plan_name} /
            versi {review.candidate.version}
          </p>
          <p>{priceLabel(review.candidate.amount_rupiah)}</p>
          <p>
            Periode {displayDate(review.candidate.started_at)} –{' '}
            {displayDate(review.candidate.ends_at)}
          </p>
          <p>{review.reason}</p>
          <p>
            Invoice internal, bukan faktur pajak. Tidak ada pembayaran yang
            dibuat.
          </p>
          <button
            className="button"
            onClick={() => {
              const r = review;
              writer.start(r.credential, () => {
                const id = crypto.randomUUID();
                return {
                  kind: 'ISSUE',
                  path: '/api/v1/platform/invoices',
                  business_id: r.candidate.business_id,
                  invoice_id: id,
                  subscription_id: r.candidate.subscription_id,
                  amount_rupiah: r.candidate.amount_rupiah,
                  body: {
                    operation_id: id,
                    business_id: r.candidate.business_id,
                    subscription_id: r.candidate.subscription_id,
                    reason: r.reason,
                  },
                };
              });
              setReview(undefined);
            }}
          >
            Konfirmasi terbitkan invoice
          </button>
          <button
            className="button button--secondary"
            onClick={() => setReview(undefined)}
          >
            Kembali
          </button>
        </section>
      ) : (
        <>
          {state.page!.candidates.length === 0 ? (
            <p>Belum ada assignment yang dapat ditagih.</p>
          ) : (
            <form
              className="stack credential-form"
              onSubmit={(e) => {
                e.preventDefault();
                const f = new FormData(e.currentTarget),
                  candidate = state.page!.candidates.find(
                    (c) => c.subscription_id === f.get('assignment'),
                  ),
                  credential = String(f.get('credential')).trim(),
                  reason = String(f.get('reason')).trim();
                if (!candidate || !validBillingToken(credential) || !reason)
                  return;
                setReview({ candidate, credential, reason });
                e.currentTarget.reset();
              }}
            >
              <label>
                Assignment subscription
                <select
                  aria-label="Assignment subscription"
                  name="assignment"
                  required
                  defaultValue=""
                >
                  <option value="" disabled>
                    Pilih assignment
                  </option>
                  {state.page!.candidates.map((c) => (
                    <option key={c.subscription_id} value={c.subscription_id}>
                      {c.business_name} · {c.plan_name} v{c.version} ·{' '}
                      {priceLabel(c.amount_rupiah)}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                Alasan penerbitan
                <textarea name="reason" required maxLength={500} />
              </label>
              <label>
                Kredensial penerbit invoice
                <input
                  name="credential"
                  type="password"
                  autoComplete="off"
                  required
                  maxLength={80}
                />
              </label>
              <button className="button">Review invoice</button>
            </form>
          )}
          <div className="pagination">
            <button
              className="button button--secondary"
              disabled={cursors.length === 1}
              onClick={() => setCursors((c) => c.slice(0, -1))}
            >
              Assignment sebelumnya
            </button>
            <button
              className="button button--secondary"
              disabled={!state.page!.next_cursor}
              onClick={() =>
                setCursors((c) => [...c, state.page!.next_cursor!])
              }
            >
              Assignment berikutnya
            </button>
          </div>
        </>
      )}
      <button
        className="button button--secondary"
        onClick={() => {
          setReview(undefined);
          void reader.load(cursor);
        }}
      >
        Muat ulang assignment
      </button>
    </div>
  );
}
function PaymentForm({
  invoice: i,
  writer,
}: {
  invoice: Invoice;
  writer: Writer;
}) {
  const [review, setReview] = useState<{
      amount: string;
      method: keyof typeof methodLabel;
      proof: string;
      reason: string;
      credential: string;
    }>(),
    [error, setError] = useState('');
  const write = useSyncExternalStore(writer.subscribe, writer.snapshot);
  if (write.kind !== 'idle') return null;
  if (i.outstanding_rupiah === '0')
    return (
      <p className="detail-note">
        Tidak ada sisa tagihan.{' '}
        {i.amount_rupiah === '0'
          ? 'Invoice Rp0 tidak memerlukan pembayaran.'
          : ''}
      </p>
    );
  if (review)
    return (
      <section className="stack decision-form">
        <h3>Review pembayaran manual</h3>
        <p>
          {i.business_name} · {i.reference}
        </p>
        <p>
          {priceLabel(review.amount)} · {methodLabel[review.method]}
        </p>
        <p className="mono">Bukti: {review.proof}</p>
        <p>{review.reason}</p>
        <p>
          Mencatat dana yang sudah diterima. Aplikasi tidak mentransfer atau
          memverifikasi bank. Server memeriksa sisa tagihan lagi.
        </p>
        <button
          className="button"
          onClick={() => {
            const r = review;
            writer.start(r.credential, () => ({
              kind: 'PAYMENT',
              path: `/api/v1/platform/invoices/${i.id}/payments`,
              business_id: i.business_id,
              invoice_id: i.id,
              subscription_id: i.subscription_id,
              amount_rupiah: r.amount,
              body: {
                operation_id: crypto.randomUUID(),
                business_id: i.business_id,
                amount_rupiah: r.amount,
                method: r.method,
                evidence_reference: r.proof,
                payment_received_confirmed: true,
                reason: r.reason,
              },
            }));
            setReview(undefined);
          }}
        >
          Konfirmasi catat pembayaran
        </button>
        <button
          className="button button--secondary"
          onClick={() => setReview(undefined)}
        >
          Kembali
        </button>
      </section>
    );
  return (
    <form
      className="stack credential-form"
      onSubmit={(e) => {
        e.preventDefault();
        const f = new FormData(e.currentTarget),
          amount = String(f.get('amount')),
          method = String(f.get('method')),
          proof = String(f.get('proof')).trim(),
          reason = String(f.get('reason')).trim(),
          credential = String(f.get('credential')).trim();
        if (
          !decimal(amount) ||
          amount === '0' ||
          BigInt(amount) > BigInt(i.outstanding_rupiah) ||
          !Object.hasOwn(methodLabel, method) ||
          !proof ||
          !reason ||
          !validBillingToken(credential) ||
          f.get('confirmed') !== 'on'
        ) {
          setError(
            'Periksa Rupiah integer, sisa tagihan, bukti unik, dan akses pembayaran.',
          );
          return;
        }
        setReview({
          amount,
          method: method as keyof typeof methodLabel,
          proof,
          reason,
          credential,
        });
        setError('');
        e.currentTarget.reset();
      }}
    >
      <h3>Catat pembayaran</h3>
      <p className="form-help">
        Sisa terakhir diketahui {priceLabel(i.outstanding_rupiah)}. Server tetap
        memeriksa nilai terkini.
      </p>
      {error && <p role="alert">{error}</p>}
      <label>
        Nominal Rupiah
        <input
          name="amount"
          inputMode="numeric"
          required
          pattern="[0-9]+"
          maxLength={19}
        />
      </label>
      <label>
        Metode
        <select aria-label="Metode" name="method" required defaultValue="">
          <option value="" disabled>
            Pilih metode
          </option>
          {Object.entries(methodLabel).map(([v, label]) => (
            <option key={v} value={v}>
              {label}
            </option>
          ))}
        </select>
      </label>
      <label>
        Referensi bukti eksternal
        <input name="proof" required maxLength={200} />
      </label>
      <p className="form-help">
        Gunakan identitas unik beserta penerbitnya, misalnya bank/rekening atau
        nomor kuitansi. Satu bukti tidak dapat dipakai ulang.
      </p>
      <label>
        Alasan pencatatan
        <textarea name="reason" required maxLength={500} />
      </label>
      <label>
        Kredensial pencatat pembayaran
        <input
          name="credential"
          type="password"
          autoComplete="off"
          required
          maxLength={80}
        />
      </label>
      <label className="checkbox-field">
        <input type="checkbox" name="confirmed" required />
        Saya menyatakan dana ini sudah diterima; bukan verifikasi bank.
      </label>
      <button className="button">Review pembayaran</button>
    </form>
  );
}
function InvoiceDetail({
  token,
  id,
  writer,
  onDenied,
}: {
  token: string;
  id: string;
  writer: Writer;
  onDenied: () => void;
}) {
  const reader = useMemo(() => billingSession(token, id), [token, id]),
    state = useSyncExternalStore(reader.subscribe, reader.snapshot);
  const [cursors, setCursors] = useState(['']);
  const cursor = cursors[cursors.length - 1];
  useEffect(() => {
    void reader.load(cursor);
    return reader.clear;
  }, [reader, cursor]);
  useEffect(() => {
    if (state.kind === 'denied') onDenied();
  }, [state.kind, onDenied]);
  useEffect(() => {
    const clear = () => reader.clear();
    window.addEventListener('offline', clear);
    return () => window.removeEventListener('offline', clear);
  }, [reader]);
  return (
    <div className="stack">
      <BillingOutcome
        writer={writer}
        onDone={() => {
          setCursors(['']);
          void reader.load();
        }}
      />
      {state.kind === 'ready' ? (
        <>
          <InvoicePrint
            invoice={state.page!.invoices[0]}
            observed={state.page!.observed_at}
          />
          <button
            className="button button--secondary"
            onClick={() => window.print()}
          >
            Cetak invoice internal
          </button>
          <PaymentForm
            key={state.page!.invoices[0].paid_rupiah}
            invoice={state.page!.invoices[0]}
            writer={writer}
          />
          <section className="stack decision-form">
            <h3>Riwayat pembayaran</h3>
            {state.page!.payments.length === 0 ? (
              <p>Belum ada pembayaran tercatat.</p>
            ) : (
              <ul>
                {state.page!.payments.map((p) => (
                  <li key={p.operation_id}>
                    <strong>{priceLabel(p.amount_rupiah)}</strong> ·{' '}
                    {methodLabel[p.method!]}
                    <p>Diterima server {displayDate(p.recorded_at)}</p>
                    <p className="mono">{p.evidence_reference}</p>
                    <p>{p.reason}</p>
                    <details>
                      <summary>Receipt pembayaran</summary>
                      <dl className="mono">
                        <dt>Operasi</dt>
                        <dd>{p.operation_id}</dd>
                        <dt>Pencatat</dt>
                        <dd>{p.principal_id}</dd>
                        <dt>Request digest</dt>
                        <dd>{p.request_digest}</dd>
                      </dl>
                    </details>
                  </li>
                ))}
              </ul>
            )}
            <div className="pagination">
              <button
                className="button button--secondary"
                disabled={cursors.length === 1}
                onClick={() => setCursors((c) => c.slice(0, -1))}
              >
                Pembayaran sebelumnya
              </button>
              <button
                className="button button--secondary"
                disabled={!state.page!.next_cursor}
                onClick={() =>
                  setCursors((c) => [...c, state.page!.next_cursor!])
                }
              >
                Pembayaran berikutnya
              </button>
            </div>
          </section>
        </>
      ) : (
        <ReadMessage kind={state.kind} />
      )}
      <button
        className="button button--secondary"
        onClick={() => {
          setCursors(['']);
          void reader.load();
        }}
      >
        Muat ulang detail tagihan
      </button>
    </div>
  );
}
function AuthorizedBilling({
  token,
  writer,
  leave,
}: {
  token: string;
  writer: Writer;
  leave: () => void;
}) {
  const reader = useMemo(() => billingSession(token), [token]),
    state = useSyncExternalStore(reader.subscribe, reader.snapshot),
    write = useSyncExternalStore(writer.subscribe, writer.snapshot);
  const [cursors, setCursors] = useState(['']),
    [status, setStatus] = useState(''),
    [panel, setPanel] = useState<string>();
  const cursor = cursors[cursors.length - 1];
  useEffect(() => {
    void reader.load(cursor, status);
    return reader.clear;
  }, [reader, cursor, status]);
  useEffect(() => {
    if (state.kind === 'denied') leave();
  }, [state.kind, leave]);
  useEffect(() => {
    const clear = () => {
      reader.clear();
      setPanel(undefined);
    };
    const refresh = () => {
      void reader.load(cursor, status);
    };
    window.addEventListener('offline', clear);
    window.addEventListener('online', refresh);
    const timer = setInterval(() => {
      if (!panel && writer.snapshot().kind === 'idle') refresh();
    }, 30000);
    return () => {
      window.removeEventListener('offline', clear);
      window.removeEventListener('online', refresh);
      clearInterval(timer);
    };
  }, [reader, cursor, status, panel, writer]);
  return (
    <div className="directory-page stack billing-page">
      <div className="page-heading">
        <div>
          <p className="eyebrow">Administrasi platform</p>
          <h1>Tagihan SaaS</h1>
        </div>
        <button className="button button--secondary" onClick={leave}>
          Keluar akses tagihan
        </button>
      </div>
      <p className="detail-note">
        Invoice internal dan pembayaran manual. Tidak ada auto-charge atau
        perubahan akses operasional.
      </p>
      {!panel && (
        <BillingOutcome
          writer={writer}
          onDone={() => void reader.load(cursor, status)}
        />
      )}
      <section className="directory-card stack billing-surface">
        <div className="directory-toolbar billing-toolbar">
          <label>
            Status tagihan
            <select
              value={status}
              onChange={(e) => {
                setCursors(['']);
                setStatus(e.target.value);
              }}
            >
              <option value="">Semua status</option>
              {Object.entries(statusLabel).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </select>
          </label>
          <button
            className="button button--secondary"
            onClick={() => void reader.load(cursor, status)}
          >
            Muat ulang tagihan
          </button>
          <button
            className="button"
            disabled={write.kind !== 'idle' || state.kind !== 'ready'}
            onClick={() => setPanel('new')}
          >
            Terbitkan invoice
          </button>
        </div>
        {state.kind !== 'ready' ? (
          <ReadMessage kind={state.kind} />
        ) : (
          <>
            {state.page!.invoices.length === 0 ? (
              <p>Belum ada tagihan pada filter ini.</p>
            ) : (
              <div className="billing-table-scroll">
                <table className="tenant-table billing-table">
                  <thead>
                    <tr>
                      <th>Usaha / invoice</th>
                      <th>Nilai</th>
                      <th>Sisa</th>
                      <th>Status</th>
                      <th>Aksi</th>
                    </tr>
                  </thead>
                  <tbody>
                    {state.page!.invoices.map((i) => (
                      <tr key={i.id}>
                        <th scope="row">
                          {i.business_name}
                          <small className="tenant-id mono">
                            {i.reference}
                          </small>
                        </th>
                        <td>{priceLabel(i.amount_rupiah)}</td>
                        <td>{priceLabel(i.outstanding_rupiah)}</td>
                        <td>
                          <span className="lifecycle-chip">
                            {statusLabel[i.status]}
                          </span>
                        </td>
                        <td>
                          <button
                            className="button button--secondary"
                            onClick={() => setPanel(i.id)}
                          >
                            Detail tagihan
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            <p className="form-help">
              Diamati {displayDate(state.page!.observed_at)}. Bukan verifikasi
              bank.
            </p>
            <div className="pagination">
              <button
                className="button button--secondary"
                disabled={cursors.length === 1}
                onClick={() => setCursors((c) => c.slice(0, -1))}
              >
                Sebelumnya
              </button>
              <button
                className="button button--secondary"
                disabled={!state.page!.next_cursor}
                onClick={() =>
                  setCursors((c) => [...c, state.page!.next_cursor!])
                }
              >
                Berikutnya
              </button>
            </div>
          </>
        )}
      </section>
      {panel && (
        <SidePanel
          title={
            panel === 'new' ? 'Terbitkan invoice SaaS' : 'Detail tagihan SaaS'
          }
          onDismiss={() => {
            setPanel(undefined);
            void reader.load(cursor, status);
          }}
        >
          {panel === 'new' ? (
            <IssuePanel token={token} writer={writer} onDenied={leave} />
          ) : (
            <InvoiceDetail
              key={panel}
              token={token}
              id={panel}
              writer={writer}
              onDenied={leave}
            />
          )}
        </SidePanel>
      )}
    </div>
  );
}
export function Billing() {
  const [token, setToken] = useState(''),
    [denied, setDenied] = useState(false),
    writer = useMemo(() => billingWriter(), []);
  useEffect(() => () => writer.dispose(), [writer]);
  if (token)
    return (
      <AuthorizedBilling
        token={token}
        writer={writer}
        leave={() => {
          writer.clearCredential();
          setToken('');
          setDenied(true);
        }}
      />
    );
  return (
    <div className="login-shell">
      <LameCard>
        <span className="state-symbol">
          <Icon name="shield" />
        </span>
        <p className="eyebrow">Administrasi platform</p>
        <h1>Akses Tagihan SaaS</h1>
        <p>Gunakan grant baca tagihan yang terpisah.</p>
        {denied && (
          <p role="alert">
            Akses tagihan berakhir atau ditutup. Periksa operasi yang belum
            diketahui setelah akses pulih.
          </p>
        )}
        <form
          className="stack credential-form"
          onSubmit={(e) => {
            e.preventDefault();
            const credential = String(
              new FormData(e.currentTarget).get('token'),
            ).trim();
            e.currentTarget.reset();
            if (!validBillingToken(credential)) {
              setDenied(true);
              return;
            }
            setToken(credential);
            setDenied(false);
          }}
        >
          <label>
            Kredensial baca tagihan
            <input
              name="token"
              type="password"
              autoComplete="off"
              required
              maxLength={80}
            />
          </label>
          <p className="form-help">
            Hanya di memori tab. Grant tenant, direktori dan subscription tidak
            berlaku.
          </p>
          <button className="button">Buka Tagihan SaaS</button>
        </form>
      </LameCard>
    </div>
  );
}
