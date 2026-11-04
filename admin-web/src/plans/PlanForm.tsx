import { useState } from 'react';
import {
  parseDraft,
  validPlanToken,
  priceLabel,
  type Draft,
  type Limit,
  type Version,
} from './api';
const blankLimit = (): Limit => ({ mode: 'UNSPECIFIED', value: null });
const blankDraft = (): Draft => ({
  code: '',
  name: '',
  description: '',
  price_rupiah: null,
  period: null,
  entitlements: {
    features: [],
    users: blankLimit(),
    devices: blankLimit(),
    usage: [],
  },
});
export function LimitEditor({
  label,
  value,
  onChange,
}: {
  label: string;
  value: Limit;
  onChange: (l: Limit) => void;
}) {
  return (
    <fieldset className="stack">
      <legend>{label}</legend>
      <label>
        {label}: jenis batas
        <select
          value={value.mode}
          onChange={(e) =>
            onChange({
              mode: e.target.value as Limit['mode'],
              value: e.target.value === 'CAPPED' ? '' : null,
            })
          }
        >
          <option value="UNSPECIFIED">Belum ditetapkan</option>
          <option value="CAPPED">Terbatas</option>
          <option value="UNLIMITED">Tanpa batas</option>
        </select>
      </label>
      {value.mode === 'CAPPED' && (
        <label>
          {label}: jumlah
          <input
            inputMode="numeric"
            value={value.value ?? ''}
            onChange={(e) => onChange({ ...value, value: e.target.value })}
            required
            maxLength={19}
          />
        </label>
      )}
    </fieldset>
  );
}
export function PlanForm({
  initial,
  onSave,
}: {
  initial?: Version;
  onSave: (token: string, draft: Draft, reason: string) => void;
}) {
  const [draft, setDraft] = useState<Draft>(initial?.draft ?? blankDraft()),
    [token, setToken] = useState(''),
    [reason, setReason] = useState(''),
    [error, setError] = useState(''),
    [review, setReview] = useState(false);
  const set = (key: keyof Draft, value: unknown) => {
    setDraft((d) => ({ ...d, [key]: value }));
    setReview(false);
  };
  const ent = draft.entitlements;
  const setEnt = (key: keyof Draft['entitlements'], value: unknown) =>
    set('entitlements', { ...ent, [key]: value });
  if (review)
    return (
      <div className="stack">
        <h3>Periksa draft paket</h3>
        <p>
          {draft.name} / {draft.code}
        </p>
        <p>Harga: {priceLabel(draft.price_rupiah)}</p>
        <p>
          Periode:{' '}
          {draft.period
            ? `${draft.period.count} ${draft.period.unit === 'DAYS' ? 'hari' : 'bulan kalender'}`
            : 'Belum ditetapkan'}
        </p>
        <p>{reason}</p>
        <p className="detail-note">
          Menyimpan draft. Paket belum ditawarkan sebelum publikasi disetujui.
        </p>
        <button className="button" onClick={() => onSave(token, draft, reason)}>
          Simpan draft paket
        </button>
        <button
          className="button button--secondary"
          onClick={() => setReview(false)}
        >
          Kembali ke isian
        </button>
      </div>
    );
  return (
    <form
      className="stack plan-editor"
      onSubmit={(e) => {
        e.preventDefault();
        try {
          const d = parseDraft(draft);
          if (
            !validPlanToken(token) ||
            !reason.trim() ||
            new TextEncoder().encode(reason.trim()).length > 500
          )
            throw new Error();
          setDraft(d);
          setReason(reason.trim());
          setError('');
          setReview(true);
        } catch {
          setError(
            'Periksa kode, nama, harga integer, periode, entitlement, alasan, dan akses tulis.',
          );
        }
      }}
    >
      <fieldset className="stack form-section">
      <legend>Identitas paket</legend>
      <label>
        Kode paket
        <input
          value={draft.code}
          disabled={!!initial}
          required
          maxLength={64}
          onChange={(e) => set('code', e.target.value)}
        />
      </label>
      <label>
        Nama paket
        <input
          value={draft.name}
          required
          maxLength={120}
          onChange={(e) => set('name', e.target.value)}
        />
      </label>
      <label>
        Deskripsi
        <textarea
          value={draft.description}
          rows={3}
          onChange={(e) => set('description', e.target.value)}
        />
      </label>
      </fieldset>
      <fieldset className="stack form-section">
      <legend>Harga & periode</legend>
      <label>
        Harga IDR
        <input
          inputMode="numeric"
          maxLength={19}
          value={draft.price_rupiah ?? ''}
          placeholder="Belum ditetapkan"
          onChange={(e) =>
            set('price_rupiah', e.target.value === '' ? null : e.target.value)
          }
        />
      </label>
      <label>
        Unit periode
        <select
          value={draft.period?.unit ?? ''}
          onChange={(e) =>
            set(
              'period',
              e.target.value ? { unit: e.target.value, count: 0 } : null,
            )
          }
        >
          <option value="">Belum ditetapkan</option>
          <option value="DAYS">Hari (24 jam)</option>
          <option value="MONTHS">Bulan kalender</option>
        </select>
      </label>
      {draft.period && (
        <label>
          Jumlah periode
          <input
            type="number"
            min="1"
            max="2147483647"
            value={draft.period.count || ''}
            onChange={(e) =>
              set('period', { ...draft.period, count: Number(e.target.value) })
            }
            required
          />
        </label>
      )}
      </fieldset>
      <h3>Batas kapasitas</h3>
      <LimitEditor
        label="Pengguna"
        value={ent.users}
        onChange={(l) => setEnt('users', l)}
      />
      <LimitEditor
        label="Perangkat"
        value={ent.devices}
        onChange={(l) => setEnt('devices', l)}
      />
      <h3>Ketersediaan fitur</h3>
      {ent.features.map((f, i) => (
        <fieldset className="stack" key={i}>
          <legend>Fitur {i + 1}</legend>
          <label>
            Kode fitur {i + 1}
            <input
              required
              value={f.code}
              onChange={(e) =>
                setEnt(
                  'features',
                  ent.features.map((v, n) =>
                    n === i ? { ...v, code: e.target.value } : v,
                  ),
                )
              }
            />
          </label>
          <label>
            Ketersediaan fitur {i + 1}
            <select
              value={
                typeof f.available === 'boolean' ? String(f.available) : ''
              }
              required
              onChange={(e) =>
                setEnt(
                  'features',
                  ent.features.map((v, n) =>
                    n === i
                      ? {
                          ...v,
                          available:
                            e.target.value === ''
                              ? undefined
                              : e.target.value === 'true',
                        }
                      : v,
                  ),
                )
              }
            >
              <option value="">Pilih ketersediaan</option>
              <option value="true">Tersedia</option>
              <option value="false">Tidak tersedia</option>
            </select>
          </label>
          <button
            type="button"
            className="button button--secondary"
            onClick={() =>
              setEnt(
                'features',
                ent.features.filter((_, n) => n !== i),
              )
            }
          >
            Hapus fitur {i + 1}
          </button>
        </fieldset>
      ))}
      <button
        type="button"
        className="button button--secondary"
        disabled={ent.features.length >= 64}
        onClick={() =>
          setEnt('features', [
            ...ent.features,
            { code: '', available: undefined },
          ])
        }
      >
        Tambah fitur
      </button>
      <h3>Kapasitas penggunaan</h3>
      {ent.usage.map((u, i) => (
        <fieldset className="stack" key={i}>
          <legend>Kapasitas {i + 1}</legend>
          <label>
            Kode kapasitas {i + 1}
            <input
              required
              value={u.code}
              onChange={(e) =>
                setEnt(
                  'usage',
                  ent.usage.map((v, n) =>
                    n === i ? { ...v, code: e.target.value } : v,
                  ),
                )
              }
            />
          </label>
          <label>
            Unit kapasitas {i + 1}
            <select
              required
              value={u.unit}
              onChange={(e) =>
                setEnt(
                  'usage',
                  ent.usage.map((v, n) =>
                    n === i ? { ...v, unit: e.target.value } : v,
                  ),
                )
              }
            >
              <option value="">Pilih unit</option>
              <option value="GRAM">Gram</option>
              <option value="BYTE">Byte</option>
              <option value="OPERATION">Operasi</option>
            </select>
          </label>
          <label>
            Jendela kapasitas {i + 1}
            <select
              required
              value={u.window}
              onChange={(e) =>
                setEnt(
                  'usage',
                  ent.usage.map((v, n) =>
                    n === i ? { ...v, window: e.target.value } : v,
                  ),
                )
              }
            >
              <option value="">Pilih jendela</option>
              <option value="PER_PERIOD">Per periode subscription</option>
              <option value="LIFETIME">Sepanjang subscription</option>
            </select>
          </label>
          <LimitEditor
            label={`Kapasitas ${i + 1}`}
            value={u.limit}
            onChange={(l) =>
              setEnt(
                'usage',
                ent.usage.map((v, n) => (n === i ? { ...v, limit: l } : v)),
              )
            }
          />
          <button
            type="button"
            className="button button--secondary"
            onClick={() =>
              setEnt(
                'usage',
                ent.usage.filter((_, n) => n !== i),
              )
            }
          >
            Hapus kapasitas {i + 1}
          </button>
        </fieldset>
      ))}
      <button
        type="button"
        className="button button--secondary"
        disabled={ent.usage.length >= 64}
        onClick={() =>
          setEnt('usage', [
            ...ent.usage,
            { code: '', unit: '', window: '', limit: blankLimit() },
          ])
        }
      >
        Tambah kapasitas
      </button>
      <label>
        Alasan penyimpanan
        <textarea
          required
          value={reason}
          maxLength={500}
          onChange={(e) => setReason(e.target.value)}
        />
      </label>
      <label>
        Kredensial tulis paket
        <input
          type="password"
          autoComplete="off"
          required
          maxLength={80}
          value={token}
          onChange={(e) => setToken(e.target.value)}
        />
      </label>
      <p className="form-help">
        Grant tulis terpisah dari akses baca. Hanya disimpan di memori tab.
      </p>
      {error && <p role="alert">{error}</p>}
      <button type="submit" className="button">
        Periksa draft
      </button>
    </form>
  );
}
