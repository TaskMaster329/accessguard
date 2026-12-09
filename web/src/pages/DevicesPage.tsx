import { FormEvent, useCallback, useEffect, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { api, ApiError } from '../api/api';
import type { Device, DeviceStatus } from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { StatusBadge } from '../components/StatusBadge';
import { useI18n } from '../i18n/I18nContext';

const STATUSES: (DeviceStatus | '')[] = [
  '',
  'pending',
  'approved',
  'offline',
  'disabled',
  'rejected',
  'revoked',
];

export function DevicesPage() {
  const { t } = useI18n();
  const [params] = useSearchParams();
  const [items, setItems] = useState<Device[]>([]);
  const [q, setQ] = useState('');
  const [status, setStatus] = useState(params.get('status') || '');
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [showCreate, setShowCreate] = useState(false);
  const [name, setName] = useState('');
  const [hostname, setHostname] = useState('');
  const [osFamily, setOsFamily] = useState<'' | 'windows' | 'linux'>('');
  const [busyId, setBusyId] = useState<string | null>(null);

  const load = useCallback(async () => {
    setError(null);
    try {
      const res = await api.devices.list({
        q: q || undefined,
        status: status || undefined,
      });
      setItems(res.items);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setLoading(false);
    }
  }, [q, status, t.errors.network]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onCreate(e: FormEvent) {
    e.preventDefault();
    try {
      await api.devices.create({
        name: name.trim(),
        hostname: hostname.trim(),
        os_family: osFamily || undefined,
      });
      setShowCreate(false);
      setName('');
      setHostname('');
      setOsFamily('');
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }

  async function removeDevice(d: Device) {
    const msg = (t.devices.deleteConfirm || '').replace('{name}', d.name);
    if (!window.confirm(msg || `${t.common.delete}: ${d.name}?`)) return;
    setBusyId(d.id);
    setError(null);
    try {
      await api.devices.remove(d.id, { purgeAgent: true });
      setItems((prev) => prev.filter((x) => x.id !== d.id));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setBusyId(null);
    }
  }

  return (
    <div className="page">
      <PageHeader
        title={t.devices.title}
        actions={
          <>
            <button type="button" className="btn btn-secondary" onClick={() => void load()}>
              {t.common.refresh}
            </button>
            <button type="button" className="btn btn-primary" onClick={() => setShowCreate((v) => !v)}>
              {t.devices.create}
            </button>
          </>
        }
      />
      <ErrorBanner message={error} onDismiss={() => setError(null)} />
      {showCreate ? (
        <div className="card">
          <form onSubmit={(e) => void onCreate(e)}>
            <div className="field">
              <label>{t.devices.name}</label>
              <input required value={name} onChange={(e) => setName(e.target.value)} />
            </div>
            <div className="field">
              <label>{t.devices.hostname}</label>
              <input value={hostname} onChange={(e) => setHostname(e.target.value)} />
            </div>
            <div className="field">
              <label>{t.devices.os}</label>
              <select value={osFamily} onChange={(e) => setOsFamily(e.target.value as typeof osFamily)}>
                <option value="">—</option>
                <option value="windows">Windows</option>
                <option value="linux">Linux</option>
              </select>
            </div>
            <div className="inline-actions">
              <button type="submit" className="btn btn-primary">
                {t.common.create}
              </button>
              <button type="button" className="btn btn-secondary" onClick={() => setShowCreate(false)}>
                {t.common.cancel}
              </button>
            </div>
          </form>
        </div>
      ) : null}
      <div className="card">
        <div className="toolbar" style={{ marginBottom: '0.75rem' }}>
          <input
            placeholder={t.common.search}
            value={q}
            onChange={(e) => setQ(e.target.value)}
            style={{ flex: 1, minWidth: '160px' }}
          />
          <select value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="">{t.devices.filterAll}</option>
            {STATUSES.filter(Boolean).map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </select>
          <button type="button" className="btn btn-secondary btn-sm" onClick={() => void load()}>
            {t.common.search}
          </button>
        </div>
        {loading ? <p>{t.common.loading}</p> : null}
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t.devices.name}</th>
                <th>{t.devices.hostname}</th>
                <th>{t.common.status}</th>
                <th>{t.devices.os}</th>
                <th>{t.devices.agentVersion}</th>
                <th>{t.devices.lastSeen}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {items.map((d) => (
                <tr key={d.id}>
                  <td>{d.name}</td>
                  <td>{d.hostname || t.common.notAvailable}</td>
                  <td>
                    <StatusBadge status={d.status} />
                  </td>
                  <td>{d.os_family || '—'}</td>
                  <td className="mono">{d.agent_version || '—'}</td>
                  <td>{d.last_seen_at ? new Date(d.last_seen_at).toLocaleString() : '—'}</td>
                  <td>
                    <div className="inline-actions">
                      <Link to={`/devices/${d.id}`} className="btn btn-sm btn-secondary">
                        {t.devices.detail}
                      </Link>
                      <button
                        type="button"
                        className="btn btn-sm btn-danger"
                        disabled={busyId === d.id}
                        onClick={() => void removeDevice(d)}
                      >
                        {busyId === d.id ? t.devices.deleteWaiting : t.common.delete}
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}