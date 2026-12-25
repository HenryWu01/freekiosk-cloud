import type {
  AlertChannelConfig,
  AlertChannelType,
  AlertRules,
  AlertsOverviewResponse,
  APKInfo,
  AuditLogItem,
  ConfigRevisionsResponse,
  DeviceConfigResponse,
  DeviceSummary,
  EnrollmentToken,
  GroupSummary,
  GroupSyncMode,
  OverviewResponse,
  ProfileSummary,
  ProvisioningQRResponse,
  QueueUpdateResponse,
  SensitiveConfig,
  SyncMode,
  TelemetryHistoryResponse,
} from '../types/cloud';

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export class CloudApiClient {
  private baseUrl: string;
  private adminToken: string;

  constructor(baseUrl: string, adminToken: string) {
    this.baseUrl = baseUrl.replace(/\/+$/, '');
    this.adminToken = adminToken.trim();
  }

  private url(path: string): string {
    return `${this.baseUrl}${path}`;
  }

  private headers(extra?: Record<string, string>): Record<string, string> {
    return {
      Authorization: `Bearer ${this.adminToken}`,
      ...extra,
    };
  }

  private async requestJSON<T>(path: string, init: RequestInit = {}): Promise<T> {
    const res = await fetch(this.url(path), {
      ...init,
      headers: this.headers(init.headers as Record<string, string> | undefined),
    });
    const text = await res.text();
    let parsed: Record<string, unknown> | null = null;
    if (text) {
      try {
        parsed = JSON.parse(text) as Record<string, unknown>;
      } catch {
        parsed = null;
      }
    }
    if (!res.ok) {
      const msg =
        (parsed && typeof parsed.error === 'string' && parsed.error) ||
        (parsed && typeof parsed.message === 'string' && parsed.message) ||
        `请求失败 (HTTP ${res.status})`;
      throw new ApiError(res.status, msg);
    }
    return (parsed ?? {}) as T;
  }

  getOverview(): Promise<OverviewResponse> {
    return this.requestJSON<OverviewResponse>('/admin/overview');
  }

  createToken(payload: {
    reusable: boolean;
    ttl_hours?: number;
    never_expires?: boolean;
    note?: string;
  }): Promise<EnrollmentToken> {
    return this.requestJSON<EnrollmentToken>('/admin/tokens', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
  }

  deleteToken(token: string): Promise<{ status: string }> {
    return this.requestJSON(`/admin/tokens/${encodeURIComponent(token)}`, {
      method: 'DELETE',
    });
  }

  getDeviceConfig(
    deviceId: string,
    revealSecrets = false,
  ): Promise<DeviceConfigResponse> {
    const qs = revealSecrets ? '?reveal_secrets=1' : '';
    return this.requestJSON<DeviceConfigResponse>(
      `/admin/devices/${encodeURIComponent(deviceId)}/config${qs}`,
    );
  }

  getDeviceConfigRevisions(deviceId: string): Promise<ConfigRevisionsResponse> {
    return this.requestJSON<ConfigRevisionsResponse>(
      `/admin/devices/${encodeURIComponent(deviceId)}/config/revisions`,
    );
  }

  rollbackDeviceConfigRevision(
    deviceId: string,
    revisionId: number,
  ): Promise<{ status: string; config_version: number; revision_id: number; ws_notified?: boolean }> {
    return this.requestJSON(
      `/admin/devices/${encodeURIComponent(deviceId)}/config/revisions/${revisionId}/rollback`,
      { method: 'POST' },
    );
  }

  remediateDeviceDrift(
    deviceId: string,
  ): Promise<{ status: string; config_version: number; ws_notified?: boolean }> {
    return this.requestJSON(
      `/admin/devices/${encodeURIComponent(deviceId)}/remediate-drift`,
      { method: 'POST' },
    );
  }

  saveDeviceAsProfile(
    deviceId: string,
    payload: {
      name?: string;
      description?: string;
      include_sensitive_config?: boolean;
      bind_to_device?: boolean;
    },
  ): Promise<ProfileSummary & { bound_to_device: boolean }> {
    return this.requestJSON(
      `/admin/devices/${encodeURIComponent(deviceId)}/save-as-profile`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );
  }

  pushDeviceConfig(
    deviceId: string,
    payload: {
      config?: Record<string, unknown>;
      sensitive_config?: SensitiveConfig;
    },
  ): Promise<{
    status: string;
    config_version: number;
    converted_flat_keys?: number;
    ws_notified?: boolean;
  }> {
    return this.requestJSON(
      `/admin/devices/${encodeURIComponent(deviceId)}/config`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );
  }

  forceUnenrollDevice(deviceId: string): Promise<{ status: string }> {
    return this.requestJSON(
      `/admin/devices/${encodeURIComponent(deviceId)}/force-unenroll`,
      { method: 'POST' },
    );
  }

  deleteDevice(deviceId: string): Promise<{ status: string }> {
    return this.requestJSON(`/admin/devices/${encodeURIComponent(deviceId)}`, {
      method: 'DELETE',
    });
  }

  async fetchScreenshotBlobUrl(deviceId: string): Promise<string> {
    const res = await fetch(
      this.url(`/admin/devices/${encodeURIComponent(deviceId)}/screenshot`),
      { headers: this.headers() },
    );
    if (!res.ok) {
      throw new ApiError(res.status, '设备尚未上传截图或截图获取失败');
    }
    const blob = await res.blob();
    return URL.createObjectURL(blob);
  }

  async uploadApk(file: File): Promise<APKInfo> {
    const res = await fetch(
      this.url(`/admin/apks/${encodeURIComponent(file.name)}`),
      {
        method: 'PUT',
        headers: this.headers({
          'Content-Type': 'application/vnd.android.package-archive',
        }),
        body: file,
      },
    );
    const data = (await res.json().catch(() => ({}))) as Record<string, unknown>;
    if (!res.ok) {
      throw new ApiError(
        res.status,
        typeof data.error === 'string' ? data.error : `APK 上传失败 (HTTP ${res.status})`,
      );
    }
    return data as unknown as APKInfo;
  }

  deleteApk(filename: string): Promise<{ status: string }> {
    return this.requestJSON(`/admin/apks/${encodeURIComponent(filename)}`, {
      method: 'DELETE',
    });
  }

  queueUpdate(payload: {
    device_id: string;
    package_name: string;
    version_name?: string;
    apk_filename?: string;
    download_url?: string;
  }): Promise<QueueUpdateResponse> {
    return this.requestJSON<QueueUpdateResponse>('/admin/updates', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
  }

  queueCommand(payload: {
    device_id: string;
    type: string;
    params?: Record<string, unknown>;
    ttl_seconds?: number;
  }): Promise<{ queued: number; ws_notified?: number }> {
    return this.requestJSON<{ queued: number; ws_notified?: number }>('/admin/commands', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
  }

  // ─── Fleet: Device Assignment & Telemetry History ───────────────────────

  updateDevice(
    deviceId: string,
    payload: {
      name?: string;
      group_id?: string;
      profile_id?: string;
      sync_mode?: SyncMode;
    },
  ): Promise<DeviceSummary> {
    return this.requestJSON<DeviceSummary>(
      `/admin/devices/${encodeURIComponent(deviceId)}`,
      {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );
  }

  getDeviceTelemetry(
    deviceId: string,
    hours = 24,
  ): Promise<TelemetryHistoryResponse> {
    return this.requestJSON<TelemetryHistoryResponse>(
      `/admin/devices/${encodeURIComponent(deviceId)}/telemetry?hours=${hours}`,
    );
  }

  // ─── Fleet: Groups & Config Profiles ────────────────────────────────────

  createGroup(payload: {
    name: string;
    description?: string;
    profile_id?: string | null;
    sync_mode: GroupSyncMode;
  }): Promise<GroupSummary> {
    return this.requestJSON<GroupSummary>('/admin/groups', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
  }

  updateGroup(
    groupId: string,
    payload: {
      name?: string;
      description?: string;
      profile_id?: string;
      sync_mode?: GroupSyncMode;
    },
  ): Promise<GroupSummary> {
    return this.requestJSON<GroupSummary>(
      `/admin/groups/${encodeURIComponent(groupId)}`,
      {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );
  }

  deleteGroup(groupId: string): Promise<{ status: string }> {
    return this.requestJSON(`/admin/groups/${encodeURIComponent(groupId)}`, {
      method: 'DELETE',
    });
  }

  createProfile(payload: {
    name: string;
    description?: string;
    config: Record<string, unknown>;
    sensitive_config?: SensitiveConfig;
  }): Promise<ProfileSummary> {
    return this.requestJSON<ProfileSummary>('/admin/profiles', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
  }

  updateProfile(
    profileId: string,
    payload: {
      name?: string;
      description?: string;
      config?: Record<string, unknown>;
      sensitive_config?: SensitiveConfig;
      clear_sensitive_config?: boolean;
    },
  ): Promise<ProfileSummary> {
    return this.requestJSON<ProfileSummary>(
      `/admin/profiles/${encodeURIComponent(profileId)}`,
      {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );
  }

  deleteProfile(profileId: string): Promise<{ status: string }> {
    return this.requestJSON(`/admin/profiles/${encodeURIComponent(profileId)}`, {
      method: 'DELETE',
    });
  }

  // ─── Provisioning QR ────────────────────────────────────────────────────

  generateProvisioningQR(payload: {
    apk_filename?: string;
    apk_url?: string;
    signature_checksum?: string;
    package_checksum?: string;
    token?: string;
    auto_create_token?: boolean;
    token_reusable?: boolean;
    token_ttl_hours?: number;
    token_note?: string;
    wifi_ssid?: string;
    wifi_password?: string;
    wifi_security_type?: string;
    wifi_hidden?: boolean;
    skip_encryption?: boolean;
    leave_system_apps?: boolean;
    locale?: string;
    time_zone?: string;
  }): Promise<ProvisioningQRResponse> {
    return this.requestJSON<ProvisioningQRResponse>('/admin/provisioning-qr', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
  }

  // ─── Alerts & Notifications ─────────────────────────────────────────────

  getAlerts(): Promise<AlertsOverviewResponse> {
    return this.requestJSON<AlertsOverviewResponse>('/admin/alerts');
  }

  updateAlertRules(rules: AlertRules): Promise<AlertRules> {
    return this.requestJSON<AlertRules>('/admin/alerts/rules', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(rules),
    });
  }

  createAlertChannel(payload: {
    name: string;
    type: AlertChannelType;
    enabled: boolean;
    config: AlertChannelConfig;
  }): Promise<{ id: string }> {
    return this.requestJSON<{ id: string }>('/admin/alerts/channels', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
  }

  updateAlertChannel(
    channelId: string,
    payload: {
      name?: string;
      enabled?: boolean;
      config?: AlertChannelConfig;
    },
  ): Promise<{ id: string }> {
    return this.requestJSON<{ id: string }>(
      `/admin/alerts/channels/${encodeURIComponent(channelId)}`,
      {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      },
    );
  }

  deleteAlertChannel(channelId: string): Promise<{ status: string }> {
    return this.requestJSON(
      `/admin/alerts/channels/${encodeURIComponent(channelId)}`,
      { method: 'DELETE' },
    );
  }

  testAlertChannel(channelId: string): Promise<{ status: string }> {
    return this.requestJSON(
      `/admin/alerts/channels/${encodeURIComponent(channelId)}/test`,
      { method: 'POST' },
    );
  }

  evaluateAlertsNow(): Promise<{ triggered: number }> {
    return this.requestJSON<{ triggered: number }>('/admin/alerts/evaluate', {
      method: 'POST',
    });
  }

  // ─── Audit Logs & CSV Export ────────────────────────────────────────────

  getAuditLogs(params: {
    q?: string;
    category?: string;
    device_id?: string;
    limit?: number;
  }): Promise<{ logs: AuditLogItem[] }> {
    const qs = new URLSearchParams();
    if (params.q) qs.set('q', params.q);
    if (params.category && params.category !== 'all') qs.set('category', params.category);
    if (params.device_id) qs.set('device_id', params.device_id);
    if (params.limit) qs.set('limit', String(params.limit));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return this.requestJSON<{ logs: AuditLogItem[] }>(`/admin/audit-logs${suffix}`);
  }

  async downloadAuditLogsCSV(params: {
    q?: string;
    category?: string;
    device_id?: string;
  }): Promise<void> {
    const qs = new URLSearchParams();
    if (params.q) qs.set('q', params.q);
    if (params.category && params.category !== 'all') qs.set('category', params.category);
    if (params.device_id) qs.set('device_id', params.device_id);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    const res = await fetch(this.url(`/admin/audit-logs/export.csv${suffix}`), {
      headers: this.headers(),
    });
    if (!res.ok) {
      throw new ApiError(res.status, `导出 CSV 失败 (HTTP ${res.status})`);
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `freekiosk-audit-logs-${new Date().toISOString().slice(0, 10)}.csv`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  }
}

export function buildAdminWsUrl(baseUrl: string): string {
  const trimmed = baseUrl.trim().replace(/\/+$/, '');
  if (trimmed) {
    if (trimmed.startsWith('https://')) {
      return `wss://${trimmed.slice('https://'.length)}/admin/ws`;
    }
    if (trimmed.startsWith('http://')) {
      return `ws://${trimmed.slice('http://'.length)}/admin/ws`;
    }
    return `${trimmed}/admin/ws`;
  }
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${proto}//${window.location.host}/admin/ws`;
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export function formatRelativeTime(iso: string | null | undefined): string {
  if (!iso) return '从未';
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  const diffSec = Math.floor((Date.now() - date.getTime()) / 1000);
  if (diffSec < 10) return '刚刚';
  if (diffSec < 60) return `${diffSec} 秒前`;
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)} 分钟前`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)} 小时前`;
  return date.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function formatClock(iso: string | null | undefined): string {
  if (!iso) return '—';
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
}

export function formatUptime(seconds: number | undefined): string {
  if (typeof seconds !== 'number' || !Number.isFinite(seconds) || seconds < 0) {
    return '—';
  }
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const mins = Math.floor((seconds % 3600) / 60);
  if (days > 0) return `${days} 天 ${hours} 小时`;
  if (hours > 0) return `${hours} 小时 ${mins} 分钟`;
  return `${mins} 分钟`;
}

export function formatUtcOffset(minutes: number | undefined): string {
  if (typeof minutes !== 'number' || !Number.isFinite(minutes)) return '';
  const sign = minutes >= 0 ? '+' : '-';
  const abs = Math.abs(minutes);
  const hh = String(Math.floor(abs / 60)).padStart(2, '0');
  const mm = String(abs % 60).padStart(2, '0');
  return `UTC${sign}${hh}:${mm}`;
}
