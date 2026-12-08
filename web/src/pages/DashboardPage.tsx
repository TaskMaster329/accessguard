import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, ApiError } from '../api/api';
import type { DashboardStats } from '../api/types';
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
      setStats(await api.dashboard.stats());
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setLoading(false);
    }
  }, [t.errors.network]);

  useEffect(() => {
    void load();
    const id = window.setInterval(() => void load(), 15000);
    return () => window.clearInterval(id);
  }, [load]);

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
      {loading && !stats ? <p className="muted">{t.common.loading}</p> : null}

      {stats ? (
        <>
          <div className="action-grid">
            <div className="card action-card">
              <h3>{t.dashboard.needsAttention}</h3>
              <p>
                <Link to="/approvals">{t.dashboard.pendingApprovals}</Link>: <strong>{stats.approvals_pending}</strong>
              </p>
              <p>
                <Link to="/devices?status=pending">{t.dashboard.pendingDevices}</Link>:{' '}
                <strong>{stats.devices_pending}</strong>
              </p>
              <p>
                {t.dashboard.offlineDevices}: <strong>{stats.devices_offline}</strong>
              </p>
            </div>
            <div className="card action-card">
              <h3>{t.dashboard.nextSteps}</h3>
              <p>1. {t.dashboard.stepProviders}</p>
              <p>2. {t.dashboard.stepUsers}</p>
              <p>3. {t.dashboard.stepDevices}</p>
              <p>4. {t.dashboard.stepAgent}</p>
            </div>
          </div>

          <div className="stat-grid">
            <Stat label={t.dashboard.devices} value={stats.devices_total} />
            <Stat label={t.dashboard.users} value={stats.users_total} />
            <Stat label={t.dashboard.pendingApprovals} value={stats.approvals_pending} accent="warn" />
            <Stat label={t.dashboard.approved24h} value={stats.approvals_approved_24h} accent="ok" />
            <Stat label={t.dashboard.denied24h} value={stats.approvals_denied_24h} accent="bad" />
            <Stat label={t.dashboard.audit24h} value={stats.audit_events_24h} />
          </div>
        </>
      ) : null}
    </div>
  );
}

function Stat({
  label,
  value,
  accent,
}: {
  label: string;
  value: number;
  accent?: 'warn' | 'bad' | 'ok';
}) {
  return (
    <div className={`stat-card${accent ? ` accent-${accent}` : ''}`}>
      <div className="label">{label}</div>
      <div className="value">{value}</div>
    </div>
  );
}
