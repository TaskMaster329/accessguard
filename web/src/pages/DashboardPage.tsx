import { useCallback, useEffect, useState } from 'react';
import { api, ApiError } from '../api/api';
import type { DashboardStats } from '../api/types';
import { ApprovalsHourlyChart, MiniChart } from '../components/MiniChart';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { useI18n } from '../i18n/I18nContext';

export function DashboardPage() {
  const { t } = useI18n();
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setError(null);
    try {
      const data = await api.dashboard.stats();
      setStats(data);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setLoading(false);
    }
  }, [t.errors.network]);

  useEffect(() => {
    void load();
  }, [load]);

  const deviceSeries =
    stats?.devices_by_status?.map((row) => ({
      label: row.status,
      value: row.count,
    })) ?? [];

  return (
    <div className="page">
      <PageHeader
        title={t.dashboard.title}
        actions={
          <button type="button" className="btn btn-secondary" onClick={() => void load()}>
            {t.common.refresh}
          </button>
        }
      />
      <ErrorBanner message={error} onDismiss={() => setError(null)} />
      {loading && !stats ? <p>{t.common.loading}</p> : null}
      {stats ? (
        <>
          <div className="stat-grid">
            <Stat label={t.dashboard.devices} value={stats.devices_total} />
            <Stat label={t.dashboard.users} value={stats.users_total} />
            <Stat label={t.dashboard.pendingApprovals} value={stats.approvals_pending} />
            <Stat label={t.dashboard.pendingDevices} value={stats.devices_pending} />
            <Stat label={t.dashboard.offlineDevices} value={stats.devices_offline} />
            <Stat label={t.dashboard.approved24h} value={stats.approvals_approved_24h} />
            <Stat label={t.dashboard.denied24h} value={stats.approvals_denied_24h} />
            <Stat label={t.dashboard.audit24h} value={stats.audit_events_24h} />
          </div>
          <div className="chart-row">
            {stats.approvals_by_hour && stats.approvals_by_hour.length > 0 ? (
              <ApprovalsHourlyChart title={t.dashboard.approvalsChart} data={stats.approvals_by_hour} />
            ) : (
              <div className="card">
                <h3 style={{ fontSize: '0.95rem' }}>{t.dashboard.approvalsChart}</h3>
                <p style={{ color: 'var(--color-text-muted)', margin: 0 }}>{t.common.notAvailable}</p>
              </div>
            )}
            {deviceSeries.length > 0 ? (
              <MiniChart title={t.dashboard.devicesChart} data={deviceSeries} colors={['#1e5a8a', '#2a7fae', '#64748b']} />
            ) : (
              <div className="card">
                <h3 style={{ fontSize: '0.95rem' }}>{t.dashboard.devicesChart}</h3>
                <p style={{ color: 'var(--color-text-muted)', margin: 0 }}>{t.common.notAvailable}</p>
              </div>
            )}
          </div>
        </>
      ) : null}
    </div>
  );
}

function Stat({ label, value }: { label: string; value: number }) {
  return (
    <div className="card stat-card">
      <div className="label">{label}</div>
      <div className="value">{value}</div>
    </div>
  );
}