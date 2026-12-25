export interface DeviceInfo {
  model?: string;
  manufacturer?: string;
  android_version?: string;
  app_version?: string;
  serial_number?: string;
  capabilities?: string[];
  form_factor?: string;
  android_id?: string;
  [key: string]: unknown;
}

export interface DeviceTelemetry {
  battery?: {
    level?: number;
    charging?: boolean;
    temperature?: number;
  };
  network?: {
    type?: string;
    ssid?: string;
    ip_address?: string;
    connected?: boolean;
  };
  display?: {
    brightness?: number;
    screen_on?: boolean;
  };
  app?: {
    version?: string;
    current_url?: string;
    display_mode?: string;
  };
  system?: {
    uptime?: number;
    free_storage_mb?: number;
    free_memory_mb?: number;
  };
  [key: string]: unknown;
}

export interface DeviceSummary {
  device_id: string;
  created_at: string;
  last_seen_at: string | null;
  online: boolean;
  unenrolled_at: string | null;
  force_unenroll: boolean;
  device_info: DeviceInfo;
  telemetry: DeviceTelemetry;
  config_version: number;
  config_updated_at: string | null;
  has_pending_config: boolean;
  pending_commands: number;
  has_screenshot: boolean;
}

export interface EnrollmentToken {
  token: string;
  reusable: boolean;
  note: string;
  used_count: number;
  expires_at: string | null;
  last_used_at?: string | null;
  created_at: string;
}

export interface APKInfo {
  filename: string;
  size_bytes: number;
  updated_at: string;
  sha256: string;
}

export interface HistoryItem {
  id: string;
  kind: string;
  device_id: string;
  summary: string;
  detail: string;
  status: 'pending' | 'sent' | 'success' | 'error' | string;
  created_at: string;
  completed_at: string | null;
  error_message: string;
  result: unknown;
}

export interface OverviewResponse {
  organization_name: string;
  public_base_url: string;
  https_ready: boolean;
  server_time: string;
  devices: DeviceSummary[];
  tokens: EnrollmentToken[];
  apks: APKInfo[];
  history: HistoryItem[];
}

export interface DeviceConfigResponse {
  device_id: string;
  config_version: number;
  config_updated_at: string | null;
  config: Record<string, unknown> | null;
}

export interface QueueUpdateResponse {
  queued: number;
  download_url_preview: string;
  warning: string | null;
}

export type NavSection =
  | 'overview'
  | 'ota'
  | 'apks'
  | 'tokens'
  | 'commands'
  | 'history';

export type ToastTone = 'info' | 'success' | 'warning' | 'error';

export interface ToastMessage {
  id: string;
  text: string;
  tone: ToastTone;
}
