import { FormEvent, useCallback, useEffect, useState } from 'react';
import { api, ApiError } from '../api/api';
import type { TelegramProbeResult, User } from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { StatusBadge } from '../components/StatusBadge';
import { useI18n } from '../i18n/I18nContext';

export function UsersPage() {
  const { t } = useI18n();
  const [items, setItems] = useState<User[]>([]);
  const [q, setQ] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [showCreate, setShowCreate] = useState(false);
  const [editId, setEditId] = useState<string | null>(null);
  const [username, setUsername] = useState('');
  const [domain, setDomain] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [email, setEmail] = useState('');
  const [telegramChatId, setTelegramChatId] = useState('');
  const [probeUserId, setProbeUserId] = useState<string | null>(null);
  const [probeResult, setProbeResult] = useState<TelegramProbeResult | null>(null);

  const load = useCallback(async () => {
    setError(null);
    try {
      const res = await api.users.list({ q: q || undefined });
      setItems(res.items);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setLoading(false);
    }
  }, [q, t.errors.network]);

  useEffect(() => {
    void load();
  }, [load]);

  function resetForm() {
    setUsername('');
    setDomain('');
    setDisplayName('');
    setEmail('');
    setTelegramChatId('');
    setEditId(null);
    setShowCreate(false);
  }

  function startEdit(u: User) {
    setEditId(u.id);
    setShowCreate(true);
    setUsername(u.username);
    setDomain(u.domain || '');
    setDisplayName(u.display_name || '');
    setEmail(u.email || '');
    setTelegramChatId(u.telegram_chat_id || '');
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    try {
      if (editId) {
        await api.users.update(editId, {
          display_name: displayName,
          email,
          telegram_chat_id: telegramChatId,
        });
      } else {
        await api.users.create({
          username: username.trim(),
          domain: domain.trim(),
          display_name: displayName.trim(),
          email: email.trim(),
          telegram_chat_id: telegramChatId.trim(),
        });
      }
      resetForm();
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }

  async function toggleStatus(user: User) {
    const next = user.status === 'active' ? 'blocked' : 'active';
    try {
      const updated = await api.users.update(user.id, { status: next });
      setItems((prev) => prev.map((u) => (u.id === updated.id ? updated : u)));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }

  async function runTelegramTest(user: User) {
    setError(null);
    setProbeUserId(user.id);
    setProbeResult(null);
    try {
      const res = await api.users.telegramTest(user.id);
      setProbeResult(res);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
      setProbeResult(null);
    } finally {
      setProbeUserId(null);
    }
  }

  function probeLabel(res: TelegramProbeResult): string {
    if (res.status === 'answered') {
      const btn = res.action === 'ok' ? '✅ OK' : res.action === 'fail' ? '❌ Fail' : res.action || '';
      return `${t.users.telegramTestOk}${btn ? ` · ${btn}` : ''} · ${res.elapsed_ms}ms`;
    }
    if (res.status === 'timeout') return `${t.users.telegramTestTimeout} · ${res.elapsed_ms}ms`;
    return `${t.users.telegramTestFail}${res.message ? `: ${res.message}` : ''} · ${res.elapsed_ms}ms`;
  }

  return (
    <div className="page">
      <PageHeader
        title={t.users.title}
        actions={
          <>
            <button type="button" className="btn btn-secondary" onClick={() => void load()}>
              {t.common.refresh}
            </button>
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => {
                resetForm();
                setShowCreate(true);
              }}
            >
              {t.users.create}
            </button>
          </>
        }
      />
      <ErrorBanner message={error} onDismiss={() => setError(null)} />

      {probeUserId ? (
        <div className="alert alert-success">{t.users.telegramTestWaiting}</div>
      ) : null}
      {probeResult ? (
        <div className={`alert ${probeResult.ok ? 'alert-success' : 'alert-error'}`}>
          {probeLabel(probeResult)}
        </div>
      ) : null}

      {showCreate ? (
        <div className="card">
          <h3>{editId ? t.users.edit : t.users.create}</h3>
          <form onSubmit={(e) => void onSubmit(e)}>
            {!editId ? (
              <>
                <div className="field">
                  <label>{t.users.username}</label>
                  <input required value={username} onChange={(e) => setUsername(e.target.value)} />
                </div>
                <div className="field">
                  <label>{t.users.domain}</label>
                  <input value={domain} onChange={(e) => setDomain(e.target.value)} />
                </div>
              </>
            ) : null}
            <div className="field">
              <label>{t.users.displayName}</label>
              <input value={displayName} onChange={(e) => setDisplayName(e.target.value)} />
            </div>
            <div className="field">
              <label>{t.users.email}</label>
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} />
            </div>
            <div className="field">
              <label>{t.users.telegramChatId}</label>
              <input value={telegramChatId} onChange={(e) => setTelegramChatId(e.target.value)} />
            </div>
            <div className="inline-actions">
              <button type="button" className="btn btn-secondary" onClick={resetForm}>
                {t.common.cancel}
              </button>
              <button type="submit" className="btn btn-primary">
                {t.common.save}
              </button>
            </div>
          </form>
        </div>
      ) : null}

      <div className="card">
        <div className="toolbar">
          <input
            placeholder={t.common.search}
            value={q}
            onChange={(e) => setQ(e.target.value)}
            style={{ flex: 1 }}
          />
          <button type="button" className="btn btn-secondary btn-sm" onClick={() => void load()}>
            {t.common.search}
          </button>
        </div>
        {loading ? <p className="muted">{t.common.loading}</p> : null}
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t.users.username}</th>
                <th>{t.users.domain}</th>
                <th>{t.users.displayName}</th>
                <th>{t.users.telegramChatId}</th>
                <th>{t.common.status}</th>
                <th>{t.common.actions}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((u) => (
                <tr key={u.id}>
                  <td>{u.username}</td>
                  <td>{u.domain || '—'}</td>
                  <td>{u.display_name}</td>
                  <td className="mono">{u.telegram_chat_id || '—'}</td>
                  <td>
                    <StatusBadge status={u.status} />
                  </td>
                  <td>
                    <div className="inline-actions">
                      <button type="button" className="btn btn-sm btn-secondary" onClick={() => startEdit(u)}>
                        {t.common.edit}
                      </button>
                      {u.telegram_chat_id ? (
                        <button
                          type="button"
                          className="btn btn-sm btn-primary"
                          disabled={probeUserId !== null}
                          onClick={() => void runTelegramTest(u)}
                        >
                          {probeUserId === u.id ? '…' : t.users.telegramTest}
                        </button>
                      ) : null}
                      {u.status !== 'deleted' ? (
                        <button
                          type="button"
                          className="btn btn-sm btn-secondary"
                          onClick={() => void toggleStatus(u)}
                        >
                          {u.status === 'active' ? t.users.block : t.users.activate}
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
