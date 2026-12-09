import { useCallback, useEffect, useMemo, useState } from 'react';
import { api, ApiError } from '../api/api';
import type {
  AgentFleetProgress,
  AgentFleetRow,
  AgentRelease,
  ServerUpdateStatus,
  UpdateProgressStep,
} from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { StatusBadge } from '../components/StatusBadge';
import { useI18n } from '../i18n/I18nContext';
import { Link } from 'react-router-dom';

const FALLBACK_STEPS: UpdateProgressStep[] = [
  { id: 'queued', title: 'Очередь', desc: 'Маркер update.requested, ждём systemd' },
  { id: 'backup', title: 'Бэкап', desc: 'Дамп PostgreSQL в backups/' },
  { id: 'fetch', title: 'Код', desc: 'git fetch / checkout релиза' },
  { id: 'build', title: 'Сборка', desc: 'docker compose build' },
  { id: 'tls', title: 'TLS', desc: 'Проверка сертификата nginx' },
  { id: 'restart', title: 'Рестарт', desc: 'Перезапуск accessguard.service' },
  { id: 'health', title: 'Health', desc: 'Проверка /api/health' },
  { id: 'complete', title: 'Готово', desc: 'Обновление завершено' },
];

function phaseIndex(phase: string | undefined, steps: UpdateProgressStep[]): number {
  if (!phase) return -1;
  const map: Record<string, string> = {
    queued: 'queued',
    hard: 'queued',
    backup: 'backup',
    fetch: 'fetch',
    prepare: 'fetch',
    build: 'build',
    tls: 'tls',
    restart: 'restart',
    health: 'health',
    rollback: 'health',
    complete: 'complete',
    failed: 'complete',
  };
  const id = map[phase] || phase;
  return steps.findIndex((s) => s.id === id);
}

export function UpdatesPage() {
  const { t } = useI18n();
  const [items, setItems] = useState<AgentRelease[]>([]);
  const [fleet, setFleet] = useState<AgentFleetRow[]>([]);
  const [fleetProgress, setFleetProgress] = useState<AgentFleetProgress | null>(null);
  const [server, setServer] = useState<ServerUpdateStatus | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [rolloutMsg, setRolloutMsg] = useState<string | null>(null);

  const load = useCallback(async () => {
    setError(null);
    try {
      const [rels, st, fl] = await Promise.all([
        api.updates.list(),
        api.updates.serverStatus(),
        api.updates.fleet(),
      ]);
      setItems(rels.items);
      setServer(st);
      setFleet(fl.items);
      setFleetProgress(fl.progress ?? null);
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
    }, 5000);
    return () => window.clearInterval(id);
  }, [load]);

  // Poll fleet while agent updates are in flight.
  useEffect(() => {
    if (!fleetProgress?.active) return;
    const id = window.setInterval(() => {
      void api.updates
        .fleet()
        .then((fl) => {
          setFleet(fl.items);
          setFleetProgress(fl.progress ?? null);
        })
        .catch(() => undefined);
    }, 3000);
    return () => window.clearInterval(id);
  }, [fleetProgress?.active]);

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

  async function rollout(deviceId?: string) {
    setBusy(true);
    setError(null);
    setRolloutMsg(null);
    try {
      const res = await api.updates.rollout(deviceId ? { device_id: deviceId } : {});
      setRolloutMsg(`${t.updates.rolloutOk}: ${res.queued}`);
      const fl = await api.updates.fleet();
      setFleet(fl.items);
      setFleetProgress(fl.progress ?? { percent: 5, phase: 'queued', active: res.queued, outdated: 0, queued: res.queued, delivered: 0, applying: 0, done: 0, failed: 0 });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    } finally {
      setBusy(false);
    }
  }

  const progress = server?.progress;
  const steps = progress?.steps?.length ? progress.steps : FALLBACK_STEPS;
  const activeIdx = useMemo(() => {
    if (progress?.step && progress.step > 0) return Math.min(progress.step - 1, steps.length - 1);
    return phaseIndex(progress?.phase, steps);
  }, [progress, steps]);
  const percent = Math.max(0, Math.min(100, progress?.percent ?? 0));
  const running = Boolean(progress && !progress.done);
  const failed = progress?.phase === 'failed' || Boolean(progress?.error);
  const done = Boolean(progress?.done && !failed);

  const canApply = Boolean(
    server && (server.update_available || server.update_pending || (server.latest_version && server.cached)),
  );

  const fleetSteps: UpdateProgressStep[] = useMemo(
    () => [
      { id: 'queued', title: t.updates.fleetStepQueued, desc: t.updates.fleetStepQueuedDesc },
      { id: 'delivered', title: t.updates.fleetStepDelivered, desc: t.updates.fleetStepDeliveredDesc },
      { id: 'applying', title: t.updates.fleetStepApplying, desc: t.updates.fleetStepApplyingDesc },
      { id: 'done', title: t.updates.fleetStepDone, desc: t.updates.fleetStepDoneDesc },
    ],
    [t.updates],
  );
  const fleetActiveIdx = useMemo(() => {
    const phase = fleetProgress?.phase;
    if (!phase || phase === 'idle') return -1;
    if (phase === 'failed') return fleetSteps.length - 1;
    return fleetSteps.findIndex((s) => s.id === phase);
  }, [fleetProgress?.phase, fleetSteps]);
  const fleetPercent = Math.max(0, Math.min(100, fleetProgress?.percent ?? 0));
  const fleetRunning = Boolean(fleetProgress && (fleetProgress.active ?? 0) > 0);
  const fleetFailed = fleetProgress?.phase === 'failed';
  const fleetDone = Boolean(fleetProgress?.done_flag && !fleetFailed);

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

      <div className="card" style={{ marginBottom: '1rem' }}>
        <h2 style={{ marginTop: 0 }}>{t.updates.serverTitle}</h2>
        {loading && !server ? <p className="muted">{t.common.loading}</p> : null}
        {server ? (
          <>
            <div className="update-meta">
              <div>
                <span className="muted">{t.updates.current}</span>
                <strong> {server.current_version}</strong>
              </div>
              <div>
                <span className="muted">{t.updates.latest}</span>
                <strong> {server.latest_version || '—'}</strong>
              </div>
              {server.repository ? <div className="muted mono">{server.repository}</div> : null}
            </div>

            {server.error && !server.cached ? (
              <div className="alert alert-error" style={{ marginTop: '0.75rem' }}>
                {server.message || server.error}
              </div>
            ) : null}
            {server.warning || (server.error && server.cached) ? (
              <div className="alert alert-success" style={{ marginTop: '0.75rem' }}>
                {server.message}
                {server.warning ? ` · ${server.warning}` : ''}
                {server.cached ? ` · cache ${server.cache_age_sec ?? 0}s` : ''}
              </div>
            ) : null}
            {!server.error && !server.warning ? (
              <p className="muted" style={{ marginTop: '0.5rem' }}>
                {server.message}
              </p>
            ) : null}

            <div className="update-toolbar">
              {steps.map((step, i) => {
                let state: 'todo' | 'active' | 'done' | 'fail' = 'todo';
                if (failed && i === activeIdx) state = 'fail';
                else if (done || (activeIdx >= 0 && i < activeIdx)) state = 'done';
                else if (running && i === activeIdx) state = 'active';
                else if (done && i === steps.length - 1) state = 'done';
                return (
                  <div key={step.id} className={`update-step ${state}`}>
                    <div className="update-step-index">{i + 1}</div>
                    <div className="update-step-body">
                      <div className="update-step-title">{step.title}</div>
                      <div className="update-step-desc">{step.desc}</div>
                    </div>
                  </div>
                );
              })}
            </div>

            {(running || done || failed) && progress ? (
              <div className="update-progress">
                <div className="update-progress-bar">
                  <div
                    className={`update-progress-fill${failed ? ' bad' : done ? ' ok' : ''}`}
                    style={{ width: `${failed ? 100 : percent}%` }}
                  />
                </div>
                <div className="update-progress-label">
                  <span>
                    {percent}% · {progress.phase}
                  </span>
                  <span>{progress.message}</span>
                </div>
              </div>
            ) : (
              <p className="muted">{t.updates.idleHint}</p>
            )}

            <div className="inline-actions" style={{ marginTop: '0.85rem' }}>
              <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => void check()}>
                {t.updates.check}
              </button>
              <button
                type="button"
                className="btn btn-primary"
                disabled={busy || (!canApply && !server.update_pending)}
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

      <div className="card" style={{ marginBottom: '1rem' }}>
        <div className="dash-panel-head">
          <h2 style={{ margin: 0 }}>{t.updates.fleetTitle}</h2>
          <button
            type="button"
            className="btn btn-primary btn-sm"
            disabled={busy}
            onClick={() => void rollout()}
          >
            {t.updates.rollout}
          </button>
        </div>
        {rolloutMsg ? <p className="muted">{rolloutMsg}</p> : null}
        <p className="muted">{t.updates.publishHint}</p>

        <div className="update-toolbar">
          {fleetSteps.map((step, i) => {
            let state: 'todo' | 'active' | 'done' | 'fail' = 'todo';
            if (fleetFailed && i === fleetActiveIdx) state = 'fail';
            else if (fleetDone || (fleetActiveIdx >= 0 && i < fleetActiveIdx)) state = 'done';
            else if (fleetRunning && i === fleetActiveIdx) state = 'active';
            else if (fleetDone && i === fleetSteps.length - 1) state = 'done';
            return (
              <div key={step.id} className={`update-step ${state}`}>
                <div className="update-step-index">{i + 1}</div>
                <div className="update-step-body">
                  <div className="update-step-title">{step.title}</div>
                  <div className="update-step-desc">{step.desc}</div>
                </div>
              </div>
            );
          })}
        </div>

        {fleetRunning || fleetDone || fleetFailed ? (
          <div className="update-progress">
            <div className="update-progress-bar">
              <div
                className={`update-progress-fill${fleetFailed ? ' bad' : fleetDone ? ' ok' : ''}`}
                style={{ width: `${fleetFailed ? 100 : fleetPercent}%` }}
              />
            </div>
            <div className="update-progress-label">
              <span>
                {fleetPercent}% · {fleetProgress?.phase}
                {fleetProgress?.active ? ` · active ${fleetProgress.active}` : ''}
              </span>
              <span>{fleetProgress?.message}</span>
            </div>
          </div>
        ) : (
          <p className="muted">{t.updates.fleetIdleHint}</p>
        )}

        <div className="table-wrap" style={{ marginTop: '0.75rem' }}>
          <table className="data-table">
            <thead>
              <tr>
                <th>{t.devices.name}</th>
                <th>{t.updates.os}</th>
                <th>{t.updates.current}</th>
                <th>{t.updates.latest}</th>
                <th>{t.common.status}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {fleet.map((row) => {
                const phase = row.update?.phase || 'idle';
                const phaseLabel =
                  phase === 'queued'
                    ? t.updates.fleetPhaseQueued
                    : phase === 'delivered'
                      ? t.updates.fleetPhaseDelivered
                      : phase === 'applying'
                        ? t.updates.fleetPhaseApplying
                        : phase === 'done'
                          ? t.updates.fleetPhaseDone
                          : phase === 'failed'
                            ? t.updates.fleetPhaseFailed
                            : null;
                return (
                  <tr key={row.id}>
                    <td>
                      <Link to={`/devices/${row.id}`}>{row.name}</Link>
                      <div className="muted mono">{row.hostname}</div>
                    </td>
                    <td>{row.os_family || '—'}</td>
                    <td className="mono">{row.agent_version || '—'}</td>
                    <td className="mono">
                      {row.latest_version || '—'}{' '}
                      {row.outdated ? (
                        <span className="badge badge-offline">{t.updates.outdated}</span>
                      ) : row.latest_version ? (
                        <span className="badge badge-active">{t.updates.upToDate}</span>
                      ) : null}
                    </td>
                    <td>
                      <StatusBadge status={row.status} />{' '}
                      {row.online ? (
                        <span className="badge badge-active">{t.devices.online}</span>
                      ) : (
                        <span className="badge badge-offline">{t.devices.offline}</span>
                      )}
                      {row.update?.active || (phase !== 'idle' && phase !== 'done') ? (
                        <>
                          {' '}
                          <span
                            className={`badge ${phase === 'failed' ? 'badge-offline' : 'badge-pending'}`}
                          >
                            {phaseLabel || t.updates.fleetUpdating}
                            {row.update?.target_version ? ` → ${row.update.target_version}` : ''}
                          </span>
                        </>
                      ) : null}
                    </td>
                    <td>
                      {row.outdated && !row.update?.active ? (
                        <button
                          type="button"
                          className="btn btn-sm btn-secondary"
                          disabled={busy}
                          onClick={() => void rollout(row.id)}
                        >
                          {t.updates.rolloutOne}
                        </button>
                      ) : null}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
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
