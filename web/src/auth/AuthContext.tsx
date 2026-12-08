import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import { api, ApiError, setCsrfToken } from '../api/api';
import type { AdminProfile } from '../api/types';

interface AuthState {
  admin: AdminProfile | null;
  loading: boolean;
  login: (email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  refresh: () => Promise<void>;
}

const AuthContext = createContext<AuthState | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [admin, setAdmin] = useState<AdminProfile | null>(null);
  const [loading, setLoading] = useState(true);

  const applyProfile = useCallback((profile: AdminProfile) => {
    if (profile.csrf_token) {
      setCsrfToken(profile.csrf_token);
    }
    const { csrf_token: _csrf, ...admin } = profile;
    setAdmin(admin);
  }, []);

  const refresh = useCallback(async () => {
    try {
      const profile = await api.auth.me();
      applyProfile(profile);
    } catch (err) {
      setAdmin(null);
      if (err instanceof ApiError && err.status === 401) {
        setCsrfToken(null);
      }
    }
  }, [applyProfile]);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const profile = await api.auth.me();
        if (!cancelled) applyProfile(profile);
      } catch {
        if (!cancelled) {
          setAdmin(null);
          setCsrfToken(null);
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [applyProfile]);

  const login = useCallback(async (email: string, password: string) => {
    const res = await api.auth.login({ email, password });
    setCsrfToken(res.csrf_token);
    setAdmin(res.admin);
  }, []);

  const logout = useCallback(async () => {
    try {
      await api.auth.logout();
    } finally {
      setCsrfToken(null);
      setAdmin(null);
    }
  }, []);

  const value = useMemo(
    () => ({ admin, loading, login, logout, refresh }),
    [admin, loading, login, logout, refresh],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used within AuthProvider');
  return ctx;
}