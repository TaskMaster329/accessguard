import { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api, ApiError } from '../api/api';
import type { Device, EnrollmentTokenResponse, User } from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { StatusBadge } from '../components/StatusBadge';
import { useI18n } from '../i18n/I18nContext';

export function DeviceDetailPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { t } = useI18n();
  const [device, setDevice] = useState<Device | null>(null);
  const [agUsers, setAgUsers] = useState<User[]>([]);
  const [bindDraft, setBindDraft] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [token, setToken] = useState<EnrollmentTokenResponse | null>(null);
  const [copied, setCopied] = useState(false);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    if (!id) return;
    setError(null);
    try {
      const [dev, users] = await Promise.all([
        api.devices.get(id),
        api.users.list({ status: 'active' }),
      ]);
      setDevice(dev);
      setAgUsers(users.items || []);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }, [id, t.errors.network]);

  useEffect(() => {
    void load();
  }, [load]);

  async function issueToken(method: 'server' | 'manual') {
    if (!id) return;
    try {
      setToken(await api.devices.createEnrollmentToken(id, method));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }

  async function approve() {
    if (!id) return;
    try {
      setDevice(await api.devices.approve(id));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }

  async function reject() {
    if (!id) return;
    try {
      setDevice(await api.devices.reject(id));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }

  async function remove() {
    if (!id || !device) return;
    const msg = (t.devices.deleteConfirm || '').replace('{name}', device.name);
    if (!window.confirm(msg || `${t.common.delete}: ${device.name}?`)) return;
    setSaving(true);
    setError(null);
    try {
      await api.devices.remove(id, { purgeAgent: true });
      navigate('/devices');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setSaving(false);
    }
  }

  async function setRequireApproval(next: boolean) {
    if (!id) return;
    setSaving(true);
    setError(null);
    try {
      setDevice(await api.devices.update(id, { require_approval: next }));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setSaving(false);
    }
  }

  async function bindLocal(localUsername: string) {
    if (!id) return;
    const userId = bindDraft[localUsername];
    if (!userId) return;
    setSaving(true);
    setError(null);
    try {
      setDevice(await api.devices.bindUser(id, localUsername, userId));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setSaving(false);
    }
  }

  async function unbindLocal(localUsername: string) {
    if (!id) return;
    setSaving(true);
    setError(null);
    try {
      setDevice(await api.devices.unbindUser(id, localUsername));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setSaving(false);
    }
  }

  function userLabel(u: User) {
    const tg = u.telegram_chat_id ? `TG:${u.telegram_chat_id}` : 'no TG';
    const login = u.domain ? `${u.username}@${u.domain}` : u.username;
    return `${login} · ${tg}`;
  }

  const installCmd =
    token?.commands?.one_liner ||
    token?.commands?.powershell ||
    token?.commands?.download_then_run ||
    '';

  if (!id) return null;

  return (
    <div className="page">
      <PageHeader
        title={device?.name || t.devices.detail}
        actions={
          <div className="inline-actions">
            <button
              type="button"
              className="btn btn-danger"
              disabled={saving}
              onClick={() => void remove()}
              title={saving ? t.devices.deleteWaiting : undefined}
            >
              {saving ? t.devices.deleteWaiting : t.common.delete}
            </button>
            <Link to="/devices" className="btn btn-secondary">
              {t.common.back}
            </Link>
          </div>
        }
      />
      <ErrorBanner message={error} onDismiss={() => setError(null)} />
      {device ? (
        <>
          <div className="card">
            <p>
              <StatusBadge status={device.status} />{' '}
              {device.online ? (
                <span className="badge badge-active">{t.devices.online}</span>
              ) : (
                <span className="badge badge-offline">{t.devices.offline}</span>
              )}{' '}
              <span className="muted mono">{device.id}</span>
            </p>
            <dl className="detail-grid">
              <dt className="muted">{t.devices.hostname}</dt>
              <dd>{device.hostname || '—'}</dd>
              <dt className="muted">{t.devices.os}</dt>
              <dd>{device.os_family || '—'}</dd>
              <dt className="muted">{t.devices.agentVersion}</dt>
              <dd>{device.agent_version || '—'}</dd>
              <dt className="muted">{t.devices.lastSeen}</dt>
              <dd>{device.last_seen_at ? new Date(device.last_seen_at).toLocaleString() : '—'}</dd>
              <dt className="muted">{t.devices.created}</dt>
              <dd>{device.created_at ? new Date(device.created_at).toLocaleString() : '—'}</dd>
              <dt className="muted">{t.devices.enrolled}</dt>
              <dd>
                {device.enrollment_approved_at
                  ? new Date(device.enrollment_approved_at).toLocaleString()
                  : '—'}
              </dd>
              <dt className="muted">{t.devices.fingerprint}</dt>
              <dd className="mono">{device.cert_fingerprint || '—'}</dd>
            </dl>
            {device.status === 'pending' ? (
              <div className="inline-actions" style={{ marginTop: '0.85rem' }}>
                <button type="button" className="btn btn-success" onClick={() => void approve()}>
                  {t.devices.approveDevice}
                </button>
                <button type="button" className="btn btn-danger" onClick={() => void reject()}>
                  {t.devices.rejectDevice}
                </button>
              </div>
            ) : null}
          </div>

          <div className="card">
            <div className="dash-panel-head">
              <h3 style={{ margin: 0 }}>{t.devices.requireApproval}</h3>
              <Link to="/security" className="btn btn-sm btn-secondary">
                {t.devices.openSecurity}
              </Link>
            </div>
            <div className="inline-actions" style={{ marginBottom: '0.55rem' }}>
              <button
                type="button"
                className={`btn ${device.require_approval !== false ? 'btn-primary' : 'btn-secondary'}`}
                disabled={saving || device.global_require_approval === false}
                onClick={() => void setRequireApproval(true)}
              >
                {t.devices.requireApprovalOn}
              </button>
              <button
                type="button"
                className={`btn ${device.require_approval === false ? 'btn-primary' : 'btn-secondary'}`}
                disabled={saving || device.global_require_approval === false}
                onClick={() => void setRequireApproval(false)}
              >
                {t.devices.requireApprovalOff}
              </button>
            </div>
            <p className="muted" style={{ margin: 0 }}>
              {device.global_require_approval === false
                ? t.devices.globalOff
                : device.effective_require_approval
                  ? t.devices.effectiveOn
                  : t.devices.effectiveOff}
            </p>
          </div>

          {device.stats ? (
            <div className="card">
              <h3>{t.devices.stats}</h3>
              <div className="stat-grid">
                <div className="stat-card">
                  <div className="label">total</div>
                  <div className="value">{device.stats.approvals_total}</div>
                </div>
                <div className="stat-card accent-warn">
                  <div className="label">pending</div>
                  <div className="value">{device.stats.approvals_pending}</div>
                </div>
                <div className="stat-card accent-ok">
                  <div className="label">ok 24h</div>
                  <div className="value">{device.stats.approvals_approved_24h}</div>
                </div>
                <div className="stat-card accent-bad">
                  <div className="label">deny 24h</div>
                  <div className="value">{device.stats.approvals_denied_24h}</div>
                </div>
              </div>
            </div>
          ) : null}

          <div className="card">
            <h3>{t.devices.recentApprovals}</h3>
            {(device.recent_approvals || []).length === 0 ? (
              <p className="muted">—</p>
            ) : (
              <div className="table-wrap">
                <table className="data-table">
                  <thead>
                    <tr>
                      <th>status</th>
                      <th>user</th>
                      <th>type</th>
                      <th>ip</th>
                      <th>time</th>
                    </tr>
                  </thead>
                  <tbody>
                    {(device.recent_approvals || []).map((r) => (
                      <tr key={r.id}>
                        <td>
                          <StatusBadge status={r.status} />
                        </td>
                        <td>
                          {r.username_hint || '—'}
                          {r.domain_hint ? <span className="muted"> @{r.domain_hint}</span> : null}
                        </td>
                        <td className="mono">{r.auth_type}</td>
                        <td className="mono">{r.source_ip || '—'}</td>
                        <td className="mono">
                          {r.decided_at
                            ? new Date(r.decided_at).toLocaleString()
                            : new Date(r.created_at).toLocaleString()}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>

          <div className="card">
            <h3>{t.devices.hostUsers}</h3>
            <p className="muted" style={{ marginTop: 0 }}>
              {t.devices.hostUsersHint}
            </p>
            {(device.host_users || []).length === 0 ? (
              <p className="muted">{t.devices.noHostUsers}</p>
            ) : (
              <div className="table-wrap">
                <table className="data-table">
                  <thead>
                    <tr>
                      <th>host login</th>
                      <th>uid</th>
                      <th>{t.devices.bindTo}</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {(device.host_users || []).map((h) => {
                      const selected =
                        bindDraft[h.local_username] ?? h.bound_user?.id ?? '';
                      return (
                        <tr key={h.local_username}>
                          <td className="mono">{h.local_username}</td>
                          <td className="mono">{h.uid ?? '—'}</td>
                          <td>
                            <select
                              className="input"
                              value={selected}
                              onChange={(e) =>
                                setBindDraft((prev) => ({
                                  ...prev,
                                  [h.local_username]: e.target.value,
                                }))
                              }
                            >
                              <option value="">—</option>
                              {agUsers.map((u) => (
                                <option key={u.id} value={u.id}>
                                  {userLabel(u)}
                                </option>
                              ))}
                            </select>
                            {h.bound_user?.telegram_chat_id ? (
                              <div className="muted mono" style={{ marginTop: '0.25rem' }}>
                                TG {h.bound_user.telegram_chat_id}
                              </div>
                            ) : null}
                          </td>
                          <td>
                            <div className="inline-actions">
                              <button
                                type="button"
                                className="btn btn-sm btn-primary"
                                disabled={saving || !selected}
                                onClick={() => void bindLocal(h.local_username)}
                              >
                                {t.devices.bind}
                              </button>
                              {h.bound_user ? (
                                <button
                                  type="button"
                                  className="btn btn-sm btn-secondary"
                                  disabled={saving}
                                  onClick={() => void unbindLocal(h.local_username)}
                                >
                                  {t.devices.unbind}
                                </button>
                              ) : null}
                            </div>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </div>

          <div className="card">
            <h3>{t.devices.enrollment}</h3>
            <div className="inline-actions">
              <button type="button" className="btn btn-primary" onClick={() => void issueToken('server')}>
                {t.deploy.methodServer}
              </button>
              <button type="button" className="btn btn-secondary" onClick={() => void issueToken('manual')}>
                {t.deploy.methodManual}
              </button>
            </div>
            {token ? (
              <div style={{ marginTop: '0.85rem' }}>
                {installCmd ? (
                  <>
                    <div className="token-box">{installCmd}</div>
                    <button
                      type="button"
                      className="btn btn-secondary btn-sm"
                      style={{ marginTop: '0.4rem' }}
                      onClick={() => {
                        void navigator.clipboard.writeText(installCmd);
                        setCopied(true);
                        setTimeout(() => setCopied(false), 1500);
                      }}
                    >
                      {copied ? t.common.copied : t.common.copy}
                    </button>
                  </>
                ) : (
                  <div className="token-box">{token.token}</div>
                )}
                <p className="muted">
                  {t.devices.tokenExpires}: {new Date(token.expires_at).toLocaleString()}
                </p>
              </div>
            ) : null}
          </div>
        </>
      ) : (
        <p className="muted">{t.common.loading}</p>
      )}
    </div>
  );
}
