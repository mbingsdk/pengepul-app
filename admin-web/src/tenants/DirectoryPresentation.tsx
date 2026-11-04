import { LameEmptyState } from '../design-system/components';
import { Icon } from '../design-system/Icon';
import {
  lifecycleLabels,
  type LifecycleStatus,
  type State,
  type Tenant,
} from './directory';

import { displayDate } from './format';

export function LifecycleChip({ status }: { status: LifecycleStatus }) {
  return (
    <span className={`lifecycle-chip lifecycle-chip--${status.toLowerCase()}`}>
      <span className="status-dot" />
      {lifecycleLabels[status]}
    </span>
  );
}

export function DirectoryResult({
  state,
  onSelect,
}: {
  state: State;
  onSelect?: (id: string) => void;
}) {
  if (state.kind === 'loading' || state.kind === 'idle')
    return (
      <div className="result-state" role="status">
        <div className="loading-lines" aria-hidden="true">
          <span />
          <span />
          <span />
        </div>
        <p>Memuat daftar usaha…</p>
      </div>
    );
  if (state.kind === 'denied')
    return (
      <div className="result-state" role="alert">
        <span className="state-symbol">
          <Icon name="shield" />
        </span>
        <h2>Akses ditolak</h2>
        <p>Gunakan kredensial operator yang masih berlaku.</p>
      </div>
    );
  if (state.kind === 'error')
    return (
      <div className="result-state" role="alert">
        <span className="state-symbol">
          <Icon name="refresh" />
        </span>
        <h2>Daftar belum dapat dimuat</h2>
        <p>Periksa koneksi, lalu pilih Muat ulang.</p>
      </div>
    );
  const page = state.page!;
  if (!page.tenants.length)
    return (
      <div className="result-state">
        <LameEmptyState title="Tidak ada usaha ditemukan">
          Coba nama atau status lain.
        </LameEmptyState>
      </div>
    );
  return (
    <table className="tenant-table" aria-label="Daftar usaha">
      <thead>
        <tr>
          <th scope="col">Usaha</th>
          <th scope="col" className="column-timezone">
            Zona waktu
          </th>
          <th scope="col">Status</th>
          <th scope="col" className="column-date">
            Terdaftar
          </th>
          <th scope="col">
            <span className="sr-only">Detail</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {page.tenants.map((tenant) => (
          <tr key={tenant.id}>
            <th scope="row">
              <div className="tenant-identity">
              <span className="tenant-monogram" aria-hidden="true">{tenant.name.slice(0, 1).toUpperCase()}</span>
              <div>
              <button
                className="tenant-name"
                onClick={() => onSelect?.(tenant.id)}
              >
                {tenant.name}
              </button>
              <span className="tenant-id">{tenant.id.slice(0, 8)}</span>
              </div>
              </div>
            </th>
            <td className="column-timezone">{tenant.timezone}</td>
            <td>
              <LifecycleChip status={tenant.lifecycle.status} />
            </td>
            <td className="column-date">
              {displayDate(tenant.created_at, true)}
            </td>
            <td className="detail-cell">
              <button
                className="icon-button"
                aria-label={`Lihat detail ${tenant.name}`}
                onClick={() => onSelect?.(tenant.id)}
              >
                <Icon name="arrow" />
              </button>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function TenantDetails({ tenant }: { tenant: Tenant }) {
  return (
    <div className="tenant-detail">
      <div className="detail-heading">
        <p className="eyebrow">Profil usaha</p>
        <h3>{tenant.name}</h3>
        <LifecycleChip status={tenant.lifecycle.status} />
      </div>
      <section>
        <h3>Identitas usaha</h3>
        <dl>
          <dt>ID usaha</dt>
          <dd className="mono">{tenant.id}</dd>
          <dt>Zona waktu</dt>
          <dd>{tenant.timezone}</dd>
          <dt>Terdaftar</dt>
          <dd>{displayDate(tenant.created_at)}</dd>
        </dl>
      </section>
      <section>
        <h3>Catatan lifecycle</h3>
        <dl>
          <dt>Status</dt>
          <dd>
            {lifecycleLabels[tenant.lifecycle.status]} (
            {tenant.lifecycle.status})
          </dd>
          <dt>Dicatat pada</dt>
          <dd>{displayDate(tenant.lifecycle.recorded_at)}</dd>
          <dt>Asal pencatatan</dt>
          <dd>
            {tenant.lifecycle.origin === 'MIGRATION_000016'
              ? 'Migrasi awal lifecycle'
              : 'Pembuatan usaha'}
          </dd>
          <dt>Revisi</dt>
          <dd>{tenant.lifecycle.revision}</dd>
        </dl>
        <p className="detail-note">
          Catatan sistem, bukan persetujuan operator. Status ini belum mengubah
          akses modul.
        </p>
      </section>
    </div>
  );
}
