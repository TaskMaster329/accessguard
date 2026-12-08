import { FormEvent, useCallback, useEffect, useState } from 'react';
import { api, ApiError } from '../api/api';
import type { SecuritySettings } from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { useI18n } from '../i18n/I18nContext';

export function SecurityPage() {
  const { t } = useI18n();
  const [settings, setSettings] = useState<SecuritySettings | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);

  const load = useCallback(async () => {
    setError(null);
    try {
      setSettings(await api.security.get());
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }, [t.errors.network]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (!settings) return;
    setError(null);
    setSaved(false);
    try {
      const updated = await api.security.update({
        approval_ttl_seconds: settings.approval_ttl_seconds,
        max_notification_retries: settings.max_notification_retries,
        enrollment_token_ttl_minutes: settings.enrollment_token_ttl_minutes,
        rate_limit_login_per_min: settings.rate_limit_login_per_min,
        min_agent_version: settings.min_agent_version,
        public_base_url: settings.public_base_url,
        require_login_approval: settings.require_login_approval,
      });
      setSettings(updated);
      setSaved(true);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }

  return (
    <div className="page">
      <PageHeader title={t.security.title} />
      <ErrorBanner message={error} onDismiss={() => setError(null)} />
      {saved ? <div className="alert alert-success">{t.security.saved}</div> : null}
      {settings ? (
        <div className="card">
          <form onSubmit={(e) => void onSubmit(e)}>
            <label className="check-row">
              <input
                type="checkbox"
                checked={settings.require_login_approval !== false}
                onChange={(e) =>
                  setSettings({ ...settings, require_login_approval: e.target.checked })
                }
              />
              <span>
                <strong>{t.security.requireLoginApproval}</strong>
                <div className="muted" style={{ fontSize: '0.78rem' }}>
                  {t.security.requireLoginApprovalHint}
                </div>
              </span>
            </label>
            <NumberField
              label={t.security.approvalTtl}
              value={settings.approval_ttl_seconds}
              onChange={(v) => setSettings({ ...settings, approval_ttl_seconds: v })}
            />
            <NumberField
              label={t.security.maxRetries}
              value={settings.max_notification_retries}
              onChange={(v) => setSettings({ ...settings, max_notification_retries: v })}
            />
            <NumberField
              label={t.security.enrollmentTtl}
              value={settings.enrollment_token_ttl_minutes}
              onChange={(v) => setSettings({ ...settings, enrollment_token_ttl_minutes: v })}
            />
            <NumberField
              label={t.security.rateLimit}
              value={settings.rate_limit_login_per_min}
              onChange={(v) => setSettings({ ...settings, rate_limit_login_per_min: v })}
            />
            <div className="field">
              <label>{t.security.minAgent}</label>
              <input
                value={settings.min_agent_version}
                onChange={(e) =>
                  setSettings({ ...settings, min_agent_version: e.target.value })
                }
              />
            </div>
            <div className="field">
              <label>{t.security.publicBaseUrl}</label>
              <input
                className="mono"
                placeholder="https://accessguard.example.com"
                value={settings.public_base_url || ''}
                onChange={(e) =>
                  setSettings({ ...settings, public_base_url: e.target.value })
                }
              />
            </div>
            <button type="submit" className="btn btn-primary">
              {t.common.save}
            </button>
          </form>
        </div>
      ) : (
        <p>{t.common.loading}</p>
      )}
    </div>
  );
}

function NumberField({
  label,
  value,
  onChange,
}: {
  label: string;
  value: number;
  onChange: (v: number) => void;
}) {
  return (
    <div className="field">
      <label>{label}</label>
      <input
        type="number"
        min={0}
        value={value}
        onChange={(e) => onChange(Number(e.target.value))}
      />
    </div>
  );
}