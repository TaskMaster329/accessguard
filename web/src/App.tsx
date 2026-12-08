import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { useAuth } from './auth/AuthContext';
import { Layout } from './components/Layout';
import { ApprovalsPage } from './pages/ApprovalsPage';
import { AuditPage } from './pages/AuditPage';
import { DashboardPage } from './pages/DashboardPage';
import { DeviceDetailPage } from './pages/DeviceDetailPage';
import { DeployAgentsPage } from './pages/DeployAgentsPage';
import { DevicesPage } from './pages/DevicesPage';
import { LoginPage } from './pages/LoginPage';
import { ProvidersPage } from './pages/ProvidersPage';
import { RolesPage } from './pages/RolesPage';
import { SecurityPage } from './pages/SecurityPage';
import { UpdatesPage } from './pages/UpdatesPage';
import { UsersPage } from './pages/UsersPage';
import { useI18n } from './i18n/I18nContext';

function ProtectedShell() {
  const { admin, loading } = useAuth();
  const { t } = useI18n();

  if (loading) {
    return (
      <div className="login-page">
        <p>{t.common.loading}</p>
      </div>
    );
  }

  if (!admin) {
    return <Navigate to="/login" replace />;
  }

  return <Layout />;
}

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route element={<ProtectedShell />}>
          <Route index element={<DashboardPage />} />
          <Route path="deploy" element={<DeployAgentsPage />} />
          <Route path="devices" element={<DevicesPage />} />
          <Route path="devices/:id" element={<DeviceDetailPage />} />
          <Route path="users" element={<UsersPage />} />
          <Route path="approvals" element={<ApprovalsPage />} />
          <Route path="providers" element={<ProvidersPage />} />
          <Route path="roles" element={<RolesPage />} />
          <Route path="security" element={<SecurityPage />} />
          <Route path="audit" element={<AuditPage />} />
          <Route path="updates" element={<UpdatesPage />} />
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  );
}