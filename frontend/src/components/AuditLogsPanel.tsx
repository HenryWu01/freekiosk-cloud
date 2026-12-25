import { useEffect, useState } from 'react';
import { Download, Search } from 'lucide-react';
import { formatClock } from '../api/client';
import type { AuditLogItem, DeviceSummary } from '../types/cloud';
import { getDeviceDisplayName } from '../types/cloud';

interface AuditLogsPanelProps {
  devices: DeviceSummary[];
  logs: AuditLogItem[];
  loading: boolean;
  onQuery: (params: { q?: string; category?: string; device_id?: string }) => Promise<void>;
  onExportCsv: (params: { q?: string; category?: string; device_id?: string }) => Promise<void>;
}

const CATEGORIES = [
  { id: 'all', label: '全部分类' },
  { id: 'device', label: '设备生命周期' },
  { id: 'ota', label: '静默 OTA' },
  { id: 'command', label: '远程指令' },
  { id: 'config', label: '配置推送' },
  { id: 'group', label: '设备分组' },
  { id: 'profile', label: '配置模板' },
  { id: 'alert', label: '告警事件' },
  { id: 'token', label: '令牌 / QR' },
  { id: 'apk', label: 'APK 库' },
];

export function AuditLogsPanel({
  devices,
  logs,
  loading,
  onQuery,
  onExportCsv,
}: AuditLogsPanelProps) {
  const [q, setQ] = useState('');
  const [category, setCategory] = useState('all');
  const [deviceId, setDeviceId] = useState('');

  useEffect(() => {
    void onQuery({ q: q.trim(), category, device_id: deviceId });
  }, [category, deviceId]); // eslint-disable-line react-hooks/exhaustive-deps

  const handleSearch = () => {
    void onQuery({ q: q.trim(), category, device_id: deviceId });
  };

  return (
    <div className="section-stack">
      <div className="audit-toolbar">
        <div className="audit-search">
          <input
            type="text"
            aria-label="搜索审计日志关键词"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') handleSearch();
            }}
            placeholder="搜索动作、摘要、操作者或设备 ID..."
          />
          <button type="button" className="btn btn--secondary btn--sm" onClick={handleSearch}>
            <Search size={14} aria-hidden="true" />
            检索
          </button>
        </div>

        <div className="audit-filters">
          <select
            aria-label="按分类筛选审计日志"
            value={category}
            onChange={(e) => setCategory(e.target.value)}
          >
            {CATEGORIES.map((c) => (
              <option key={c.id} value={c.id}>
                {c.label}
              </option>
            ))}
          </select>

          <select
            aria-label="按设备筛选审计日志"
            value={deviceId}
            onChange={(e) => setDeviceId(e.target.value)}
          >
            <option value="">全部设备</option>
            {devices.map((d) => (
              <option key={d.device_id} value={d.device_id}>
                {getDeviceDisplayName(d)} ({d.device_id.slice(0, 8)})
              </option>
            ))}
          </select>

          <button
            type="button"
            className="btn btn--primary btn--sm"
            onClick={() => void onExportCsv({ q: q.trim(), category, device_id: deviceId })}
          >
            <Download size={14} aria-hidden="true" />
            导出 CSV
          </button>
        </div>
      </div>

      {loading && logs.length === 0 ? (
        <p className="cell-sub">正在检索审计日志...</p>
      ) : logs.length === 0 ? (
        <div className="empty-state empty-state--compact">
          <p>当前筛选条件下没有匹配的审计记录。</p>
        </div>
      ) : (
        <div tabIndex={0} role="region" aria-labelledby="audit-table-caption" className="table-wrapper">
          <table className="data-table data-table--audit">
            <caption id="audit-table-caption" className="visually-hidden">
              集群审计活动日志
            </caption>
            <thead>
              <tr>
                <th scope="col">时间</th>
                <th scope="col">分类与动作</th>
                <th scope="col">操作者</th>
                <th scope="col">摘要与详情</th>
              </tr>
            </thead>
            <tbody>
              {logs.map((row) => (
                <tr key={row.id}>
                  <th scope="row" className="tabular cell-sub">
                    {formatClock(row.created_at)}
                  </th>
                  <td>
                    <span className="status-badge status-badge--blue">{row.category}</span>
                    <div className="cell-sub">
                      <code>{row.action}</code>
                    </div>
                  </td>
                  <td>
                    <code className="mono-chip">{row.actor}</code>
                  </td>
                  <td>
                    <div className="cell-main">{row.summary}</div>
                    {row.detail ? (
                      <div className="cell-sub mono-truncate" title={row.detail}>
                        {row.detail}
                      </div>
                    ) : null}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
