import {
  useEffect,
  useId,
  useMemo,
  useState,
  useSyncExternalStore,
} from 'react';
import { priceLabel } from '../plans/api';
import { displayDate } from '../tenants/format';
import {
  entitlementSession,
  validEntitlementToken,
  type EntitlementPreview,
  type FactPeriod,
  type Limit,
} from './api';
const periodLabels = {
  NOT_ASSIGNED: 'Belum ada subscription',
  NOT_STARTED: 'Belum dimulai',
  ACTIVE: 'Berjalan saat diamati',
  EXPIRED: 'Periode berakhir',
  UNKNOWN: 'Belum diketahui',
};
const invoiceLabels = {
  NOT_ISSUED: 'Belum diterbitkan',
  UNPAID: 'Belum dibayar',
  PARTIAL: 'Sebagian',
  PAID: 'Lunas',
};
function PeriodFact({ value }: { value: FactPeriod }) {
  return (
    <>
      <p>{periodLabels[value.status]}</p>
      {value.started_at && (
        <p className="form-help">
          {displayDate(value.started_at)} – {displayDate(value.ends_at!)}
        </p>
      )}
    </>
  );
}
function LimitFact({ value, label }: { value: Limit; label: string }) {
  return (
    <>
      <dt>{label}</dt>
      <dd>
        {value.mode === 'UNKNOWN'
          ? 'Belum diketahui'
          : value.mode === 'UNLIMITED'
            ? 'Tanpa batas pada paket'
            : value.value}
        <p className="form-help">
          Pemakaian: Belum diukur. Sisa/kelebihan belum diketahui.
        </p>
      </dd>
    </>
  );
}
export function EntitlementEvidence({ page: p }: { page: EntitlementPreview }) {
  const r = p.entitlement;
  return (
    <div className="stack">
      <p className="detail-note">
        Preview konfigurasi saja. Enforcement OFF; subscription berjalan atau
        invoice lunas tidak mengaktifkan modul.
      </p>
      <dl>
        <dt>Subscription</dt>
        <dd>
          <PeriodFact value={p.subscription} />
        </dd>
        <dt>Trial (terpisah)</dt>
        <dd>
          <PeriodFact value={p.trial} />
        </dd>
        <dt>Invoice (terpisah)</dt>
        <dd>
          {invoiceLabels[p.invoice.status]}
          {p.invoice.amount_rupiah !== null && (
            <p className="form-help">
              Nilai {priceLabel(p.invoice.amount_rupiah)} · sisa{' '}
              {priceLabel(p.invoice.outstanding_rupiah)}
            </p>
          )}
          {p.invoice.amount_rupiah === '0' && (
            <p className="form-help">Rp0, tanpa pembayaran.</p>
          )}
        </dd>
        <dt>Pembayaran manual tercatat</dt>
        <dd>
          {priceLabel(p.payments.total_rupiah)} · {p.payments.count} catatan
          <p className="form-help">
            Bukan verifikasi bank atau izin operasional.
          </p>
        </dd>
      </dl>
      {r.state === 'UNKNOWN' ? (
        <p role="status">
          Entitlement belum diketahui. Trial tidak menetapkan paket atau izin
          operasional.
        </p>
      ) : (
        <>
          <h4>Konfigurasi versi terpublikasi</h4>
          <p>
            {r.offer!.name} · versi {r.offer!.version}
          </p>
          <p>
            {priceLabel(r.offer!.price_rupiah)} / {r.offer!.period.count}{' '}
            {r.offer!.period.unit === 'DAYS' ? 'hari' : 'bulan kalender'}
          </p>
          <ul aria-label="Fitur pada paket">
            {r.features.map((f) => (
              <li key={f.code}>
                {f.code}:{' '}
                {f.availability === 'INCLUDED'
                  ? 'Termasuk dalam paket'
                  : f.availability === 'NOT_INCLUDED'
                    ? 'Tidak tersedia pada paket'
                    : 'Belum diketahui'}
              </li>
            ))}
          </ul>
          <dl>
            <LimitFact label="Batas pengguna" value={r.users} />
            <LimitFact label="Batas perangkat" value={r.devices} />
          </dl>
          <h4>Kapasitas penggunaan</h4>
          {r.usage.length === 0 ? (
            <p>Belum ada kapasitas yang didefinisikan pada versi ini.</p>
          ) : (
            <dl>
              {r.usage.map((u) => (
                <LimitFact
                  key={u.code}
                  label={`${u.code} · ${u.unit} · ${u.window === 'PER_PERIOD' ? 'per periode' : 'sepanjang subscription'}`}
                  value={u.limit}
                />
              ))}
            </dl>
          )}
          <details>
            <summary>Referensi snapshot</summary>
            <dl className="mono">
              <dt>Assignment</dt>
              <dd>{p.subscription.operation_id}</dd>
              <dt>Paket</dt>
              <dd>{r.offer!.plan_id}</dd>
              <dt>Publikasi</dt>
              <dd>{r.offer!.publication_id}</dd>
              <dt>Hash snapshot</dt>
              <dd>{r.offer!.snapshot_digest}</dd>
            </dl>
          </details>
        </>
      )}
      <p className="form-help">
        Diamati {displayDate(p.observed_at)}. Fakta pada satu snapshot server,
        bukan izin atau saldo real-time.
      </p>
    </div>
  );
}
function AuthorizedPreview({
  token,
  businessId,
  leave,
}: {
  token: string;
  businessId: string;
  leave: () => void;
}) {
  const reader = useMemo(
      () => entitlementSession(token, businessId),
      [token, businessId],
    ),
    state = useSyncExternalStore(reader.subscribe, reader.snapshot);
  useEffect(() => {
    void reader.load();
    return reader.clear;
  }, [reader]);
  useEffect(() => {
    if (state.kind === 'denied') leave();
  }, [state.kind, leave]);
  useEffect(() => {
    const clear = () => reader.clear(),
      refresh = () => {
        if (!document.hidden) void reader.load();
      },
      visible = () => {
        reader.clear();
        refresh();
      };
    const timer = setInterval(refresh, 30000);
    window.addEventListener('offline', clear);
    window.addEventListener('online', refresh);
    document.addEventListener('visibilitychange', visible);
    return () => {
      clearInterval(timer);
      window.removeEventListener('offline', clear);
      window.removeEventListener('online', refresh);
      document.removeEventListener('visibilitychange', visible);
    };
  }, [reader]);
  return (
    <div className="stack">
      {state.kind === 'ready' ? (
        <EntitlementEvidence page={state.page!} />
      ) : (
        <p role={state.kind === 'error' ? 'alert' : 'status'}>
          {state.kind === 'error'
            ? 'Preview gagal dimuat. Status belum diketahui.'
            : state.kind === 'idle'
              ? 'Preview belum tersedia. Status belum diketahui.'
              : 'Memuat preview...'}
        </p>
      )}
      <div className="approval-actions">
        <button
          className="button button--secondary"
          onClick={() => void reader.load()}
        >
          Muat ulang preview
        </button>
        <button className="button button--secondary" onClick={leave}>
          Tutup akses preview
        </button>
      </div>
    </div>
  );
}
export function EntitlementPanel({ businessId }: { businessId: string }) {
  const [token, setToken] = useState(''),
    [denied, setDenied] = useState(false),
    id = useId();
  return (
    <section
      className="stack decision-form"
      aria-label="Entitlement dan langganan"
    >
      <h3>Entitlement &amp; Langganan</h3>
      {token ? (
        <AuthorizedPreview
          token={token}
          businessId={businessId}
          leave={() => {
            setToken('');
            setDenied(true);
          }}
        />
      ) : (
        <>
          <p>
            Gunakan akses baca preview yang terpisah. Tidak mengubah akses
            usaha.
          </p>
          {denied && <p role="alert">Akses preview berakhir atau ditutup.</p>}
          <form
            className="stack credential-form"
            onSubmit={(e) => {
              e.preventDefault();
              const credential = String(
                new FormData(e.currentTarget).get('token'),
              ).trim();
              e.currentTarget.reset();
              if (!validEntitlementToken(credential)) {
                setDenied(true);
                return;
              }
              setToken(credential);
              setDenied(false);
            }}
          >
            <label htmlFor={id}>Kredensial baca entitlement</label>
            <input
              id={id}
              name="token"
              type="password"
              autoComplete="off"
              required
              maxLength={96}
            />
            <button className="button">Buka preview entitlement</button>
          </form>
        </>
      )}
    </section>
  );
}
