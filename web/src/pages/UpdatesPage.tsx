import { useCallback, useEffect, useState } from 'react';
import { api, ApiError } from '../api/api';
import type { AgentRelease, ServerUpdateStatus } from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { useI18n } from '../i18n/I18nContext';

export function UpdatesPage() {
  const { t } = useI18n();
  const [items, setItems] = useState<AgentRelease[]>([]);
  const [server, setServer] = useState<ServerUpdateStatus | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setError(null);
    try {
      const [rels, st] = await Promise.all([
        api.updates.list(),
        api.updates.serverStatus(),
      ]);
      setItems(rels.items);
      setServer(st);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setLoading(false);
    }
  }, [t.errors.network]);

  useEffect(() => {
    void load();
    const id = window.setInterval(() => {
      void api.updates.serverStatus().then(setServer).catch(() => undefined);
    }, 4000);
    return () => window.clearInterval(id);
  }, [load]);

  async function check() {
    setBusy(true);
    setError(null);
    try {
      setServer(await api.updates.serverCheck());
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setBusy(false);
    }
  }

  async function apply(hard: boolean) {
    setBusy(true);
    setError(null);
    try {
      if (hard) await api.updates.serverApplyHard();
      else await api.updates.serverApply();
      setServer(await api.updates.serverStatus());
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="page">
      <PageHeader
        title={t.updates.title}
        actions={
          <button type="button" className="btn btn-secondary" onClick={() => void load()}>
            {t.common.refresh}
          </button>
        }
      />
      <ErrorBanner message={error} onDismiss={() => setError(null)} />

      <div className="card" style={{ marginBottom: '1.25rem' }}>
        <h2 style={{ marginTop: 0 }}>{t.updates.serverTitle}</h2>
        {loading && !server ? <p>{t.common.loading}</p> : null}
        {server ? (
          <>
            <p>
              {t.updates.current}: <strong>{server.current_version}</strong>
              {server.latest_version ? (
                <>
                  {' · '}
                  {t.updates.latest}: <strong>{server.latest_version}</strong>
                </>
              ) : null}
            </p>
            <p style={{ color: 'var(--muted)' }}>{server.message || server.error}</p>
            {server.progress ? (
              <p>
                {server.progress.percent ?? 0}% · {server.progress.phase} — {server.progress.message}
              </p>
            ) : null}
            <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
              <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => void check()}>
                {t.updates.check}
              </button>
              <button
                type="button"
                className="btn btn-primary"
                disabled={busy || (!server.update_available && !server.update_pending)}
                onClick={() => void apply(false)}
              >
                {t.updates.apply}
              </button>
              <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => void apply(true)}>
                {t.updates.hard}
              </button>
              {server.html_url ? (
                <a className="btn btn-secondary" href={server.html_url} target="_blank" rel="noreferrer">
                  GitHub
                </a>
              ) : null}
            </div>
          </>
        ) : null}
      </div>

      <div className="card">
        <h2 style={{ marginTop: 0 }}>{t.updates.agentsTitle}</h2>
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t.updates.version}</th>
                <th>{t.updates.os}</th>
                <th>{t.updates.channel}</th>
                <th>{t.updates.checksum}</th>
                <th>{t.updates.released}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((rel) => (
                <tr key={rel.id}>
                  <td>{rel.version}</td>
                  <td>{rel.os_family}</td>
                  <td>{rel.channel}</td>
                  <td>
                    <code style={{ fontSize: '0.75rem' }}>{rel.checksum_sha256.slice(0, 16)}…</code>
                  </td>
                  <td>{new Date(rel.created_at).toLocaleDateString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
