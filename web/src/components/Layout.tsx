import { NavLink, Outlet } from 'react-router-dom';
import { useAuth } from '../auth/AuthContext';
import { useI18n } from '../i18n/I18nContext';

const navItems = [
  { to: '/', end: true, key: 'dashboard' as const },
  { to: '/devices', end: false, key: 'devices' as const },
  { to: '/users', end: false, key: 'users' as const },
  { to: '/approvals', end: false, key: 'approvals' as const },
  { to: '/providers', end: false, key: 'providers' as const },
  { to: '/roles', end: false, key: 'roles' as const },
  { to: '/security', end: false, key: 'security' as const },
  { to: '/audit', end: false, key: 'audit' as const },
  { to: '/updates', end: false, key: 'updates' as const },
];

export function Layout() {
  const { admin, logout } = useAuth();
  const { t, locale, setLocale } = useI18n();

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="sidebar-brand">
          <strong>{t.app.name}</strong>
          <span>{t.app.tagline}</span>
        </div>
        <nav>
          {navItems.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              className={({ isActive }) => `nav-link${isActive ? ' active' : ''}`}
            >
              {t.nav[item.key]}
            </NavLink>
          ))}
        </nav>
        <div className="sidebar-footer">
          <SidebarUser email={admin?.email} />
          <div className="lang-toggle">
            <button
              type="button"
              className={locale === 'ru' ? 'active' : ''}
              onClick={() => setLocale('ru')}
            >
              RU
            </button>
            <button
              type="button"
              className={locale === 'en' ? 'active' : ''}
              onClick={() => setLocale('en')}
            >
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

function SidebarUser({ email }: { email?: string }) {
  if (!email) return null;
  return (
    <div style={{ fontSize: '0.78rem', opacity: 0.85, wordBreak: 'break-all' }}>{email}</div>
  );
}