import {
  BatteryCharging,
  BatteryMedium,
  Camera,
  FileJson,
  ShieldCheck,
  Trash2,
  Unlink,
  Wifi,
  Smartphone,
} from 'lucide-react';
import { formatRelativeTime } from '../api/client';
import type { DeviceSummary } from '../types/cloud';

interface DevicesTableProps {
  devices: DeviceSummary[];
  onInspectConfig: (device: DeviceSummary) => void;
  onViewScreenshot: (device: DeviceSummary) => void;
  onRequestScreenshot: (device: DeviceSummary) => void;
  onForceUnenroll: (device: DeviceSummary) => void;
  onDeleteDevice: (device: DeviceSummary) => void;
  onGoToTokens: () => void;
}

export function DevicesTable({
  devices,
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
            <th scope="col">设备型号与编号</th>
            <th scope="col">在线状态</th>
            <th scope="col">应用与系统版本</th>
            <th scope="col">静默 OTA 能力</th>
            <th scope="col">电量与网络</th>
            <th scope="col">待执行</th>
            <th scope="col">操作</th>
          </tr>
        </thead>
        <tbody>
          {devices.map((dev) => {
            const caps = Array.isArray(dev.device_info?.capabilities)
              ? dev.device_info.capabilities
              : [];
            const isDeviceOwner = caps.includes('device_owner');
            const model =
              [dev.device_info?.manufacturer, dev.device_info?.model]
                .filter(Boolean)
                .join(' ') || '未知 Android 设备';
            const appVer =
              dev.telemetry?.app?.version || dev.device_info?.app_version || '—';
            const androidVer = dev.device_info?.android_version
              ? `Android ${dev.device_info.android_version}`
              : 'Android —';
            const battery = dev.telemetry?.battery;
            const net = dev.telemetry?.network;

            return (
              <tr key={dev.device_id}>
                <th scope="row">
                  <div className="device-cell">
                    <span className="device-cell__name">{model}</span>
                    <code className="mono-chip">{dev.device_id.slice(0, 8)}</code>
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
                </td>
                <td>
                  <div className="cell-main tabular">v{appVer}</div>
                  <div className="cell-sub">{androidVer}</div>
                </td>
                <td>
                  {isDeviceOwner ? (
                    <span className="status-badge status-badge--blue">
                      <ShieldCheck size={13} aria-hidden="true" />
                      Device Owner
                    </span>
                  ) : (
                    <span className="status-badge status-badge--warn">
                      标准权限
                    </span>
                  )}
                  <div className="cell-sub">
                    {dev.has_pending_config
                      ? '待单次推送配置'
                      : `配置 v${dev.config_version} · 保护中`}
                  </div>
                </td>
                <td>
                  <div className="telemetry-line">
                    {typeof battery?.level === 'number' ? (
                      <span className="telemetry-chip tabular">
                        {battery.charging ? (
                          <BatteryCharging size={14} aria-hidden="true" />
                        ) : (
                          <BatteryMedium size={14} aria-hidden="true" />
                        )}
                        {battery.level}%
                      </span>
                    ) : (
                      <span className="cell-sub">电量 —</span>
                    )}
                    {net?.ip_address || net?.ssid ? (
                      <span className="telemetry-chip">
                        <Wifi size={14} aria-hidden="true" />
                        {net.ip_address || net.ssid}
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
                      onClick={() => onInspectConfig(dev)}
                      title="查看设备上报的本地/ADB 配置"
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
                        查看截图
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
                        解绑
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
