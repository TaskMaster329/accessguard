import { FormEvent, useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, ApiError } from '../api/api';
import type { DeployInfo, DeployResult } from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { useI18n } from '../i18n/I18nContext';

type OS = 'linux' | 'windows';
type Method = 'server' | 'manual';

export function DeployAgentsPage() {
  const { t } = useI18n();
  const [info, setInfo] = useState<DeployInfo | null>(null);
  const [os, setOs] = useState<OS>('linux');
  const [method, setMethod] = useState<Method>('server');
  const [step, setStep] = useState(1);
  const [name, setName] = useState('');
  const [hostname, setHostname] = useState('');
  const [result, setResult] = useState<DeployResult | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState<string | null>(null);

  const loadInfo = useCallback(async () => {
    try {
      setInfo(await api.deploy.info());
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }, [t.errors.network]);

  useEffect(() => {
    void loadInfo();
  }, [loadInfo]);

  async function onDeploy(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const res = await api.deploy.create({
        name: name.trim(),
        hostname: hostname.trim(),
        os_family: os,
        method,
      });
      setResult(res);
      setStep(3);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setBusy(false);
    }
  }

  async function copy(text: string, key: string) {
    await navigator.clipboard.writeText(text);
    setCopied(key);
    setTimeout(() => setCopied(null), 2000);
  }

  const primaryCmd =
    result == null
      ? ''
      : os === 'linux'
        ? result.commands.one_liner || result.commands.download_then_run || ''
        : result.commands.powershell || result.commands.one_liner || '';

  return (
    <div className="page">
      <PageHeader
        title={t.deploy.title}
        actions={
          <Link to="/devices" className="btn btn-secondary">
            {t.devices.title}
          </Link>
        }
      />
      <ErrorBanner message={error} onDismiss={() => setError(null)} />

      <div className="card" style={{ marginBottom: '0.75rem' }}>
        <p className="muted" style={{ margin: 0 }}>
          {t.deploy.intro}
        </p>
        {info ? (
          <p className="muted" style={{ margin: '0.5rem 0 0' }}>
            {t.deploy.serverUrl}: <span className="mono">{info.public_base_url}</span>
          </p>
        ) : null}
      </div>

      <div className="card">
        <div className="toolbar">
          <span className="muted">{t.deploy.step} {step}/3</span>
        </div>

        {step === 1 ? (
          <>
            <h3>{t.deploy.chooseOs}</h3>
            <div className="inline-actions" style={{ marginBottom: '1rem' }}>
              <button
                type="button"
                className={`btn ${os === 'linux' ? 'btn-primary' : 'btn-secondary'}`}
                onClick={() => setOs('linux')}
              >
                Linux
              </button>
              <button
                type="button"
                className={`btn ${os === 'windows' ? 'btn-primary' : 'btn-secondary'}`}
                onClick={() => setOs('windows')}
              >
                Windows
              </button>
            </div>
            <h3>{t.deploy.chooseMethod}</h3>
            <div className="action-grid">
              <button
                type="button"
                className={`card action-card ${method === 'server' ? 'selected' : ''}`}
                style={{
                  textAlign: 'left',
                  cursor: 'pointer',
                  borderColor: method === 'server' ? 'var(--primary)' : undefined,
                }}
                onClick={() => setMethod('server')}
              >
                <strong>{t.deploy.methodServer}</strong>
                <p>{t.deploy.methodServerHint}</p>
              </button>
              <button
                type="button"
                className={`card action-card ${method === 'manual' ? 'selected' : ''}`}
                style={{
                  textAlign: 'left',
                  cursor: 'pointer',
                  borderColor: method === 'manual' ? 'var(--primary)' : undefined,
                }}
                onClick={() => setMethod('manual')}
              >
                <strong>{t.deploy.methodManual}</strong>
                <p>{t.deploy.methodManualHint}</p>
              </button>
            </div>
            <div style={{ marginTop: '1rem' }}>
              <button type="button" className="btn btn-primary" onClick={() => setStep(2)}>
                {t.deploy.next}
              </button>
            </div>
          </>
        ) : null}

        {step === 2 ? (
          <form onSubmit={(e) => void onDeploy(e)}>
            <h3>{t.deploy.deviceInfo}</h3>
            <div className="field">
              <label>{t.devices.name}</label>
              <input required value={name} onChange={(e) => setName(e.target.value)} placeholder="workstation-01" />
            </div>
            <div className="field">
              <label>{t.devices.hostname}</label>
              <input value={hostname} onChange={(e) => setHostname(e.target.value)} placeholder="ws01.corp.local" />
            </div>
            <p className="muted">
              OS: <strong>{os}</strong> · {t.deploy.method}:{' '}
              <strong>{method === 'server' ? t.deploy.methodServer : t.deploy.methodManual}</strong>
            </p>
            <div className="inline-actions">
              <button type="button" className="btn btn-secondary" onClick={() => setStep(1)}>
                {t.common.back}
              </button>
              <button type="submit" className="btn btn-primary" disabled={busy}>
                {busy ? t.common.loading : t.deploy.generate}
              </button>
            </div>
          </form>
        ) : null}

        {step === 3 && result ? (
          <>
            <h3>{t.deploy.runOnHost}</h3>
            <p className="muted">{t.deploy.runHint}</p>
            <div className="token-box">{primaryCmd}</div>
            <div className="inline-actions" style={{ marginTop: '0.5rem' }}>
              <button
                type="button"
                className="btn btn-primary btn-sm"
                onClick={() => void copy(primaryCmd, 'cmd')}
              >
                {copied === 'cmd' ? t.common.copied : t.common.copy}
              </button>
              <Link className="btn btn-secondary btn-sm" to={`/devices/${result.device.id}`}>
                {t.deploy.openDevice}
              </Link>
            </div>

            <h3 style={{ marginTop: '1rem' }}>{t.deploy.token}</h3>
            <div className="token-box">{result.enrollment.token}</div>
            <p className="muted">
              {t.devices.tokenExpires}: {new Date(result.enrollment.expires_at).toLocaleString()}
            </p>

            <h3 style={{ marginTop: '1rem' }}>{t.deploy.afterInstall}</h3>
            <ol style={{ margin: 0, paddingLeft: '1.2rem' }}>
              {result.next_steps.map((s) => (
                <li key={s}>{s}</li>
              ))}
            </ol>

            <div className="inline-actions" style={{ marginTop: '1rem' }}>
              <button
                type="button"
                className="btn btn-secondary"
                onClick={() => {
                  setResult(null);
                  setName('');
                  setHostname('');
                  setStep(1);
                }}
              >
                {t.deploy.another}
              </button>
            </div>
          </>
        ) : null}
      </div>
    </div>
  );
}
