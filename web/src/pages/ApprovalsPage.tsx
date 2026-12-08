import { useCallback, useEffect, useState } from 'react';
import { api, ApiError } from '../api/api';
import type { ApprovalRequest } from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { StatusBadge } from '../components/StatusBadge';
import { useApprovalsStream, type StreamStatus } from '../hooks/useApprovalsStream';
import { useI18n } from '../i18n/I18nContext';

export function ApprovalsPage() {
  const { t } = useI18n();
  const [items, setItems] = useState<ApprovalRequest[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [reasonById, setReasonById] = useState<Record<string, string>>({});
  const [busyId, setBusyId] = useState<string | null>(null);

  const load = useCallback(async () => {
    setError(null);
    try {
      const res = await api.approvals.list({ status: 'PENDING' });
      setItems(res.items);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setLoading(false);
    }
  }, [t.errors.network]);

  useEffect(() => {
    void load();
    const interval = window.setInterval(() => void load(), 15000);
    return () => window.clearInterval(interval);
  }, [load]);

  const streamStatus: StreamStatus = useApprovalsStream(() => void load(), true);

  async function decide(id: string, kind: 'approve' | 'deny') {
    setBusyId(id);
    setError(null);
    try {
      const reason = reasonById[id] ?? '';
      if (kind === 'approve') {
        await api.approvals.approve(id, reason);
      } else {
        await api.approvals.deny(id, reason);
      }
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setBusyId(null);
    }
  }

  return (
    <div className="page">
      <PageHeader
        title={t.approvals.title}
        actions={
          <>
            <LiveIndicator status={streamStatus} t={t} />
            <button type="button" className="btn btn-secondary" onClick={() => void load()}>
              {t.common.refresh}
            </button>
          </>
        }
      />
      <p style={{ color: 'var(--color-text-muted)', fontSize: '0.85rem', marginTop: '-0.5rem' }}>
        {t.approvals.sseHint}
      </p>
      <ErrorBanner message={error} onDismiss={() => setError(null)} />
      <div className="card">
        {loading && items.length === 0 ? <p>{t.common.loading}</p> : null}
        {!loading && items.length === 0 ? (
          <p style={{ color: 'var(--color-text-muted)' }}>{t.approvals.empty}</p>
        ) : null}
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t.approvals.userHint}</th>
                <th>{t.approvals.device}</th>
                <th>{t.approvals.authType}</th>
                <th>{t.approvals.sourceIp}</th>
                <th>{t.approvals.expires}</th>
                <th>{t.common.status}</th>
                <th>{t.common.actions}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((row) => (
                <tr key={row.id}>
                  <td>
                    {row.username_hint}
                    {row.domain_hint ? ` @ ${row.domain_hint}` : ''}
                  </td>
                  <td>{row.device_name ?? row.device_id.slice(0, 8)}</td>
                  <td>{row.auth_type}</td>
                  <td>{row.source_ip || '—'}</td>
                  <td>{new Date(row.expires_at).toLocaleString()}</td>
                  <td>
                    <StatusBadge status={row.status} />
                  </td>
                  <td>
                    <div className="field" style={{ marginBottom: '0.35rem', minWidth: '140px' }}>
                      <input
                        placeholder={t.approvals.reason}
                        value={reasonById[row.id] ?? ''}
                        onChange={(e) =>
                          setReasonById((prev) => ({ ...prev, [row.id]: e.target.value }))
                        }
                      />
                    </div>
                    <div className="inline-actions">
                      <button
                        type="button"
                        className="btn btn-sm btn-success"
                        disabled={busyId === row.id}
                        onClick={() => void decide(row.id, 'approve')}
                      >
                        {t.common.approve}
                      </button>
                      <button
                        type="button"
                        className="btn btn-sm btn-danger"
                        disabled={busyId === row.id}
                        onClick={() => void decide(row.id, 'deny')}
                      >
                        {t.common.deny}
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

function LiveIndicator({
  status,
  t,
}: {
  status: StreamStatus;
  t: ReturnType<typeof useI18n>['t'];
}) {
  if (status === 'connected') {
    return <span className="live-pill">{t.common.live}</span>;
  }
  if (status === 'reconnecting') {
    return <span className="live-pill offline">{t.common.reconnecting}</span>;
  }
  return null;
}