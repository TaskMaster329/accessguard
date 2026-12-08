import { FormEvent, useCallback, useEffect, useState } from 'react';
import { api, ApiError } from '../api/api';
import type { Permission, Role } from '../api/types';
import { ErrorBanner } from '../components/ErrorBanner';
import { PageHeader } from '../components/PageHeader';
import { useI18n } from '../i18n/I18nContext';

export function RolesPage() {
  const { t } = useI18n();
  const [roles, setRoles] = useState<Role[]>([]);
  const [permissions, setPermissions] = useState<Permission[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [showCreate, setShowCreate] = useState(false);
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [selected, setSelected] = useState<string[]>([]);

  const load = useCallback(async () => {
    setError(null);
    try {
      const [r, p] = await Promise.all([api.roles.list(), api.roles.permissions()]);
      setRoles(r.items);
      setPermissions(p.items);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }, [t.errors.network]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onCreate(e: FormEvent) {
    e.preventDefault();
    try {
      await api.roles.create({ name, description, permissions: selected });
      setShowCreate(false);
      setName('');
      setDescription('');
      setSelected([]);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : t.errors.network);
    }
  }

  function togglePerm(code: string) {
    setSelected((prev) =>
      prev.includes(code) ? prev.filter((c) => c !== code) : [...prev, code],
    );
  }

  return (
    <div className="page">
      <PageHeader
        title={t.roles.title}
        actions={
          <>
            <button type="button" className="btn btn-secondary" onClick={() => void load()}>
              {t.common.refresh}
            </button>
            <button type="button" className="btn btn-primary" onClick={() => setShowCreate((v) => !v)}>
              {t.roles.create}
            </button>
          </>
        }
      />
      <ErrorBanner message={error} onDismiss={() => setError(null)} />
      {showCreate ? (
        <div className="card">
          <form onSubmit={(e) => void onCreate(e)}>
            <div className="field">
              <label>{t.roles.name}</label>
              <input required value={name} onChange={(e) => setName(e.target.value)} />
            </div>
            <div className="field">
              <label>{t.roles.description}</label>
              <input value={description} onChange={(e) => setDescription(e.target.value)} />
            </div>
            <fieldset style={{ border: 'none', padding: 0, margin: '0 0 1rem' }}>
              <legend style={{ fontWeight: 600, marginBottom: '0.5rem' }}>{t.roles.permissions}</legend>
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(220px, 1fr))', gap: '0.35rem' }}>
                {permissions.map((perm) => (
                  <label key={perm.code} style={{ display: 'flex', gap: '0.35rem', fontSize: '0.88rem' }}>
                    <input
                      type="checkbox"
                      checked={selected.includes(perm.code)}
                      onChange={() => togglePerm(perm.code)}
                    />
                    <span>
                      <code>{perm.code}</code>
                      <br />
                      <span style={{ color: 'var(--color-text-muted)' }}>{perm.description}</span>
                    </span>
                  </label>
                ))}
              </div>
            </fieldset>
            <div className="inline-actions">
              <button type="submit" className="btn btn-primary">
                {t.common.create}
              </button>
              <button type="button" className="btn btn-secondary" onClick={() => setShowCreate(false)}>
                {t.common.cancel}
              </button>
            </div>
          </form>
        </div>
      ) : null}
      <div className="card">
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t.roles.name}</th>
                <th>{t.roles.description}</th>
                <th>{t.roles.permissions}</th>
                <th>{t.roles.system}</th>
              </tr>
            </thead>
            <tbody>
              {roles.map((role) => (
                <tr key={role.id}>
                  <td>{role.name}</td>
                  <td>{role.description}</td>
                  <td>
                    <code style={{ fontSize: '0.78rem' }}>{role.permissions.join(', ')}</code>
                  </td>
                  <td>{role.is_system ? t.common.yes : t.common.no}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}