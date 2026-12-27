export interface DeviceInfo {
  model?: string;
  manufacturer?: string;
  android_version?: string;
  app_version?: string;
  serial_number?: string;
  imei?: string;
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
    serial_number?: string;
    imei?: string;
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

export type SyncMode = 'inherit' | 'monitor_only' | 'managed';
export type GroupSyncMode = 'monitor_only' | 'managed';

export interface ConfigDiffEntry {
  path: string;
  expected?: unknown;
  actual?: unknown;
  before?: unknown;
  after?: unknown;
}

export interface ConfigRevisionItem {
  id: number;
  created_at: string;
  source: string;
  config_version: number;
  config_hash: string;
  summary: string;
  diff: ConfigDiffEntry[];
}

export interface ConfigRevisionsResponse {
  device_id: string;
  revisions: ConfigRevisionItem[];
}

export interface DeviceSummary {
  device_id: string;
  name: string;
  group_id: string | null;
  group_name: string;
  profile_id: string | null;
  effective_profile_id: string;
  effective_profile_name: string;
  effective_profile_version: number;
  profile_source: '' | 'device' | 'group' | string;
  sync_mode: SyncMode;
  effective_sync_mode: GroupSyncMode;
  applied_profile_id: string;
  applied_profile_version: number;
  config_drifted: boolean;
  drift_count: number;
  drift_items: ConfigDiffEntry[];
  created_at: string;
  last_seen_at: string | null;
  online: boolean;
  ws_connected?: boolean;
  transport?: 'websocket' | 'http' | string;
  unenrolled_at: string | null;
  force_unenroll: boolean;
  serial_number?: string;
  imei?: string;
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

export interface GroupSummary {
  id: string;
  name: string;
  description: string;
  profile_id: string | null;
  profile_name: string;
  sync_mode: GroupSyncMode;
  device_count: number;
  online_count: number;
  created_at: string;
  updated_at: string;
}

export interface ProfileSummary {
  id: string;
  name: string;
  description: string;
  version: number;
  config: Record<string, unknown>;
  has_sensitive_config: boolean;
  group_count: number;
  device_count: number;
  created_at: string;
  updated_at: string;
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
  ws_enabled?: boolean;
  ws_connected_devices?: number;
  ws_connected_admins?: number;
  devices: DeviceSummary[];
  groups: GroupSummary[];
  profiles: ProfileSummary[];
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
  effective_sync_mode?: GroupSyncMode;
  effective_profile_name?: string;
  effective_profile_version?: number;
  config_drifted?: boolean;
  drift_count?: number;
  drift_items?: ConfigDiffEntry[];
  has_pending_config?: boolean;
  has_pending_sensitive_config?: boolean;
  sensitive_config_summary?: SensitiveConfigSummary;
  sensitive_config?: SensitiveConfig | null;
}

export interface TelemetrySample {
  recorded_at: string;
  online: boolean;
  battery_level: number | null;
  battery_charging: boolean | null;
  wifi_signal_dbm: number | null;
  free_storage_mb: number | null;
  free_memory_mb: number | null;
  screen_on: boolean | null;
  network_type: string;
}

export interface TelemetryHistoryResponse {
  device_id: string;
  hours: number;
  samples: TelemetrySample[];
}

export interface ProvisioningQRResponse {
  qr_payload: Record<string, unknown>;
  qr_json: string;
  download_url: string;
  checksum_type: 'package' | 'signature';
  checksum: string;
  token: string;
  expires_at: string;
  https_ready: boolean;
  warnings: string[];
}

export interface AlertRules {
  enabled: boolean;
  offline_threshold_seconds: number;
  battery_low_percent: number;
  storage_low_mb: number;
  notify_on_online_recovery: boolean;
  cooldown_minutes: number;
}

export type AlertChannelType =
  | 'feishu'
  | 'wecom'
  | 'slack'
  | 'discord'
  | 'webhook'
  | 'ntfy'
  | 'email';

export interface AlertChannelConfig {
  url?: string;
  secret?: string;
  token?: string;
  priority?: string;
  smtp_host?: string;
  smtp_port?: number;
  smtp_username?: string;
  smtp_password?: string;
  from?: string;
  to?: string;
  use_tls?: boolean;
}

export interface AlertChannelSummary {
  id: string;
  name: string;
  type: AlertChannelType;
  enabled: boolean;
  config: AlertChannelConfig;
  has_secret: boolean;
  created_at: string;
  updated_at: string;
}

export interface AlertEvent {
  id: number;
  created_at: string;
  device_id: string;
  device_name: string;
  rule_type: string;
  severity: 'info' | 'warning' | 'critical' | string;
  message: string;
  delivered_count: number;
  failed_count: number;
  delivery_error: string;
}

export interface AlertsOverviewResponse {
  rules: AlertRules;
  channels: AlertChannelSummary[];
  events: AlertEvent[];
}

export interface AuditLogItem {
  id: number;
  created_at: string;
  actor: string;
  category: string;
  action: string;
  device_id: string;
  summary: string;
  detail: string;
}

export interface QueueUpdateResponse {
  queued: number;
  ws_notified?: number;
  download_url_preview: string;
  warning: string | null;
}

export type NavSection =
  | 'overview'
  | 'groups'
  | 'ota'
  | 'apks'
  | 'tokens'
  | 'commands'
  | 'alerts'
  | 'history';

export type ToastTone = 'info' | 'success' | 'warning' | 'error';

export interface ToastMessage {
  id: string;
  text: string;
  tone: ToastTone;
}

export function isDeviceOwnerCapable(dev: DeviceSummary): boolean {
  if (typeof dev.telemetry?.app?.device_owner === 'boolean') {
    return dev.telemetry.app.device_owner;
  }
  const caps = Array.isArray(dev.telemetry?.app?.capabilities)
    ? dev.telemetry.app.capabilities
    : Array.isArray(dev.device_info?.capabilities)
      ? dev.device_info.capabilities
      : [];
  return caps.includes('device_owner');
}

export function getDeviceDisplayName(dev: DeviceSummary): string {
  if (dev.name && dev.name.trim()) return dev.name.trim();
  const sys = dev.telemetry?.system;
  const label = [
    sys?.manufacturer || dev.device_info?.manufacturer,
    sys?.model || dev.device_info?.model,
  ]
    .filter(Boolean)
    .join(' ');
  return label || dev.device_id.slice(0, 8);
}
