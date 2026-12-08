import { NavLink, Outlet } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';
import { useI18n } from '../i18n/I18nContext';

type NavKey =
  | 'dashboard'
  | 'approvals'
  | 'devices'
  | 'deploy'
  | 'users'
  | 'providers'
  | 'roles'
  | 'security'
  | 'audit'
  | 'updates';

const sections: { titleKey: 'ops' | 'directory' | 'system'; items: { to: string; end?: boolean; key: NavKey }[] }[] = [
  {
    titleKey: 'ops',
    items: [
      { to: '/', end: true, key: 'dashboard' },
      { to: '/approvals', key: 'approvals' },
      { to: '/deploy', key: 'deploy' },
      { to: '/devices', key: 'devices' },
    ],
  },
  {
    titleKey: 'directory',
    items: [
      { to: '/users', key: 'users' },
      { to: '/providers', key: 'providers' },
      { to: '/roles', key: 'roles' },
    ],
  },
  {
    titleKey: 'system',
    items: [
      { to: '/security', key: 'security' },
      { to: '/audit', key: 'audit' },
      { to: '/updates', key: 'updates' },
    ],
  },
];

export function Layout() {
  const { admin, logout } = useAuth();
  const { t, locale, setLocale } = useI18n();

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="sidebar-brand">
          <strong>{t.app.name}</strong>
          <span>{t.app.console}</span>
        </div>
        <nav>
          {sections.map((section) => (
            <div className="nav-section" key={section.titleKey}>
              <div className="nav-section-title">{t.navSections[section.titleKey]}</div>
              {section.items.map((item) => (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.end}
                  className={({ isActive }) => `nav-link${isActive ? ' active' : ''}`}
                >
                  {t.nav[item.key]}
                </NavLink>
              ))}
            </div>
          ))}
        </nav>
        <div className="sidebar-footer">
          {admin?.email ? (
            <div style={{ fontSize: '0.74rem', opacity: 0.8, wordBreak: 'break-all' }}>{admin.email}</div>
          ) : null}
          <div className="lang-toggle">
            <button type="button" className={locale === 'ru' ? 'active' : ''} onClick={() => setLocale('ru')}>
              RU
            </button>
            <button type="button" className={locale === 'en' ? 'active' : ''} onClick={() => setLocale('en')}>
              EN
            </button>
          </div>
          <button type="button" className="btn btn-secondary btn-sm" onClick={() => void logout()}>
            {t.nav.logout}
          </button>
        </div>
      </aside>
      <main className="main">
        <Outlet />
      </main>
    </div>
  );
}
