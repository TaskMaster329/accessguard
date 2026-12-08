import { useCallback, useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api, ApiError } from '../api/api';
import type { Device, EnrollmentTokenResponse } from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { StatusBadge } from '../components/StatusBadge';
import { useI18n } from '../i18n/I18nContext';

export function DeviceDetailPage() {
  const { id } = useParams<{ id: string }>();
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

  async function issueToken() {
    if (!id) return;
    try {
      const res = await api.devices.createEnrollmentToken(id);
      setToken(res);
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

  async function copyToken() {
    if (!token?.token) return;
    await navigator.clipboard.writeText(token.token);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  }

  if (!id) return null;

  return (
    <div className="page">
      <PageHeader
        title={t.devices.detail}
        actions={
          <Link to="/devices" className="btn btn-secondary">
            {t.common.back}
          </Link>
        }
      />
      <ErrorBanner message={error} onDismiss={() => setError(null)} />
      {device ? (
        <>
          <div className="card">
            <h2 style={{ fontSize: '1.1rem' }}>{device.name}</h2>
            <p>
              <StatusBadge status={device.status} />{' '}
              <span style={{ color: 'var(--color-text-muted)' }}>{device.id}</span>
            </p>
            <dl style={{ display: 'grid', gridTemplateColumns: '160px 1fr', gap: '0.35rem 1rem', margin: 0 }}>
              <dt>{t.devices.hostname}</dt>
              <dd style={{ margin: 0 }}>{device.hostname || '—'}</dd>
              <dt>{t.devices.os}</dt>
              <dd style={{ margin: 0 }}>{device.os_family || '—'}</dd>
              <dt>{t.devices.agentVersion}</dt>
              <dd style={{ margin: 0 }}>{device.agent_version || '—'}</dd>
              <dt>{t.devices.lastSeen}</dt>
              <dd style={{ margin: 0 }}>
                {device.last_seen_at ? new Date(device.last_seen_at).toLocaleString() : '—'}
              </dd>
            </dl>
            {device.status === 'pending' ? (
              <div className="inline-actions" style={{ marginTop: '1rem' }}>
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
            <p style={{ color: 'var(--color-text-muted)', fontSize: '0.9rem' }}>{t.devices.tokenOnce}</p>
            <button type="button" className="btn btn-primary" onClick={() => void issueToken()}>
              {t.devices.issueToken}
            </button>
            {token ? (
              <div style={{ marginTop: '1rem' }}>
                <TokenBox
                  token={token.token}
                  expires={token.expires_at}
                  expiresLabel={t.devices.tokenExpires}
                  onCopy={() => void copyToken()}
                  copyLabel={copied ? t.common.copied : t.common.copy}
                />
              </div>
            ) : null}
          </div>
        </>
      ) : (
        <p>{t.common.loading}</p>
      )}
    </div>
  );
}

function TokenBox({
  token,
  expires,
  expiresLabel,
  onCopy,
  copyLabel,
}: {
  token: string;
  expires: string;
  expiresLabel: string;
  onCopy: () => void;
  copyLabel: string;
}) {
  return (
    <>
      <div className="token-box">{token}</div>
      <p style={{ fontSize: '0.85rem', color: 'var(--color-text-muted)' }}>
        {expiresLabel}: {new Date(expires).toLocaleString()}
      </p>
      <button type="button" className="btn btn-secondary btn-sm" onClick={onCopy}>
        {copyLabel}
      </button>
    </>
  );
}