import type {
  AdminProfile,
  AgentRelease,
  ServerUpdateStatus,
  DeployInfo,
  DeployResult,
  ApprovalRequest,
  AuditEvent,
  DashboardStats,
  Device,
  EnrollmentTokenResponse,
  LoginRequest,
  LoginResponse,
  NotificationProvider,
  AgentFleetProgress,
  AgentFleetRow,
  Paginated,
  Permission,
  ProviderCreatePayload,
  ProviderUpdatePayload,
  Role,
  SecuritySettings,
  TelegramChatHit,
  TelegramProbeResult,
  TestConnectionResult,
  User,
} from './types';

export const API_BASE = '/api/v1/admin';

const CSRF_STORAGE_KEY = 'ag_csrf_token';

export class ApiError extends Error {
  readonly status: number;
  readonly body: unknown;

  constructor(status: number, message: string, body?: unknown) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.body = body;
  }
}

let csrfToken: string | null =
  typeof localStorage !== 'undefined'
    ? localStorage.getItem(CSRF_STORAGE_KEY)
    : null;

export function getCsrfToken(): string | null {
  return csrfToken;
}

export function setCsrfToken(token: string | null): void {
  csrfToken = token;
  if (typeof localStorage === 'undefined') return;
  if (token) localStorage.setItem(CSRF_STORAGE_KEY, token);
  else localStorage.removeItem(CSRF_STORAGE_KEY);
}

async function parseJsonSafe(res: Response): Promise<unknown> {
  const text = await res.text();
  if (!text) return null;
  try {
    return JSON.parse(text) as unknown;
  } catch {
    return text;
  }
}

function errorMessage(body: unknown, fallback: string): string {
  if (body && typeof body === 'object') {
    const b = body as { message?: string; error?: string };
    return b.message ?? b.error ?? fallback;
  }
  if (typeof body === 'string' && body.length > 0) return body;
  return fallback;
}

export async function apiRequest<T>(
  path: string,
  options: RequestInit = {},
  retried = false,
): Promise<T> {
  const method = (options.method ?? 'GET').toUpperCase();
  const headers = new Headers(options.headers);

  if (options.body != null && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  if (method !== 'GET' && method !== 'HEAD' && csrfToken) {
    headers.set('X-CSRF-Token', csrfToken);
  }

  const res = await fetch(`${API_BASE}${path}`, {
    ...options,
    method,
    headers,
    credentials: 'include',
  });

  if (res.status === 204) {
    return undefined as T;
  }

  const body = await parseJsonSafe(res);

  if (!res.ok) {
    const msg = errorMessage(body, res.statusText || 'Request failed');
    if (
      res.status === 403 &&
      msg.toLowerCase() === 'csrf' &&
      !retried &&
      path !== '/auth/login' &&
      path !== '/auth/me'
    ) {
      try {
        const meRes = await fetch(`${API_BASE}/auth/me`, { credentials: 'include' });
        const meBody = await parseJsonSafe(meRes);
        if (meRes.ok && meBody && typeof meBody === 'object') {
          const token = (meBody as { csrf_token?: string }).csrf_token;
          if (token) {
            setCsrfToken(token);
            return apiRequest<T>(path, options, true);
          }
        }
      } catch {
        /* fall through */
      }
      setCsrfToken(null);
    }
    throw new ApiError(res.status, msg, body);
  }

  return body as T;
}

export const api = {
  auth: {
    login(payload: LoginRequest): Promise<LoginResponse> {
      return apiRequest<LoginResponse>('/auth/login', {
        method: 'POST',
        body: JSON.stringify(payload),
      });
    },
    logout(): Promise<void> {
      return apiRequest<void>('/auth/logout', { method: 'POST' });
    },
    me(): Promise<AdminProfile> {
      return apiRequest<AdminProfile>('/auth/me');
    },
  },

  dashboard: {
    stats(): Promise<DashboardStats> {
      return apiRequest<DashboardStats>('/dashboard');
    },
  },

  devices: {
    list(params?: { status?: string; q?: string }): Promise<Paginated<Device>> {
      const qs = new URLSearchParams();
      if (params?.status) qs.set('status', params.status);
      if (params?.q) qs.set('q', params.q);
      const query = qs.toString();
      return apiRequest<Paginated<Device>>(`/devices${query ? `?${query}` : ''}`);
    },
    get(id: string): Promise<Device> {
      return apiRequest<Device>(`/devices/${id}`);
    },
    remove(
      id: string,
      opts?: { purgeAgent?: boolean },
    ): Promise<{
      ok: boolean;
      id: string;
      uninstall?: { queued?: boolean; acked?: boolean; skipped?: boolean };
    }> {
      const purge = opts?.purgeAgent === false ? '0' : '1';
      return apiRequest(`/devices/${id}?purge_agent=${purge}`, {
        method: 'DELETE',
      });
    },
    create(payload: {
      name: string;
      hostname?: string;
      os_family?: '' | 'windows' | 'linux';
    }): Promise<Device> {
      return apiRequest<Device>('/devices', {
        method: 'POST',
        body: JSON.stringify(payload),
      });
    },
    update(
      id: string,
      payload: Partial<Pick<Device, 'name' | 'hostname' | 'status' | 'os_family' | 'require_approval'>>,
    ): Promise<Device> {
      return apiRequest<Device>(`/devices/${id}`, {
        method: 'PATCH',
        body: JSON.stringify(payload),
      });
    },
    createEnrollmentToken(id: string, method: 'server' | 'manual' = 'server'): Promise<EnrollmentTokenResponse> {
      return apiRequest<EnrollmentTokenResponse>(
        `/devices/${id}/enrollment-tokens?method=${method}`,
        { method: 'POST', body: JSON.stringify({}) },
      );
    },
    approve(id: string): Promise<Device> {
      return apiRequest<Device>(`/devices/${id}/approve`, { method: 'POST', body: '{}' });
    },
    reject(id: string, reason?: string): Promise<Device> {
      return apiRequest<Device>(`/devices/${id}/reject`, {
        method: 'POST',
        body: JSON.stringify({ reason: reason ?? '' }),
      });
    },
    bindUser(id: string, localUsername: string, userId: string): Promise<Device> {
      return apiRequest<Device>(`/devices/${id}/bindings`, {
        method: 'POST',
        body: JSON.stringify({ local_username: localUsername, user_id: userId }),
      });
    },
    unbindUser(id: string, localUsername: string): Promise<Device> {
      return apiRequest<Device>(`/devices/${id}/bindings`, {
        method: 'DELETE',
        body: JSON.stringify({ local_username: localUsername }),
      });
    },
  },

  deploy: {
    info(): Promise<DeployInfo> {
      return apiRequest<DeployInfo>('/deploy/info');
    },
    create(payload: {
      name: string;
      hostname?: string;
      os_family: 'windows' | 'linux';
      method: 'server' | 'manual';
    }): Promise<DeployResult> {
      return apiRequest<DeployResult>('/devices/deploy', {
        method: 'POST',
        body: JSON.stringify(payload),
      });
    },
  },

  users: {
    list(params?: { q?: string; status?: string }): Promise<Paginated<User>> {
      const qs = new URLSearchParams();
      if (params?.q) qs.set('q', params.q);
      if (params?.status) qs.set('status', params.status);
      const query = qs.toString();
      return apiRequest<Paginated<User>>(`/users${query ? `?${query}` : ''}`);
    },
    get(id: string): Promise<User> {
      return apiRequest<User>(`/users/${id}`);
    },
    create(payload: {
      username: string;
      domain?: string;
      display_name?: string;
      email?: string;
      telegram_chat_id?: string;
      source_kind?: string;
    }): Promise<User> {
      return apiRequest<User>('/users', {
        method: 'POST',
        body: JSON.stringify(payload),
      });
    },
    update(
      id: string,
      payload: Partial<Pick<User, 'status' | 'display_name' | 'email' | 'telegram_chat_id'>>,
    ): Promise<User> {
      return apiRequest<User>(`/users/${id}`, {
        method: 'PATCH',
        body: JSON.stringify(payload),
      });
    },
    setChannel(
      id: string,
      payload: { role: 'primary' | 'fallback'; provider_id: string; address: string },
    ): Promise<{ status: string }> {
      return apiRequest(`/users/${id}/notification-channels`, {
        method: 'POST',
        body: JSON.stringify(payload),
      });
    },
    telegramTest(id: string): Promise<TelegramProbeResult> {
      return apiRequest<TelegramProbeResult>(`/users/${id}/telegram/test`, {
        method: 'POST',
        body: '{}',
      });
    },
  },

  approvals: {
    list(params?: { status?: string }): Promise<Paginated<ApprovalRequest>> {
      const qs = new URLSearchParams();
      if (params?.status) qs.set('status', params.status);
      const query = qs.toString();
      return apiRequest<Paginated<ApprovalRequest>>(
        `/approvals${query ? `?${query}` : ''}`,
      );
    },
    approve(id: string, reason?: string): Promise<ApprovalRequest> {
      return apiRequest<ApprovalRequest>(`/approvals/${id}/approve`, {
        method: 'POST',
        body: JSON.stringify({ reason: reason ?? '' }),
      });
    },
    deny(id: string, reason?: string): Promise<ApprovalRequest> {
      return apiRequest<ApprovalRequest>(`/approvals/${id}/deny`, {
        method: 'POST',
        body: JSON.stringify({ reason: reason ?? '' }),
      });
    },
    streamUrl(): string {
      return `${API_BASE}/approvals/stream`;
    },
  },

  providers: {
    list(): Promise<Paginated<NotificationProvider>> {
      return apiRequest<Paginated<NotificationProvider>>('/notification-providers');
    },
    create(payload: ProviderCreatePayload): Promise<NotificationProvider> {
      return apiRequest<NotificationProvider>('/notification-providers', {
        method: 'POST',
        body: JSON.stringify(payload),
      });
    },
    update(id: string, payload: ProviderUpdatePayload): Promise<NotificationProvider> {
      return apiRequest<NotificationProvider>(`/notification-providers/${id}`, {
        method: 'PATCH',
        body: JSON.stringify(payload),
      });
    },
    test(id: string): Promise<TestConnectionResult> {
      return apiRequest<TestConnectionResult>(
        `/notification-providers/${id}/test`,
        { method: 'POST', body: '{}' },
      );
    },
    telegramChats(id: string): Promise<Paginated<TelegramChatHit>> {
      return apiRequest<Paginated<TelegramChatHit>>(
        `/notification-providers/${id}/telegram/chats`,
      );
    },
  },

  roles: {
    list(): Promise<Paginated<Role>> {
      return apiRequest<Paginated<Role>>('/roles');
    },
    permissions(): Promise<Paginated<Permission>> {
      return apiRequest<Paginated<Permission>>('/permissions');
    },
    create(payload: {
      name: string;
      description: string;
      permissions: string[];
    }): Promise<Role> {
      return apiRequest<Role>('/roles', {
        method: 'POST',
        body: JSON.stringify(payload),
      });
    },
    update(
      id: string,
      payload: { name?: string; description?: string; permissions?: string[] },
    ): Promise<Role> {
      return apiRequest<Role>(`/roles/${id}`, {
        method: 'PATCH',
        body: JSON.stringify(payload),
      });
    },
  },

  security: {
    get(): Promise<SecuritySettings> {
      return apiRequest<SecuritySettings>('/security-settings');
    },
    update(payload: Partial<SecuritySettings>): Promise<SecuritySettings> {
      return apiRequest<SecuritySettings>('/security-settings', {
        method: 'PATCH',
        body: JSON.stringify(payload),
      });
    },
  },

  audit: {
    list(params?: {
      limit?: number;
      cursor?: string;
      action?: string;
    }): Promise<Paginated<AuditEvent>> {
      const qs = new URLSearchParams();
      if (params?.limit != null) qs.set('limit', String(params.limit));
      if (params?.cursor) qs.set('cursor', params.cursor);
      if (params?.action) qs.set('action', params.action);
      const query = qs.toString();
      return apiRequest<Paginated<AuditEvent>>(`/audit/events${query ? `?${query}` : ''}`);
    },
  },

  updates: {
    list(): Promise<Paginated<AgentRelease>> {
      return apiRequest<Paginated<AgentRelease>>('/agent-releases');
    },
    createRelease(payload: {
      version: string;
      os_family: 'linux' | 'windows';
      checksum_sha256: string;
      file_path: string;
      channel?: string;
      signature_b64?: string;
      min_server?: string;
    }): Promise<Paginated<AgentRelease>> {
      return apiRequest<Paginated<AgentRelease>>('/agent-releases', {
        method: 'POST',
        body: JSON.stringify(payload),
      });
    },
    fleet(): Promise<Paginated<AgentFleetRow> & { progress?: AgentFleetProgress }> {
      return apiRequest('/agent-fleet');
    },
    rollout(payload?: {
      os_family?: string;
      version?: string;
      device_id?: string;
    }): Promise<{ queued: number; version?: string }> {
      return apiRequest('/agent-updates/rollout', {
        method: 'POST',
        body: JSON.stringify(payload ?? {}),
      });
    },
    serverStatus(): Promise<ServerUpdateStatus> {
      return apiRequest<ServerUpdateStatus>('/server-updates');
    },
    serverCheck(): Promise<ServerUpdateStatus> {
      return apiRequest<ServerUpdateStatus>('/server-updates/check', {
        method: 'POST',
        body: '{}',
      });
    },
    serverApply(): Promise<{ ok: boolean; message: string; to_version?: string }> {
      return apiRequest('/server-updates/apply', { method: 'POST', body: '{}' });
    },
    serverApplyHard(toVersion?: string): Promise<{ ok: boolean; message: string; to_version?: string }> {
      return apiRequest('/server-updates/apply-hard', {
        method: 'POST',
        body: JSON.stringify({ to_version: toVersion ?? '' }),
      });
    },
  },
};