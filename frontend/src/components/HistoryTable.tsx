import { useState } from 'react';
import { Camera, History } from 'lucide-react';
import { formatClock } from '../api/client';
import { getDeviceDisplayName, type DeviceSummary, type HistoryItem } from '../types/cloud';

interface HistoryTableProps {
  items: HistoryItem[];
  devices: DeviceSummary[];
  compact?: boolean;
  onViewScreenshot?: (device: DeviceSummary) => void;
}

const STATUS_LABEL: Record<string, { text: string; cls: string }> = {
  pending: { text: '待拉取', cls: 'status-badge--blue' },
  sent: { text: '已下发', cls: 'status-badge--warn' },
  success: { text: '成功', cls: 'status-badge--online' },
  error: { text: '失败', cls: 'status-badge--error' },
};

export function HistoryTable({
  items,
  devices,
  compact = false,
  onViewScreenshot,
}: HistoryTableProps) {
  const [filter, setFilter] = useState<string>('all');

  const findDevice = (id: string) => devices.find((d) => d.device_id === id);
  const deviceLabel = (id: string) => {
    const found = findDevice(id);
    return found ? getDeviceDisplayName(found) : id.slice(0, 8);
  };

  const filtered =
    filter === 'all' ? items : items.filter((item) => item.status === filter);
  const visible = compact ? filtered.slice(0, 10) : filtered;

  return (
    <div className="section-stack">
      {!compact ? (
        <div className="filter-bar" role="group" aria-label="按状态筛选执行记录">
          {[
            { id: 'all', label: `全部 (${items.length})` },
            { id: 'pending', label: '待拉取' },
            { id: 'sent', label: '已下发' },
            { id: 'success', label: '成功' },
            { id: 'error', label: '失败' },
          ].map((tab) => (
            <button
              key={tab.id}
              type="button"
              className={filter === tab.id ? 'filter-pill is-active' : 'filter-pill'}
              onClick={() => setFilter(tab.id)}
            >
              {tab.label}
            </button>
          ))}
        </div>
      ) : null}

      {visible.length === 0 ? (
        <div className="empty-state empty-state--compact">
          <History size={22} aria-hidden="true" />
          <p>暂无匹配的 OTA 或指令执行记录。</p>
        </div>
      ) : (
        <div
          tabIndex={0}
          role="region"
          aria-labelledby="history-table-caption"
          className="table-wrapper"
        >
          <table className="data-table data-table--history">
            <caption id="history-table-caption" className="visually-hidden">
              最近静默更新与远程指令执行记录
            </caption>
            <thead>
              <tr>
                <th scope="col">任务内容</th>
                <th scope="col">目标设备</th>
                <th scope="col">状态</th>
                <th scope="col">下发时间</th>
                <th scope="col">回执详情</th>
              </tr>
            </thead>
            <tbody>
              {visible.map((item) => {
                const badge = STATUS_LABEL[item.status] ?? {
                  text: item.status,
                  cls: 'status-badge--muted',
                };
                const targetDev = findDevice(item.device_id);
                const canPreviewShot = Boolean(
                  onViewScreenshot &&
                    item.kind === 'screenshot' &&
                    item.status === 'success' &&
                    targetDev?.has_screenshot,
                );
                return (
                  <tr key={`${item.kind}-${item.id}`}>
                    <th scope="row">
                      <div className="cell-main">
                        {item.kind === 'install_apk' ? '静默安装 ' : ''}
                        {item.summary}
                      </div>
                      {item.detail && item.detail !== '{}' ? (
                        <div className="cell-sub mono-truncate" title={item.detail}>
                          {item.detail}
                        </div>
                      ) : null}
                    </th>
                    <td>{deviceLabel(item.device_id)}</td>
                    <td>
                      <span className={`status-badge ${badge.cls}`}>{badge.text}</span>
                    </td>
                    <td className="tabular cell-sub">{formatClock(item.created_at)}</td>
                    <td>
                      {item.error_message ? (
                        <span className="text-danger">{item.error_message}</span>
                      ) : item.completed_at ? (
                        <div className="row-actions">
                          <span className="cell-sub tabular">
                            完成于 {formatClock(item.completed_at)}
                          </span>
                          {canPreviewShot && targetDev ? (
                            <button
                              type="button"
                              className="btn btn--secondary btn--sm"
                              onClick={() => onViewScreenshot?.(targetDev)}
                            >
                              <Camera size={13} aria-hidden="true" />
                              查看截图
                            </button>
                          ) : null}
                        </div>
                      ) : (
                        <span className="cell-sub">等待设备回报</span>
                      )}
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
