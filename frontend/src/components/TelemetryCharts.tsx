import { formatClock } from '../api/client';
import type { TelemetrySample } from '../types/cloud';

interface TelemetryChartsProps {
  samples: TelemetrySample[];
  hours: number;
  loading: boolean;
  isTv: boolean;
  onChangeHours: (h: number) => void;
}

interface SparklineProps {
  title: string;
  unit: string;
  points: Array<{ time: string; value: number }>;
  minHint?: number;
  maxHint?: number;
  color: string;
  fill: string;
}

function SparklineCard({
  title,
  unit,
  points,
  minHint,
  maxHint,
  color,
  fill,
}: SparklineProps) {
  if (points.length === 0) {
    return (
      <div className="spark-card">
        <div className="spark-card__head">
          <span>{title}</span>
          <span className="cell-sub">暂无采样</span>
        </div>
      </div>
    );
  }

  const values = points.map((p) => p.value);
  const rawMin = Math.min(...values);
  const rawMax = Math.max(...values);
  const min = minHint !== undefined ? Math.min(minHint, rawMin) : rawMin;
  const max = maxHint !== undefined ? Math.max(maxHint, rawMax) : rawMax;
  const span = max - min || 1;

  const width = 280;
  const height = 68;
  const padX = 4;
  const padY = 6;
  const plotW = width - padX * 2;
  const plotH = height - padY * 2;

  const coords = points.map((p, idx) => {
    const x =
      points.length === 1
        ? width / 2
        : padX + (idx / (points.length - 1)) * plotW;
    const y = padY + plotH - ((p.value - min) / span) * plotH;
    return { x, y };
  });

  const linePath = coords
    .map((c, idx) => `${idx === 0 ? 'M' : 'L'} ${c.x.toFixed(1)} ${c.y.toFixed(1)}`)
    .join(' ');
  const areaPath =
    coords.length > 1
      ? `${linePath} L ${coords[coords.length - 1].x.toFixed(1)} ${(height - padY).toFixed(1)} L ${coords[0].x.toFixed(1)} ${(height - padY).toFixed(1)} Z`
      : '';

  const latest = points[points.length - 1];
  const first = points[0];

  return (
    <div className="spark-card">
      <div className="spark-card__head">
        <span className="spark-card__title">{title}</span>
        <strong className="spark-card__latest tabular">
          {latest.value} {unit}
        </strong>
      </div>
      <svg
        viewBox={`0 0 ${width} ${height}`}
        className="spark-svg"
        role="img"
        aria-label={`${title} 趋势：最低 ${rawMin} ${unit}，最高 ${rawMax} ${unit}，最新 ${latest.value} ${unit}`}
      >
        {areaPath ? <path d={areaPath} fill={fill} /> : null}
        {coords.length > 1 ? (
          <path d={linePath} fill="none" stroke={color} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
        ) : (
          <circle cx={coords[0].x} cy={coords[0].y} r="3.5" fill={color} />
        )}
      </svg>
      <div className="spark-card__foot tabular">
        <span>
          最小 {rawMin} / 最大 {rawMax} {unit}
        </span>
        <span>
          {formatClock(first.time).slice(6, 11)} – {formatClock(latest.time).slice(6, 11)}
        </span>
      </div>
    </div>
  );
}

export function TelemetryCharts({
  samples,
  hours,
  loading,
  isTv,
  onChangeHours,
}: TelemetryChartsProps) {
  const batteryPts = samples
    .filter((s) => typeof s.battery_level === 'number')
    .map((s) => ({ time: s.recorded_at, value: s.battery_level as number }));
  const storagePts = samples
    .filter((s) => typeof s.free_storage_mb === 'number')
    .map((s) => ({ time: s.recorded_at, value: s.free_storage_mb as number }));
  const memoryPts = samples
    .filter((s) => typeof s.free_memory_mb === 'number')
    .map((s) => ({ time: s.recorded_at, value: s.free_memory_mb as number }));
  const wifiPts = samples
    .filter((s) => typeof s.wifi_signal_dbm === 'number')
    .map((s) => ({ time: s.recorded_at, value: s.wifi_signal_dbm as number }));

  return (
    <div className="telemetry-card">
      <div className="secret-head">
        <h3>历史遥测趋势 ({samples.length} 个采样点)</h3>
        <div className="segmented-control segmented-control--triple" role="group" aria-label="遥测时间范围">
          {[
            { h: 6, label: '6 小时' },
            { h: 24, label: '24 小时' },
            { h: 168, label: '7 天' },
          ].map((opt) => (
            <button
              key={opt.h}
              type="button"
              className={hours === opt.h ? 'segmented-control__item is-active' : 'segmented-control__item'}
              onClick={() => onChangeHours(opt.h)}
            >
              {opt.label}
            </button>
          ))}
        </div>
      </div>

      {loading ? (
        <p className="cell-sub">正在加载遥测历史...</p>
      ) : samples.length === 0 ? (
        <p className="cell-sub">设备上报新心跳后，系统会每分钟自动采样并在此绘制趋势曲线。</p>
      ) : (
        <div className="spark-grid">
          {!isTv || batteryPts.length > 0 ? (
            <SparklineCard
              title="电池电量"
              unit="%"
              points={batteryPts}
              minHint={0}
              maxHint={100}
              color="#1665F5"
              fill="rgba(22, 101, 245, 0.12)"
            />
          ) : null}
          <SparklineCard
            title="剩余存储"
            unit="MB"
            points={storagePts}
            color="#0D8A5F"
            fill="rgba(13, 138, 95, 0.12)"
          />
          <SparklineCard
            title="剩余内存"
            unit="MB"
            points={memoryPts}
            color="#0E4CC4"
            fill="rgba(14, 76, 196, 0.10)"
          />
          <SparklineCard
            title="Wi-Fi 信号"
            unit="dBm"
            points={wifiPts}
            minHint={-95}
            maxHint={-30}
            color="#2563EB"
            fill="rgba(37, 99, 235, 0.12)"
          />
        </div>
      )}
    </div>
  );
}
