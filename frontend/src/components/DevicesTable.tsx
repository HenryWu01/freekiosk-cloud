import { useState } from 'react';
import {
  Activity,
  BatteryCharging,
  BatteryMedium,
  Cable,
  Camera,
  FileJson,
  FolderKanban,
  Lock,
  Monitor,
  Plane,
  Plug,
  RotateCcw,
  Search,
  ShieldCheck,
  Signal,
  Sliders,
  Smartphone,
  Trash2,
  TriangleAlert,
  Tv,
  Unlink,
  Wifi,
  Zap,
} from 'lucide-react';
import { formatRelativeTime } from '../api/client';
import {
  getDeviceDisplayName,
  isDeviceOwnerCapable,
  type DeviceSummary,
  type GroupSummary,
} from '../types/cloud';

interface DevicesTableProps {
  devices: DeviceSummary[];
  groups: GroupSummary[];
  onEditDevice: (device: DeviceSummary) => void;
  onInspectTelemetry: (device: DeviceSummary) => void;
  onInspectConfig: (device: DeviceSummary) => void;
  onRemediateDrift: (device: DeviceSummary) => void;
  onViewScreenshot: (device: DeviceSummary) => void;
  onRequestScreenshot: (device: DeviceSummary) => void;
  onForceUnenroll: (device: DeviceSummary) => void;
  onDeleteDevice: (device: DeviceSummary) => void;
  onGoToTokens: () => void;
}

export function DevicesTable({
  devices,
  groups,
  onEditDevice,
  onInspectTelemetry,
  onInspectConfig,
  onRemediateDrift,
  onViewScreenshot,
  onRequestScreenshot,
  onForceUnenroll,
  onDeleteDevice,
  onGoToTokens,
}: DevicesTableProps) {
  const [groupFilter, setGroupFilter] = useState<string>('all');
  const [searchQuery, setSearchQuery] = useState<string>('');

  if (devices.length === 0) {
    return (
      <div className="empty-state">
        <div className="empty-state__icon" aria-hidden="true">
          <Smartphone size={24} />
        </div>
        <h3>尚未有已注册的平板设备</h3>
        <p>
          先生成一个注册令牌或零接触 Provisioning QR 码，在平板上完成云端注册，即可绑定配置模板开启漂移保护或推送静默 OTA 更新。
        </p>
        <button type="button" className="btn btn--primary" onClick={onGoToTokens}>
          前往生成注册令牌 / QR 码
        </button>
      </div>
    );
  }

  const normalizedQuery = searchQuery.trim().toLowerCase();
  const visibleDevices = devices.filter((d) => {
    if (groupFilter === 'ungrouped' && d.group_id) return false;
    if (groupFilter !== 'all' && groupFilter !== 'ungrouped' && d.group_id !== groupFilter) {
      return false;
    }
    if (!normalizedQuery) return true;
    const haystack = [
      d.name,
      d.device_id,
      d.serial_number,
      d.imei,
      d.device_info?.model,
      d.device_info?.manufacturer,
      d.device_info?.serial_number,
      d.telemetry?.system?.model,
      d.telemetry?.system?.serial_number,
      d.telemetry?.system?.imei,
      d.telemetry?.system?.android_id,
      d.telemetry?.network?.ip_address,
    ]
      .filter(Boolean)
      .join(' ')
      .toLowerCase();
    return haystack.includes(normalizedQuery);
  });

  // Capability-aware column header: if all visible devices are TV boxes without battery, adapt label cleanly
  const allTvWithoutBattery =
    visibleDevices.length > 0 &&
    visibleDevices.every(
      (d) =>
        (d.telemetry?.system?.form_factor || d.device_info?.form_factor) === 'tv' &&
        typeof d.telemetry?.battery?.level !== 'number',
    );

  return (
    <div className="section-stack">
      <div className="device-toolbar">
        {groups.length > 0 ? (
          <div className="filter-bar" role="group" aria-label="按分组筛选设备">
            <button
              type="button"
              className={groupFilter === 'all' ? 'filter-pill is-active' : 'filter-pill'}
              onClick={() => setGroupFilter('all')}
            >
              全部 ({devices.length})
            </button>
            {groups.map((g) => (
              <button
                key={g.id}
                type="button"
                className={groupFilter === g.id ? 'filter-pill is-active' : 'filter-pill'}
                onClick={() => setGroupFilter(g.id)}
              >
                {g.name} ({g.device_count})
              </button>
            ))}
            <button
              type="button"
              className={groupFilter === 'ungrouped' ? 'filter-pill is-active' : 'filter-pill'}
              onClick={() => setGroupFilter('ungrouped')}
            >
              未分组 ({devices.filter((d) => !d.group_id).length})
            </button>
          </div>
        ) : (
          <div />
        )}
        <div className="device-search-wrap">
          <Search size={14} className="device-search-icon" aria-hidden="true" />
          <input
            type="search"
            className="device-search-input"
            aria-label="搜索设备（名称、序列号、IMEI、型号或 IP）"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="搜索名称 / 序列号 / IMEI / IP…"
          />
        </div>
      </div>

      {visibleDevices.length === 0 ? (
        <div className="empty-state empty-state--compact">
          <p>{normalizedQuery ? '没有匹配该检索条件的设备。' : '该分组下暂无已注册设备。'}</p>
        </div>
      ) : (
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
                <th scope="col">设备与分组</th>
                <th scope="col">在线与屏幕</th>
                <th scope="col">版本与资源</th>
                <th scope="col">权限与同步策略</th>
                <th scope="col">{allTvWithoutBattery ? '供电与网络' : '电量与网络'}</th>
                <th scope="col">待执行</th>
                <th scope="col">操作</th>
              </tr>
            </thead>
            <tbody>
              {visibleDevices.map((dev) => {
                const sys = dev.telemetry?.system;
                const app = dev.telemetry?.app;
                const net = dev.telemetry?.network;
                const display = dev.telemetry?.display;
                const battery = dev.telemetry?.battery;

                const isDeviceOwner = isDeviceOwnerCapable(dev);
                const displayName = getDeviceDisplayName(dev);
                const serialNumber =
                  dev.serial_number || sys?.serial_number || dev.device_info?.serial_number || '';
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
                        <span className="device-cell__name">{displayName}</span>
                        <div className="device-cell__meta">
                          <code className="mono-chip">{dev.device_id.slice(0, 8)}</code>
                          {serialNumber ? (
                            <code className="mono-chip" title={`硬件序列号：${serialNumber}`}>
                              SN: {serialNumber}
                            </code>
                          ) : null}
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
                          {dev.group_name ? (
                            <span className="group-chip">
                              <FolderKanban size={11} aria-hidden="true" />
                              {dev.group_name}
                            </span>
                          ) : null}
                        </div>
                      </div>
                    </th>
                    <td>
                      <div className="badge-stack">
                        {dev.unenrolled_at ? (
                          <span className="status-badge status-badge--muted">已解绑</span>
                        ) : dev.online ? (
                          <span className="status-badge status-badge--online">在线</span>
                        ) : (
                          <span className="status-badge status-badge--offline">离线</span>
                        )}
                        {!dev.unenrolled_at && dev.ws_connected ? (
                          <span
                            className="transport-chip transport-chip--ws"
                            title="已建立原生 OkHttp WebSocket 长连接，指令与配置毫秒级实时到达"
                          >
                            <Zap size={10} aria-hidden="true" />
                            WS 实时
                          </span>
                        ) : !dev.unenrolled_at && dev.online ? (
                          <span
                            className="transport-chip"
                            title="当前使用 30 秒 HTTP 心跳轮询模式"
                          >
                            HTTP
                          </span>
                        ) : null}
                      </div>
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
                            Kiosk
                          </span>
                        ) : null}
                        {dev.config_drifted ? (
                          <button
                            type="button"
                            className="status-badge status-badge--error clickable-badge"
                            onClick={() => onInspectConfig(dev)}
                            title="点击查看配置漂移 Diff 并纠偏"
                          >
                            <TriangleAlert size={11} aria-hidden="true" />
                            配置漂移 {dev.drift_count} 项
                          </button>
                        ) : null}
                      </div>
                      <div className="cell-sub">
                        {dev.effective_sync_mode === 'managed' ? (
                          <span className="sync-status-line">
                            <Sliders size={11} aria-hidden="true" /> 云端托管
                            {dev.effective_profile_name
                              ? ` · ${dev.effective_profile_name} (v${dev.effective_profile_version})`
                              : '（未绑模板）'}
                            {dev.config_drifted && !dev.unenrolled_at ? (
                              <button
                                type="button"
                                className="inline-remediate-btn"
                                onClick={() => onRemediateDrift(dev)}
                                title="立即向设备推送模板配置强制纠偏"
                              >
                                <RotateCcw size={11} aria-hidden="true" />
                                立即纠偏
                              </button>
                            ) : dev.effective_profile_name ? (
                              ' · 已同步'
                            ) : null}
                          </span>
                        ) : (
                          `仅监控 (none) · v${dev.config_version}`
                        )}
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
                            以太网 {net.ip_address ? `(${net.ip_address})` : ''}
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
                          onClick={() => onEditDevice(dev)}
                          title="设置设备名称、所属分组与同步策略"
                        >
                          <FolderKanban size={14} aria-hidden="true" />
                          分组
                        </button>
                        <button
                          type="button"
                          className="btn btn--ghost btn--sm"
                          onClick={() => onInspectTelemetry(dev)}
                          title="查看完整遥测、能力集与历史趋势图"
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
                          aria-label={`删除设备 ${displayName}`}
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
      )}
    </div>
  );
}
