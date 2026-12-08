import { useCallback, useEffect, useState } from 'react';
import { api, ApiError } from '../api/api';
import type { User } from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { StatusBadge } from '../components/StatusBadge';
import { useI18n } from '../i18n/I18nContext';

export function UsersPage() {
  const { t } = useI18n();
  const [items, setItems] = useState<User[]>([]);
  const [q, setQ] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setError(null);
    try {
      const res = await api.users.list({ q: q || undefined });
      setItems(res.items);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setLoading(false);
    }
  }, [q, t.errors.network]);

  useEffect(() => {
    void load();
  }, [load]);

  async function toggleStatus(user: User) {
    const next = user.status === 'active' ? 'blocked' : 'active';
    try {
      const updated = await api.users.update(user.id, { status: next });
      setItems((prev) => prev.map((u) => (u.id === updated.id ? updated : u)));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }

  return (
    <div className="page">
      <PageHeader
        title={t.users.title}
        actions={
          <button type="button" className="btn btn-secondary" onClick={() => void load()}>
            {t.common.refresh}
          </button>
        }
      />
      <ErrorBanner message={error} onDismiss={() => setError(null)} />
      <div className="card">
        <div className="toolbar" style={{ marginBottom: '0.75rem' }}>
          <input
            placeholder={t.common.search}
            value={q}
            onChange={(e) => setQ(e.target.value)}
            style={{ flex: 1 }}
          />
          <button type="button" className="btn btn-secondary btn-sm" onClick={() => void load()}>
            {t.common.search}
          </button>
        </div>
        {loading ? <p>{t.common.loading}</p> : null}
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t.users.username}</th>
                <th>{t.users.domain}</th>
                <th>{t.users.displayName}</th>
                <th>{t.users.email}</th>
                <th>{t.users.source}</th>
                <th>{t.common.status}</th>
                <th>{t.common.actions}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((u) => (
                <tr key={u.id}>
                  <td>{u.username}</td>
                  <td>{u.domain || '—'}</td>
                  <td>{u.display_name}</td>
                  <td>{u.email || '—'}</td>
                  <td>{u.source_name || '—'}</td>
                  <td>
                    <StatusBadge status={u.status} />
                  </td>
                  <td>
                    {u.status !== 'deleted' ? (
                      <button
                        type="button"
                        className="btn btn-sm btn-secondary"
                        onClick={() => void toggleStatus(u)}
                      >
                        {u.status === 'active' ? t.users.block : t.users.activate}
                      </button>
                    ) : null}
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