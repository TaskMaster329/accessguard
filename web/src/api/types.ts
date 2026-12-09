export type AdminStatus = 'active' | 'blocked';
export type DeviceStatus =
  | 'pending'
  | 'approved'
  | 'rejected'
  | 'disabled'
  | 'revoked'
  | 'offline';
export type UserStatus = 'active' | 'blocked' | 'deleted';
export type ApprovalStatus = 'PENDING' | 'APPROVED' | 'DENIED' | 'EXPIRED' | 'CANCELLED';
export type ProviderKind = 'telegram' | 'smtp';

export interface AdminProfile {
  id: string;
  email: string;
  display_name: string;
  status: AdminStatus;
  must_reset_password: boolean;
  roles: string[];
  /** Present on /auth/me so POSTs work after page reload. */
  csrf_token?: string;
}

export interface LoginRequest {
  email: string;
  password: string;
}

export interface LoginResponse {
  csrf_token: string;
  admin: AdminProfile;
}

export interface DashboardDeviceRow {
  id: string;
  name: string;
  hostname: string;
  os_family: string;
  status: string;
  agent_version?: string;
  last_seen_at?: string | null;
}

export interface DashboardApprovalRow {
  id: string;
  status: string;
  auth_type: string;
  source_ip: string;
  expires_at?: string;
  created_at?: string;
  decided_at?: string | null;
  device_id?: string;
  device_name: string;
  username?: string;
  domain?: string;
  telegram_chat_id?: string;
}

export interface DashboardUserRow {
  id: string;
  username: string;
  domain: string;
  display_name: string;
  telegram_chat_id?: string;
  status: string;
  updated_at?: string;
}

export interface DashboardStats {
  devices_total: number;
  devices_pending: number;
  devices_online?: number;
  devices_offline: number;
  users_total: number;
  users_active?: number;
  approvals_pending: number;
  approvals_approved_24h: number;
  approvals_denied_24h: number;
  audit_events_24h: number;
  approvals_by_hour?: { hour: string; approved: number; denied: number }[];
  devices_by_status?: { status: string; count: number }[];
  online_devices?: DashboardDeviceRow[];
  pending_devices?: DashboardDeviceRow[];
  offline_devices?: DashboardDeviceRow[];
  pending_approvals?: DashboardApprovalRow[];
  users?: DashboardUserRow[];
  recent_decisions?: DashboardApprovalRow[];
}

export interface DeviceApprovalRow {
  id: string;
  status: string;
  auth_type: string;
  source_ip: string;
  username_hint?: string;
  domain_hint?: string;
  created_at: string;
  decided_at?: string | null;
  expires_at?: string;
}

export interface Device {
  id: string;
  name: string;
  hostname: string;
  os_family: '' | 'windows' | 'linux';
  status: DeviceStatus;
  agent_version: string;
  cert_fingerprint?: string | null;
  last_seen_at?: string | null;
  group_id?: string | null;
  enrollment_approved_at?: string | null;
  created_at: string;
  updated_at: string;
  require_approval?: boolean;
  global_require_approval?: boolean;
  effective_require_approval?: boolean;
  online?: boolean;
  stats?: {
    approvals_total: number;
    approvals_pending: number;
    approvals_approved_24h: number;
    approvals_denied_24h: number;
  };
  recent_approvals?: DeviceApprovalRow[];
  host_users?: DeviceHostUser[];
  bound_users?: {
    local_username?: string;
    id: string;
    username: string;
    domain: string;
    display_name: string;
    status: string;
    telegram_chat_id?: string;
  }[];
}

export interface DeviceHostUser {
  local_username: string;
  uid?: number | null;
  reported_at?: string;
  bound_user?: {
    id: string;
    username: string;
    domain: string;
    display_name: string;
    telegram_chat_id?: string;
    status: string;
  } | null;
}

export interface EnrollmentTokenResponse {
  token: string;
  expires_at: string;
  commands?: Record<string, string>;
}

export interface DeployInfo {
  public_base_url: string;
  insecure_tls_hint: boolean;
  github_repo: string;
  linux_install_url: string;
  windows_install_url: string;
  docs_linux: string;
  docs_rollout: string;
}

export interface DeployResult {
  device: Device;
  enrollment: { token: string; expires_at: string };
  method: 'server' | 'manual';
  commands: Record<string, string>;
  next_steps: string[];
}

export interface User {
  id: string;
  username: string;
  domain: string;
  display_name: string;
  email?: string | null;
  telegram_chat_id?: string | null;
  status: UserStatus;
  source_name?: string;
  created_at: string;
  updated_at: string;
}

export interface ApprovalRequest {
  id: string;
  user_id?: string | null;
  device_id: string;
  device_name?: string;
  session_id: string;
  auth_type: string;
  source_ip: string;
  status: ApprovalStatus;
  username_hint: string;
  domain_hint: string;
  expires_at: string;
  created_at: string;
}

export interface NotificationProvider {
  id: string;
  kind: ProviderKind;
  name: string;
  enabled: boolean;
  last_health: string;
  last_checked_at?: string | null;
  config?: ProviderConfigPublic;
  created_at: string;
  updated_at: string;
}

/** Non-secret provider settings returned by the API. */
export interface ProviderConfigPublic {
  bot_username?: string;
  smtp_host?: string;
  smtp_port?: number;
  smtp_from?: string;
  smtp_tls?: boolean;
  has_bot_token?: boolean;
  has_smtp_password?: boolean;
}

export interface ProviderCreatePayload {
  kind: ProviderKind;
  name: string;
  enabled: boolean;
  config: Record<string, string | number | boolean>;
}

export interface ProviderUpdatePayload {
  name?: string;
  enabled?: boolean;
  config?: Record<string, string | number | boolean>;
}

export interface TestConnectionResult {
  ok: boolean;
  message: string;
}

export interface TelegramChatHit {
  chat_id: string;
  username?: string;
  first_name?: string;
  last_name?: string;
  text?: string;
  date?: number;
}

export interface TelegramProbeResult {
  ok: boolean;
  status: 'delivered' | 'answered' | 'timeout' | 'failed' | string;
  action?: string;
  chat_id?: string;
  username?: string;
  message?: string;
  elapsed_ms: number;
}

export interface Role {
  id: string;
  name: string;
  description: string;
  is_system: boolean;
  permissions: string[];
  created_at: string;
}

export interface Permission {
  code: string;
  description: string;
}

export interface SecuritySettings {
  approval_ttl_seconds: number;
  max_notification_retries: number;
  enrollment_token_ttl_minutes: number;
  rate_limit_login_per_min: number;
  min_agent_version: string;
  public_base_url: string;
  require_login_approval: boolean;
  updated_at: string;
}

export interface AuditEvent {
  id: string;
  ts_utc: string;
  actor: string;
  action: string;
  object: string;
  source_ip: string;
  result: string;
  correlation_id: string;
  detail: Record<string, unknown>;
}

export interface AgentRelease {
  id: string;
  version: string;
  os_family: 'windows' | 'linux';
  checksum_sha256: string;
  channel: string;
  min_server: string;
  file_path?: string;
  created_at: string;
}

export interface AgentFleetUpdate {
  phase: 'idle' | 'queued' | 'delivered' | 'applying' | 'done' | 'failed' | string;
  active?: boolean;
  target_version?: string;
  command_status?: string;
  queued_at?: string;
  acked_at?: string;
}

export interface AgentFleetProgress {
  percent: number;
  phase: string;
  message?: string;
  active: number;
  outdated: number;
  queued: number;
  delivered: number;
  applying: number;
  done: number;
  failed: number;
  done_flag?: boolean;
}

export interface AgentFleetRow {
  id: string;
  name: string;
  hostname: string;
  os_family: string;
  status: string;
  agent_version: string;
  latest_version: string;
  outdated: boolean;
  online: boolean;
  last_seen_at?: string | null;
  update?: AgentFleetUpdate;
}

export interface UpdateProgressStep {
  id: string;
  title: string;
  desc: string;
}

export interface ServerUpdateStatus {
  configured: boolean;
  current_version: string;
  latest_version?: string;
  latest_tag?: string;
  update_available: boolean;
  update_pending?: boolean;
  repository?: string;
  html_url?: string;
  message?: string;
  error?: string;
  warning?: string;
  cached?: boolean;
  cache_age_sec?: number;
  progress?: {
    percent?: number;
    phase?: string;
    message?: string;
    done?: boolean;
    error?: string;
    step?: number;
    steps?: UpdateProgressStep[];
    toVersion?: string;
  } | null;
}

export interface Paginated<T> {
  items: T[];
  total?: number;
  next_cursor?: string | null;
}

export interface ApiErrorBody {
  error?: string;
  message?: string;
  code?: string;
}