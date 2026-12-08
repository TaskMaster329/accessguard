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
  const [copied, setCopied] = useState(false);
  const [serverUrl, setServerUrl] = useState('');

  const loadInfo = useCallback(async () => {
    try {
      const next = await api.deploy.info();
      setInfo(next);
      setServerUrl(next.public_base_url || '');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }, [t.errors.network]);

  useEffect(() => {
    void loadInfo();
  }, [loadInfo]);

  async function goNext() {
    setError(null);
    const url = serverUrl.trim().replace(/\/+$/, '');
    if (method === 'server') {
      if (!url) {
        setError(t.deploy.serverUrl);
        return;
      }
      try {
        if (url !== (info?.public_base_url || '')) {
          await api.security.update({ public_base_url: url });
          setInfo((prev) => (prev ? { ...prev, public_base_url: url } : prev));
        }
      } catch (err) {
        setError(err instanceof ApiError ? err.message : t.errors.network);
        return;
      }
    }
    setStep(2);
  }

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

      <div className="card">
        {step === 1 ? (
          <>
            <div className="field">
              <label>{t.deploy.chooseOs}</label>
              <div className="inline-actions">
                <button type="button" className={`btn ${os === 'linux' ? 'btn-primary' : 'btn-secondary'}`} onClick={() => setOs('linux')}>
                  Linux
                </button>
                <button type="button" className={`btn ${os === 'windows' ? 'btn-primary' : 'btn-secondary'}`} onClick={() => setOs('windows')}>
                  Windows
                </button>
              </div>
            </div>
            <div className="field">
              <label>{t.deploy.chooseMethod}</label>
              <div className="inline-actions">
                <button type="button" className={`btn ${method === 'server' ? 'btn-primary' : 'btn-secondary'}`} onClick={() => setMethod('server')}>
                  {t.deploy.methodServer}
                </button>
                <button type="button" className={`btn ${method === 'manual' ? 'btn-primary' : 'btn-secondary'}`} onClick={() => setMethod('manual')}>
                  {t.deploy.methodManual}
                </button>
              </div>
            </div>
            {method === 'server' ? (
              <div className="field">
                <label>{t.deploy.serverUrl}</label>
                <input
                  className="mono"
                  required
                  placeholder="https://accessguard.example.com"
                  value={serverUrl}
                  onChange={(e) => setServerUrl(e.target.value)}
                />
              </div>
            ) : null}
            <button type="button" className="btn btn-primary" onClick={() => void goNext()}>
              {t.deploy.next}
            </button>
          </>
        ) : null}

        {step === 2 ? (
          <form onSubmit={(e) => void onDeploy(e)}>
            <div className="field">
              <label>{t.devices.name}</label>
              <input required value={name} onChange={(e) => setName(e.target.value)} />
            </div>
            <div className="field">
              <label>{t.devices.hostname}</label>
              <input value={hostname} onChange={(e) => setHostname(e.target.value)} />
            </div>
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
            <div className="token-box">{primaryCmd}</div>
            <div className="inline-actions" style={{ marginTop: '0.5rem' }}>
              <button
                type="button"
                className="btn btn-primary btn-sm"
                onClick={() => {
                  void navigator.clipboard.writeText(primaryCmd);
                  setCopied(true);
                  setTimeout(() => setCopied(false), 1500);
                }}
              >
                {copied ? t.common.copied : t.common.copy}
              </button>
              <Link className="btn btn-secondary btn-sm" to={`/devices/${result.device.id}`}>
                {t.deploy.openDevice}
              </Link>
              <button
                type="button"
                className="btn btn-secondary btn-sm"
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
