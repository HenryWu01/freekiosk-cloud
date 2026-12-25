import {
  Activity,
  BatteryCharging,
  BatteryMedium,
  Cable,
  Camera,
  FileJson,
  Lock,
  Monitor,
  Plane,
  Plug,
  ShieldCheck,
  Signal,
  Smartphone,
  Trash2,
  Tv,
  Unlink,
  Wifi,
} from 'lucide-react';
import { formatRelativeTime } from '../api/client';
import type { DeviceSummary } from '../types/cloud';

interface DevicesTableProps {
  devices: DeviceSummary[];
  onInspectTelemetry: (device: DeviceSummary) => void;
  onInspectConfig: (device: DeviceSummary) => void;
  onViewScreenshot: (device: DeviceSummary) => void;
  onRequestScreenshot: (device: DeviceSummary) => void;
  onForceUnenroll: (device: DeviceSummary) => void;
  onDeleteDevice: (device: DeviceSummary) => void;
  onGoToTokens: () => void;
}

export function DevicesTable({
  devices,
  onInspectTelemetry,
  onInspectConfig,
  onViewScreenshot,
  onRequestScreenshot,
  onForceUnenroll,
  onDeleteDevice,
  onGoToTokens,
}: DevicesTableProps) {
  if (devices.length === 0) {
    return (
      <div className="empty-state">
        <div className="empty-state__icon" aria-hidden="true">
          <Smartphone size={24} />
        </div>
        <h3>尚未有已注册的平板设备</h3>
        <p>
          先生成一个注册令牌，在平板上完成云端注册，再应用你的 ADB 本地配置即可开始推送静默更新。
        </p>
        <button type="button" className="btn btn--primary" onClick={onGoToTokens}>
          前往生成注册令牌
        </button>
      </div>
    );
  }

  return (
    <div
      tabIndex={0}
      role="region"
      aria-labelledby="devices-table-caption"
      className="table-wrapper"
    >
      <table className="data-table data-table--devices">
        <caption id="devices-table-caption" className="visually-hidden">
          已注册 FreeKiosk 设备列表
        </caption>
        <thead>
          <tr>
            <th scope="col">设备型号与形态</th>
            <th scope="col">在线与屏幕</th>
            <th scope="col">版本与资源</th>
            <th scope="col">权限与配置</th>
            <th scope="col">电量与网络</th>
            <th scope="col">待执行</th>
            <th scope="col">操作</th>
          </tr>
        </thead>
        <tbody>
          {devices.map((dev) => {
            const sys = dev.telemetry?.system;
            const app = dev.telemetry?.app;
            const net = dev.telemetry?.network;
            const display = dev.telemetry?.display;
            const battery = dev.telemetry?.battery;

            // Prefer live heartbeat capabilities/device_owner over enrollment snapshot
            const caps = Array.isArray(app?.capabilities)
              ? app.capabilities
              : Array.isArray(dev.device_info?.capabilities)
                ? dev.device_info.capabilities
                : [];
            const isDeviceOwner =
              typeof app?.device_owner === 'boolean'
                ? app.device_owner
                : caps.includes('device_owner');

            const manufacturer = sys?.manufacturer || dev.device_info?.manufacturer;
            const modelName = sys?.model || dev.device_info?.model;
            const model =
              [manufacturer, modelName].filter(Boolean).join(' ') || '未知 Android 设备';
            const formFactor = sys?.form_factor || dev.device_info?.form_factor || 'tablet';
            const appVer =
              sys?.app_version || app?.version || dev.device_info?.app_version || '—';
            const androidVer =
              sys?.android_version || dev.device_info?.android_version || '—';

            const wifiSsid = net?.wifi_ssid || net?.ssid;
            const wifiDbm =
              typeof net?.wifi_signal_dbm === 'number' ? `${net.wifi_signal_dbm} dBm` : '';
            const hasBattery = typeof battery?.level === 'number';

            return (
              <tr key={dev.device_id}>
                <th scope="row">
                  <div className="device-cell">
                    <span className="device-cell__name">{model}</span>
                    <div className="device-cell__meta">
                      <code className="mono-chip">{dev.device_id.slice(0, 8)}</code>
                      <span className="form-chip">
                        {formFactor === 'tv' ? (
                          <>
                            <Tv size={11} aria-hidden="true" />
                            TV
                          </>
                        ) : (
                          <>
                            <Smartphone size={11} aria-hidden="true" />
                            平板
                          </>
                        )}
                      </span>
                    </div>
                  </div>
                </th>
                <td>
                  {dev.unenrolled_at ? (
                    <span className="status-badge status-badge--muted">已解绑</span>
                  ) : dev.online ? (
                    <span className="status-badge status-badge--online">在线</span>
                  ) : (
                    <span className="status-badge status-badge--offline">离线</span>
                  )}
                  <div className="cell-sub">
                    心跳：{formatRelativeTime(dev.last_seen_at)}
                  </div>
                  {typeof display?.screen_on === 'boolean' ? (
                    <div className="cell-sub telemetry-inline">
                      <Monitor size={12} aria-hidden="true" />
                      {display.screen_on ? '亮屏' : '息屏'}
                      {typeof display.brightness === 'number'
                        ? ` · 亮度 ${display.brightness}%`
                        : ''}
                    </div>
                  ) : null}
                </td>
                <td>
                  <div className="cell-main tabular">v{appVer}</div>
                  <div className="cell-sub">Android {androidVer}</div>
                  {typeof sys?.free_storage_mb === 'number' || typeof sys?.free_memory_mb === 'number' ? (
                    <div className="cell-sub tabular">
                      {typeof sys?.free_storage_mb === 'number'
                        ? `存储 ${sys.free_storage_mb} MB`
                        : ''}
                      {typeof sys?.free_storage_mb === 'number' && typeof sys?.free_memory_mb === 'number'
                        ? ' / '
                        : ''}
                      {typeof sys?.free_memory_mb === 'number'
                        ? `内存 ${sys.free_memory_mb} MB`
                        : ''}
                    </div>
                  ) : null}
                </td>
                <td>
                  <div className="badge-stack">
                    {isDeviceOwner ? (
                      <span className="status-badge status-badge--blue">
                        <ShieldCheck size={13} aria-hidden="true" />
                        Device Owner
                      </span>
                    ) : (
                      <span className="status-badge status-badge--warn">标准权限</span>
                    )}
                    {app?.kiosk_mode ? (
                      <span className="status-badge status-badge--online">
                        <Lock size={11} aria-hidden="true" />
                        Kiosk 锁定
                      </span>
                    ) : null}
                  </div>
                  <div className="cell-sub">
                    {dev.has_pending_config
                      ? '待单次推送配置'
                      : `配置 v${dev.config_version} · ${dev.has_sensitive_config ? '含加密凭证' : '保护中'}`}
                  </div>
                </td>
                <td>
                  <div className="telemetry-line">
                    {hasBattery ? (
                      <span className="telemetry-chip tabular">
                        {battery.charging ? (
                          <BatteryCharging size={14} aria-hidden="true" />
                        ) : (
                          <BatteryMedium size={14} aria-hidden="true" />
                        )}
                        {battery.level}%{battery.charging ? '（充电）' : ''}
                      </span>
                    ) : formFactor === 'tv' ? (
                      <span className="telemetry-chip cell-sub">
                        <Plug size={13} aria-hidden="true" />
                        外接供电
                      </span>
                    ) : (
                      <span className="cell-sub">电量 —</span>
                    )}

                    {net?.ethernet_connected ? (
                      <span className="telemetry-chip">
                        <Cable size={13} aria-hidden="true" />
                        有线以太网 {net.ip_address ? `(${net.ip_address})` : ''}
                      </span>
                    ) : wifiSsid || net?.ip_address ? (
                      <span className="telemetry-chip">
                        <Wifi size={13} aria-hidden="true" />
                        {wifiSsid || net?.ip_address}
                        {wifiDbm ? <span className="cell-sub tabular"> {wifiDbm}</span> : null}
                      </span>
                    ) : null}

                    {net?.cellular_connected ? (
                      <span className="telemetry-chip">
                        <Signal size={13} aria-hidden="true" />
                        {[net.cellular_carrier, net.cellular_network_type]
                          .filter(Boolean)
                          .join(' ') || '蜂窝网络'}
                        {typeof net.cellular_signal_dbm === 'number'
                          ? ` (${net.cellular_signal_dbm} dBm)`
                          : ''}
                      </span>
                    ) : null}

                    {net?.airplane_mode ? (
                      <span className="telemetry-chip text-warn">
                        <Plane size={13} aria-hidden="true" />
                        飞行模式
                      </span>
                    ) : null}
                  </div>
                </td>
                <td>
                  <span className="tabular cell-main">{dev.pending_commands}</span>
                </td>
                <td>
                  <div className="row-actions">
                    <button
                      type="button"
                      className="btn btn--ghost btn--sm"
                      onClick={() => onInspectTelemetry(dev)}
                      title="查看完整遥测、能力集与缓存状态"
                    >
                      <Activity size={14} aria-hidden="true" />
                      遥测
                    </button>
                    <button
                      type="button"
                      className="btn btn--ghost btn--sm"
                      onClick={() => onInspectConfig(dev)}
                      title="查看上报配置、加密凭证或单次下发"
                    >
                      <FileJson size={14} aria-hidden="true" />
                      配置
                    </button>
                    {dev.has_screenshot ? (
                      <button
                        type="button"
                        className="btn btn--ghost btn--sm"
                        onClick={() => onViewScreenshot(dev)}
                      >
                        <Camera size={14} aria-hidden="true" />
                        截图
                      </button>
                    ) : (
                      <button
                        type="button"
                        className="btn btn--ghost btn--sm"
                        disabled={Boolean(dev.unenrolled_at)}
                        onClick={() => onRequestScreenshot(dev)}
                      >
                        <Camera size={14} aria-hidden="true" />
                        截屏
                      </button>
                    )}
                    {!dev.unenrolled_at ? (
                      <button
                        type="button"
                        className="btn btn--ghost btn--sm btn--warn-text"
                        onClick={() => onForceUnenroll(dev)}
                        title="在下次心跳时通知平板解绑云端"
                      >
                        <Unlink size={14} aria-hidden="true" />
                      </button>
                    ) : null}
                    <button
                      type="button"
                      className="btn btn--ghost btn--sm btn--danger-text"
                      onClick={() => onDeleteDevice(dev)}
                      aria-label={`删除设备 ${model}`}
                    >
                      <Trash2 size={14} aria-hidden="true" />
                    </button>
                  </div>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
