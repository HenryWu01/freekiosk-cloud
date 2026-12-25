import type {
  APKInfo,
  DeviceConfigResponse,
  EnrollmentToken,
  OverviewResponse,
  QueueUpdateResponse,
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

  getDeviceConfig(deviceId: string): Promise<DeviceConfigResponse> {
    return this.requestJSON<DeviceConfigResponse>(
      `/admin/devices/${encodeURIComponent(deviceId)}/config`,
    );
  }

  pushDeviceConfig(
    deviceId: string,
    config: Record<string, unknown>,
  ): Promise<{ status: string; config_version: number }> {
    return this.requestJSON(
      `/admin/devices/${encodeURIComponent(deviceId)}/config`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ config }),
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
  }): Promise<{ queued: number }> {
    return this.requestJSON<{ queued: number }>('/admin/commands', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
  }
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
