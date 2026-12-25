export interface DeviceInfo {
  model?: string;
  manufacturer?: string;
  android_version?: string;
  app_version?: string;
  serial_number?: string;
  capabilities?: string[];
  form_factor?: 'tablet' | 'tv' | string;
  android_id?: string;
  [key: string]: unknown;
}

export interface MediaCacheReport {
  enabled: boolean;
  wanted: number;
  cached: number;
  bytes: number;
  partial_bytes: number;
  last_check_at: string | null;
  error: string | null;
}

export interface DeviceTelemetry {
  battery?: {
    level?: number;
    charging?: boolean;
    temperature?: number;
  };
  network?: {
    wifi_ssid?: string;
    wifi_signal_dbm?: number;
    ethernet_connected?: boolean;
    ip_address?: string;
    cellular_connected?: boolean;
    cellular_carrier?: string;
    cellular_network_type?: string;
    cellular_signal_dbm?: number;
    airplane_mode?: boolean;
    // Backward compatibility with legacy mock payloads
    ssid?: string;
    type?: string;
    connected?: boolean;
  };
  display?: {
    brightness?: number;
    screen_on?: boolean;
  };
  app?: {
    current_url?: string;
    kiosk_mode?: boolean;
    device_owner?: boolean;
    capabilities?: string[];
    version?: string;
    display_mode?: string;
  };
  system?: {
    app_version?: string;
    model?: string;
    manufacturer?: string;
    android_version?: string;
    android_id?: string;
    form_factor?: 'tablet' | 'tv' | string;
    free_storage_mb?: number;
    free_memory_mb?: number;
    uptime_seconds?: number;
    uptime?: number;
    timezone?: string;
    utc_offset_minutes?: number;
    media_cache?: MediaCacheReport;
    signage_playlist_version?: string;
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
  has_pending_sensitive_config?: boolean;
  has_sensitive_config?: boolean;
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

export interface SensitiveConfig {
  pin?: string;
  mqttPassword?: string;
  restApiKey?: string;
  httpBasicAuthPassword?: string;
}

export interface SensitiveConfigSummary {
  has_mqtt_password: boolean;
  has_rest_api_key: boolean;
  has_http_basic_auth_password: boolean;
  mqtt_password_masked: string;
  rest_api_key_masked: string;
  http_basic_auth_password_masked: string;
}

export interface DeviceConfigResponse {
  device_id: string;
  config_version: number;
  config_updated_at: string | null;
  config: Record<string, unknown> | null;
  has_pending_config?: boolean;
  has_pending_sensitive_config?: boolean;
  sensitive_config_summary?: SensitiveConfigSummary;
  sensitive_config?: SensitiveConfig | null;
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
