import { FormEvent, useCallback, useEffect, useState } from 'react';
import { api, ApiError } from '../api/api';
import type { NotificationProvider, ProviderKind, TelegramChatHit } from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { useI18n } from '../i18n/I18nContext';

export function ProvidersPage() {
  const { t } = useI18n();
  const [items, setItems] = useState<NotificationProvider[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [editingId, setEditingId] = useState<string | 'new' | null>(null);
  const [chats, setChats] = useState<TelegramChatHit[] | null>(null);

  const load = useCallback(async () => {
    setError(null);
    try {
      const res = await api.providers.list();
      setItems(res.items);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setLoading(false);
    }
  }, [t.errors.network]);

  useEffect(() => {
    void load();
  }, [load]);

  async function testConnection(id: string) {
    setError(null);
    setSuccess(null);
    try {
      const res = await api.providers.test(id);
      setSuccess(res.message || (res.ok ? t.common.success : t.common.error));
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }

  async function discoverChats(id: string) {
    setError(null);
    setSuccess(null);
    try {
      const res = await api.providers.telegramChats(id);
      setChats(res.items);
      if (res.items.length === 0) {
        setSuccess(t.providers.noChats);
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }

  return (
    <div className="page">
      <PageHeader
        title={t.providers.title}
        actions={
          <>
            <button type="button" className="btn btn-secondary" onClick={() => void load()}>
              {t.common.refresh}
            </button>
            <button type="button" className="btn btn-primary" onClick={() => setEditingId('new')}>
              {t.providers.create}
            </button>
          </>
        }
      />
      <ErrorBanner message={error} onDismiss={() => setError(null)} />
      {success ? <div className="alert alert-success">{success}</div> : null}
      {editingId ? (
        <ProviderForm
          provider={editingId === 'new' ? null : items.find((p) => p.id === editingId) ?? null}
          onCancel={() => setEditingId(null)}
          onSaved={async () => {
            setEditingId(null);
            await load();
          }}
        />
      ) : null}
      {chats && chats.length > 0 ? (
        <div className="card">
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>chat_id</th>
                  <th>username</th>
                  <th>name</th>
                  <th>text</th>
                </tr>
              </thead>
              <tbody>
                {chats.map((c) => (
                  <tr key={c.chat_id}>
                    <td className="mono">{c.chat_id}</td>
                    <td className="mono">{c.username ? `@${c.username}` : '—'}</td>
                    <td>{[c.first_name, c.last_name].filter(Boolean).join(' ') || '—'}</td>
                    <td className="mono">{c.text || '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      ) : null}
      <div className="card">
        {loading ? <p className="muted">{t.common.loading}</p> : null}
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t.providers.name}</th>
                <th>{t.providers.kind}</th>
                <th>{t.common.status}</th>
                <th>{t.providers.health}</th>
                <th>{t.providers.lastChecked}</th>
                <th>{t.common.actions}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((p) => (
                <tr key={p.id}>
                  <td>{p.name}</td>
                  <td>{p.kind === 'telegram' ? t.providers.telegram : t.providers.smtp}</td>
                  <td>{p.enabled ? t.common.enabled : t.common.disabled}</td>
                  <td>{p.last_health}</td>
                  <td>
                    {p.last_checked_at
                      ? new Date(p.last_checked_at).toLocaleString()
                      : t.common.notAvailable}
                  </td>
                  <td>
                    <div className="inline-actions">
                      <button
                        type="button"
                        className="btn btn-sm btn-secondary"
                        onClick={() => setEditingId(p.id)}
                      >
                        {t.common.edit}
                      </button>
                      <button
                        type="button"
                        className="btn btn-sm btn-primary"
                        onClick={() => void testConnection(p.id)}
                      >
                        {t.providers.testConnection}
                      </button>
                      {p.kind === 'telegram' ? (
                        <button
                          type="button"
                          className="btn btn-sm btn-secondary"
                          onClick={() => void discoverChats(p.id)}
                        >
                          {t.providers.discoverChats}
                        </button>
                      ) : null}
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

function ProviderForm({
  provider,
  onCancel,
  onSaved,
}: {
  provider: NotificationProvider | null;
  onCancel: () => void;
  onSaved: () => void | Promise<void>;
}) {
  const { t } = useI18n();
  const [draftKind, setDraftKind] = useState<ProviderKind>('telegram');
  const kind: ProviderKind = provider?.kind ?? draftKind;
  const [name, setName] = useState(provider?.name ?? '');
  const [enabled, setEnabled] = useState(provider?.enabled ?? true);
  const [botToken, setBotToken] = useState('');
  const [botUsername, setBotUsername] = useState(provider?.config?.bot_username ?? '');
  const [smtpHost, setSmtpHost] = useState(provider?.config?.smtp_host ?? '');
  const [smtpPort, setSmtpPort] = useState(String(provider?.config?.smtp_port ?? 587));
  const [smtpFrom, setSmtpFrom] = useState(provider?.config?.smtp_from ?? '');
  const [smtpPassword, setSmtpPassword] = useState('');
  const [smtpTls, setSmtpTls] = useState(provider?.config?.smtp_tls ?? true);
  const [error, setError] = useState<string | null>(null);

  const secretPlaceholder = t.providers.secretPlaceholder;
  const hasBotToken = provider?.config?.has_bot_token;
  const hasSmtpPassword = provider?.config?.has_smtp_password;

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    const config: Record<string, string | number | boolean> = {};
    if (kind === 'telegram') {
      if (botToken) config.bot_token = botToken;
      if (botUsername) config.bot_username = botUsername;
    } else {
      config.smtp_host = smtpHost;
      config.smtp_port = Number(smtpPort) || 587;
      config.smtp_from = smtpFrom;
      config.smtp_tls = smtpTls;
      if (smtpPassword) config.smtp_password = smtpPassword;
    }

    try {
      if (provider) {
        await api.providers.update(provider.id, { name, enabled, config });
      } else {
        if (kind === 'telegram' && !botToken) {
          setError(t.providers.botToken);
          return;
        }
        if (kind === 'smtp' && !smtpPassword) {
          setError(t.providers.smtpPassword);
          return;
        }
        await api.providers.create({ kind, name, enabled, config });
      }
      setBotToken('');
      setSmtpPassword('');
      await onSaved();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }

  return (
    <div className="card">
      <form onSubmit={(e) => void onSubmit(e)}>
        {error ? <div className="alert alert-error">{error}</div> : null}
        {!provider ? (
          <div className="field">
            <label>{t.providers.kind}</label>
            <select value={kind} onChange={(e) => setDraftKind(e.target.value as ProviderKind)}>
              <option value="telegram">{t.providers.telegram}</option>
              <option value="smtp">{t.providers.smtp}</option>
            </select>
          </div>
        ) : null}
        <div className="field">
          <label>{t.providers.name}</label>
          <input required value={name} onChange={(e) => setName(e.target.value)} />
        </div>
        <EnabledField enabled={enabled} setEnabled={setEnabled} label={t.common.enabled} />
        {kind === 'telegram' ? (
          <>
            <div className="field">
              <label>{t.providers.botToken}</label>
              <input
                type="password"
                autoComplete="new-password"
                value={botToken}
                placeholder={provider && hasBotToken ? secretPlaceholder : undefined}
                onChange={(e) => setBotToken(e.target.value)}
              />
            </div>
            <div className="field">
              <label>{t.providers.botUsername}</label>
              <input value={botUsername} onChange={(e) => setBotUsername(e.target.value)} />
            </div>
          </>
        ) : (
          <>
            <div className="field">
              <label>{t.providers.smtpHost}</label>
              <input required value={smtpHost} onChange={(e) => setSmtpHost(e.target.value)} />
            </div>
            <div className="field">
              <label>{t.providers.smtpPort}</label>
              <input value={smtpPort} onChange={(e) => setSmtpPort(e.target.value)} />
            </div>
            <div className="field">
              <label>{t.providers.smtpFrom}</label>
              <input value={smtpFrom} onChange={(e) => setSmtpFrom(e.target.value)} />
            </div>
            <div className="field">
              <label>{t.providers.smtpPassword}</label>
              <input
                type="password"
                autoComplete="new-password"
                value={smtpPassword}
                placeholder={provider && hasSmtpPassword ? secretPlaceholder : undefined}
                onChange={(e) => setSmtpPassword(e.target.value)}
              />
            </div>
            <label style={{ display: 'flex', gap: '0.5rem', alignItems: 'center', marginBottom: '0.85rem' }}>
              <input
                type="checkbox"
                checked={smtpTls}
                onChange={(e) => setSmtpTls(e.target.checked)}
              />
              {t.providers.smtpTls}
            </label>
          </>
        )}
        <div className="inline-actions">
          <button type="submit" className="btn btn-primary">
            {t.common.save}
          </button>
          <button type="button" className="btn btn-secondary" onClick={onCancel}>
            {t.common.cancel}
          </button>
        </div>
      </form>
    </div>
  );
}

function EnabledField({
  enabled,
  setEnabled,
  label,
}: {
  enabled: boolean;
  setEnabled: (v: boolean) => void;
  label: string;
}) {
  return (
    <label style={{ display: 'flex', gap: '0.5rem', alignItems: 'center', marginBottom: '0.85rem' }}>
      <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
      {label}
    </label>
  );
}