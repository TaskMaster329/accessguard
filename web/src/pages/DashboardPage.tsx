import { useCallback, useEffect, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { api, ApiError } from '../api/api';
import type {
  DashboardApprovalRow,
  DashboardDeviceRow,
  DashboardStats,
  DashboardUserRow,
} from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { StatusBadge } from '../components/StatusBadge';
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
          <div className="stat-grid">
            <Stat label={t.dashboard.devices} value={stats.devices_total} />
            <Stat label={t.dashboard.onlineDevices} value={stats.devices_online ?? 0} accent="ok" />
            <Stat label={t.dashboard.offlineDevices} value={stats.devices_offline} />
            <Link to="/devices?status=pending" className="stat-card accent-warn" style={{ textDecoration: 'none', color: 'inherit' }}>
              <div className="label">{t.dashboard.pendingDevices}</div>
              <div className="value">{stats.devices_pending}</div>
            </Link>
            <Stat label={t.dashboard.users} value={stats.users_total} />
            <Stat label={t.dashboard.usersActive} value={stats.users_active ?? 0} accent="ok" />
            <Link to="/approvals" className="stat-card accent-warn" style={{ textDecoration: 'none', color: 'inherit' }}>
              <div className="label">{t.dashboard.pendingApprovals}</div>
              <div className="value">{stats.approvals_pending}</div>
            </Link>
            <Stat label={t.dashboard.approved24h} value={stats.approvals_approved_24h} accent="ok" />
            <Stat label={t.dashboard.denied24h} value={stats.approvals_denied_24h} accent="bad" />
            <Stat label={t.dashboard.audit24h} value={stats.audit_events_24h} />
          </div>

          <div className="dash-grid">
            <DashPanel title={t.dashboard.sectionApprovals} to="/approvals">
              <ApprovalsTable rows={stats.pending_approvals || []} empty={t.dashboard.empty} />
            </DashPanel>
            <DashPanel title={t.dashboard.sectionOnline} to="/devices">
              <DevicesTable rows={stats.online_devices || []} empty={t.dashboard.empty} />
            </DashPanel>
            <DashPanel title={t.dashboard.sectionPendingDevices} to="/devices?status=pending">
              <DevicesTable rows={stats.pending_devices || []} empty={t.dashboard.empty} />
            </DashPanel>
            <DashPanel title={t.dashboard.sectionOffline} to="/devices">
              <DevicesTable rows={stats.offline_devices || []} empty={t.dashboard.empty} />
            </DashPanel>
            <DashPanel title={t.dashboard.sectionUsers} to="/users">
              <UsersTable rows={stats.users || []} empty={t.dashboard.empty} />
            </DashPanel>
            <DashPanel title={t.dashboard.sectionRecent} to="/approvals">
              <RecentTable rows={stats.recent_decisions || []} empty={t.dashboard.empty} />
            </DashPanel>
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

function DashPanel({
  title,
  to,
  children,
}: {
  title: string;
  to: string;
  children: ReactNode;
}) {
  return (
    <div className="card dash-panel">
      <div className="dash-panel-head">
        <h3>{title}</h3>
        <Link to={to} className="btn btn-sm btn-secondary">
          →
        </Link>
      </div>
      {children}
    </div>
  );
}

function DevicesTable({ rows, empty }: { rows: DashboardDeviceRow[]; empty: string }) {
  if (rows.length === 0) return <p className="muted">{empty}</p>;
  return (
    <div className="table-wrap">
      <table className="data-table">
        <thead>
          <tr>
            <th>name</th>
            <th>os</th>
            <th>status</th>
            <th>seen</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((d) => (
            <tr key={d.id}>
              <td>
                <Link to={`/devices/${d.id}`}>{d.name}</Link>
                {d.hostname ? <div className="muted mono">{d.hostname}</div> : null}
              </td>
              <td>{d.os_family || '—'}</td>
              <td>
                <StatusBadge status={d.status} />
              </td>
              <td className="mono">
                {d.last_seen_at ? new Date(d.last_seen_at).toLocaleString() : '—'}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function ApprovalsTable({ rows, empty }: { rows: DashboardApprovalRow[]; empty: string }) {
  if (rows.length === 0) return <p className="muted">{empty}</p>;
  return (
    <div className="table-wrap">
      <table className="data-table">
        <thead>
          <tr>
            <th>user</th>
            <th>device</th>
            <th>type</th>
            <th>ip</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.id}>
              <td>
                {r.username || '—'}
                {r.domain ? <span className="muted"> @{r.domain}</span> : null}
              </td>
              <td>
                {r.device_id ? <Link to={`/devices/${r.device_id}`}>{r.device_name}</Link> : r.device_name}
              </td>
              <td className="mono">{r.auth_type}</td>
              <td className="mono">{r.source_ip || '—'}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function UsersTable({ rows, empty }: { rows: DashboardUserRow[]; empty: string }) {
  if (rows.length === 0) return <p className="muted">{empty}</p>;
  return (
    <div className="table-wrap">
      <table className="data-table">
        <thead>
          <tr>
            <th>login</th>
            <th>name</th>
            <th>telegram</th>
            <th>status</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((u) => (
            <tr key={u.id}>
              <td>
                {u.username}
                {u.domain ? <span className="muted"> @{u.domain}</span> : null}
              </td>
              <td>{u.display_name || '—'}</td>
              <td className="mono">{u.telegram_chat_id || '—'}</td>
              <td>
                <StatusBadge status={u.status} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function RecentTable({ rows, empty }: { rows: DashboardApprovalRow[]; empty: string }) {
  if (rows.length === 0) return <p className="muted">{empty}</p>;
  return (
    <div className="table-wrap">
      <table className="data-table">
        <thead>
          <tr>
            <th>status</th>
            <th>user</th>
            <th>device</th>
            <th>time</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.id}>
              <td>
                <StatusBadge status={r.status} />
              </td>
              <td>{r.username || '—'}</td>
              <td>{r.device_name}</td>
              <td className="mono">
                {r.decided_at
                  ? new Date(r.decided_at).toLocaleString()
                  : r.created_at
                    ? new Date(r.created_at).toLocaleString()
                    : '—'}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
