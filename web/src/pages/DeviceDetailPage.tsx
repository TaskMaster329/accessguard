import { useCallback, useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api, ApiError } from '../api/api';
import type { Device, EnrollmentTokenResponse } from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { StatusBadge } from '../components/StatusBadge';
import { useI18n } from '../i18n/I18nContext';

export function DeviceDetailPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const { t } = useI18n();
  const [device, setDevice] = useState<Device | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [token, setToken] = useState<EnrollmentTokenResponse | null>(null);
  const [copied, setCopied] = useState(false);

  const load = useCallback(async () => {
    if (!id) return;
    setError(null);
    try {
      setDevice(await api.devices.get(id));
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
    if (!window.confirm(`${t.common.delete}: ${device.name}?`)) return;
    try {
      await api.devices.remove(id);
      navigate('/devices');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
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
            <button type="button" className="btn btn-danger" onClick={() => void remove()}>
              {t.common.delete}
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
              <StatusBadge status={device.status} /> <span className="muted mono">{device.id}</span>
            </p>
            <dl style={{ display: 'grid', gridTemplateColumns: '140px 1fr', gap: '0.3rem 0.8rem', margin: 0 }}>
              <dt className="muted">{t.devices.hostname}</dt>
              <dd style={{ margin: 0 }}>{device.hostname || '—'}</dd>
              <dt className="muted">{t.devices.os}</dt>
              <dd style={{ margin: 0 }}>{device.os_family || '—'}</dd>
              <dt className="muted">{t.devices.agentVersion}</dt>
              <dd style={{ margin: 0 }}>{device.agent_version || '—'}</dd>
              <dt className="muted">{t.devices.lastSeen}</dt>
              <dd style={{ margin: 0 }}>
                {device.last_seen_at ? new Date(device.last_seen_at).toLocaleString() : '—'}
              </dd>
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
