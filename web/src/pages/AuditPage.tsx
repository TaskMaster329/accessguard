import { useCallback, useEffect, useState } from 'react';
import { api, ApiError } from '../api/api';
import type { AuditEvent } from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { useI18n } from '../i18n/I18nContext';

export function AuditPage() {
  const { t } = useI18n();
  const [items, setItems] = useState<AuditEvent[]>([]);
  const [cursor, setCursor] = useState<string | null | undefined>(undefined);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const loadInitial = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await api.audit.list({ limit: 50 });
      setItems(res.items);
      setCursor(res.next_cursor);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setLoading(false);
    }
  }, [t.errors.network]);

  const loadMore = useCallback(async () => {
    if (!cursor) return;
    setError(null);
    try {
      const res = await api.audit.list({ limit: 50, cursor });
      setItems((prev) => [...prev, ...res.items]);
      setCursor(res.next_cursor);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }, [cursor, t.errors.network]);

  useEffect(() => {
    void loadInitial();
  }, [loadInitial]);

  return (
    <div className="page">
      <PageHeader
        title={t.audit.title}
        actions={
          <button type="button" className="btn btn-secondary" onClick={() => void loadInitial()}>
            {t.common.refresh}
          </button>
        }
      />
      <ErrorBanner message={error} onDismiss={() => setError(null)} />
      <div className="card">
        {loading && items.length === 0 ? <p>{t.common.loading}</p> : null}
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t.audit.time}</th>
                <th>{t.audit.actor}</th>
                <th>{t.audit.action}</th>
                <th>{t.audit.object}</th>
                <th>{t.audit.result}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((ev) => (
                <tr key={ev.id}>
                  <td>{new Date(ev.ts_utc).toLocaleString()}</td>
                  <td>{ev.actor || '—'}</td>
                  <td>
                    <code>{ev.action}</code>
                  </td>
                  <td>{ev.object || '—'}</td>
                  <td>{ev.result || '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {cursor ? (
          <button
            type="button"
            className="btn btn-secondary"
            style={{ marginTop: '0.75rem' }}
            onClick={() => void loadMore()}
          >
            {t.audit.loadMore}
          </button>
        ) : null}
      </div>
    </div>
  );
}