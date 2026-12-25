import { useEffect, useState, type FormEvent } from 'react';
import { Bell, Plus, RefreshCw, Send, Trash2 } from 'lucide-react';
import { formatClock } from '../api/client';
import type {
  AlertChannelConfig,
  AlertChannelSummary,
  AlertChannelType,
  AlertEvent,
  AlertRules,
} from '../types/cloud';

interface AlertsPanelProps {
  rules: AlertRules;
  channels: AlertChannelSummary[];
  events: AlertEvent[];
  loading: boolean;
  busy: boolean;
  onSaveRules: (rules: AlertRules) => Promise<void>;
  onCreateChannel: (payload: {
    name: string;
    type: AlertChannelType;
    enabled: boolean;
    config: AlertChannelConfig;
  }) => Promise<void>;
  onToggleChannel: (ch: AlertChannelSummary) => Promise<void>;
  onTestChannel: (ch: AlertChannelSummary) => Promise<void>;
  onDeleteChannel: (ch: AlertChannelSummary) => void;
  onEvaluateNow: () => Promise<void>;
}

const CHANNEL_LABELS: Record<AlertChannelType, string> = {
  feishu: '飞书自定义机器人',
  wecom: '企业微信群机器人',
  slack: 'Slack Webhook',
  discord: 'Discord Webhook',
  webhook: '通用 Webhook（HMAC 签名）',
  ntfy: 'ntfy 推送',
  email: 'Email (SMTP)',
};

const RULE_LABELS: Record<string, string> = {
  offline: '设备离线',
  online_recovery: '恢复上线',
  low_battery: '低电量',
  low_storage: '低存储',
  test: '测试通知',
};

export function AlertsPanel({
  rules,
  channels,
  events,
  loading,
  busy,
  onSaveRules,
  onCreateChannel,
  onToggleChannel,
  onTestChannel,
  onDeleteChannel,
  onEvaluateNow,
}: AlertsPanelProps) {
  const [draftRules, setDraftRules] = useState<AlertRules>(rules);
  useEffect(() => {
    setDraftRules(rules);
  }, [rules]);

  // New channel form
  const [chName, setChName] = useState('');
  const [chType, setChType] = useState<AlertChannelType>('feishu');
  const [url, setUrl] = useState('');
  const [secret, setSecret] = useState('');
  const [token, setToken] = useState('');
  const [priority, setPriority] = useState('default');
  const [smtpHost, setSmtpHost] = useState('');
  const [smtpPort, setSmtpPort] = useState('587');
  const [smtpUser, setSmtpUser] = useState('');
  const [smtpPass, setSmtpPass] = useState('');
  const [smtpFrom, setSmtpFrom] = useState('');
  const [smtpTo, setSmtpTo] = useState('');
  const [smtpTls, setSmtpTls] = useState(true);

  const handleRulesSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    await onSaveRules(draftRules);
  };

  const handleChannelSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!e.currentTarget.checkValidity()) {
      e.currentTarget.reportValidity();
      return;
    }
    const config: AlertChannelConfig =
      chType === 'email'
        ? {
            smtp_host: smtpHost.trim(),
            smtp_port: Number(smtpPort) || 587,
            smtp_username: smtpUser.trim() || undefined,
            smtp_password: smtpPass || undefined,
            from: smtpFrom.trim(),
            to: smtpTo.trim(),
            use_tls: smtpTls,
          }
        : chType === 'ntfy'
          ? {
              url: url.trim(),
              token: token.trim() || undefined,
              priority,
            }
          : {
              url: url.trim(),
              secret: secret.trim() || undefined,
            };

    await onCreateChannel({
      name: chName.trim(),
      type: chType,
      enabled: true,
      config,
    });
    setChName('');
    setUrl('');
    setSecret('');
    setToken('');
    setSmtpPass('');
  };

  return (
    <div className="section-stack">
      <div className="two-col-grid">
        <section className="panel-card" aria-labelledby="alert-rules-heading">
          <div className="panel-card__head">
            <div>
              <h2 id="alert-rules-heading">告警巡检规则</h2>
              <p>后台每 30 秒自动巡检所有在线与离线设备，触发后在冷却期内不重复刷屏。</p>
            </div>
            <button
              type="button"
              className="btn btn--secondary btn--sm"
              disabled={busy}
              onClick={() => void onEvaluateNow()}
            >
              <RefreshCw size={14} aria-hidden="true" />
              立即巡检
            </button>
          </div>

          <form onSubmit={handleRulesSubmit} className="stack-form">
            <label className="checkbox-row">
              <input
                type="checkbox"
                checked={draftRules.enabled}
                onChange={(e) => setDraftRules((r) => ({ ...r, enabled: e.target.checked }))}
              />
              <span>启用后台告警检测引擎</span>
            </label>

            <div className="form-grid">
              <div className="field">
                <label htmlFor="ar-offline">离线判定阈值（秒）</label>
                <span id="ar-offline-hint" className="field__hint">建议 ≥ 90 秒（客户端心跳周期 30 秒）</span>
                <input
                  id="ar-offline"
                  type="number"
                  min={30}
                  max={86400}
                  value={draftRules.offline_threshold_seconds}
                  onChange={(e) =>
                    setDraftRules((r) => ({
                      ...r,
                      offline_threshold_seconds: Number(e.target.value) || 120,
                    }))
                  }
                  aria-describedby="ar-offline-hint"
                />
              </div>

              <div className="field">
                <label htmlFor="ar-cooldown">同类告警冷却时间（分钟）</label>
                <span id="ar-cooldown-hint" className="field__hint">低电量 / 低存储的防抖间隔</span>
                <input
                  id="ar-cooldown"
                  type="number"
                  min={1}
                  max={1440}
                  value={draftRules.cooldown_minutes}
                  onChange={(e) =>
                    setDraftRules((r) => ({
                      ...r,
                      cooldown_minutes: Number(e.target.value) || 15,
                    }))
                  }
                  aria-describedby="ar-cooldown-hint"
                />
              </div>

              <div className="field">
                <label htmlFor="ar-battery">低电量阈值（%，0 为关闭）</label>
                <span id="ar-battery-hint" className="field__hint">仅对上报电池且未充电的平板生效</span>
                <input
                  id="ar-battery"
                  type="number"
                  min={0}
                  max={99}
                  value={draftRules.battery_low_percent}
                  onChange={(e) =>
                    setDraftRules((r) => ({
                      ...r,
                      battery_low_percent: Number(e.target.value) || 0,
                    }))
                  }
                  aria-describedby="ar-battery-hint"
                />
              </div>

              <div className="field">
                <label htmlFor="ar-storage">低剩余存储阈值（MB，0 为关闭）</label>
                <span id="ar-storage-hint" className="field__hint">剩余空间低于此值时触发告警</span>
                <input
                  id="ar-storage"
                  type="number"
                  min={0}
                  max={100000}
                  value={draftRules.storage_low_mb}
                  onChange={(e) =>
                    setDraftRules((r) => ({
                      ...r,
                      storage_low_mb: Number(e.target.value) || 0,
                    }))
                  }
                  aria-describedby="ar-storage-hint"
                />
              </div>
            </div>

            <label className="checkbox-row">
              <input
                type="checkbox"
                checked={draftRules.notify_on_online_recovery}
                onChange={(e) =>
                  setDraftRules((r) => ({ ...r, notify_on_online_recovery: e.target.checked }))
                }
              />
              <span>离线设备恢复心跳时推送「恢复上线」通知</span>
            </label>

            <div className="form-actions">
              <button type="submit" className="btn btn--primary" disabled={busy}>
                保存告警规则
              </button>
            </div>
          </form>
        </section>

        <section className="panel-card" aria-labelledby="alert-ch-form-heading">
          <div className="panel-card__head">
            <div>
              <h2 id="alert-ch-form-heading">添加通知通道</h2>
              <p>
                所有 Webhook 密钥、ntfy Token 与 SMTP 密码均以 AES-256-GCM 加密存库；Webhook 支持 <code>X-FreeKiosk-Signature</code> HMAC-SHA256 验签。
              </p>
            </div>
          </div>

          <form onSubmit={handleChannelSubmit} className="stack-form">
            <div className="form-grid">
              <div className="field">
                <label htmlFor="ach-name">通道名称</label>
                <input
                  id="ach-name"
                  type="text"
                  required
                  value={chName}
                  onChange={(e) => setChName(e.target.value)}
                  placeholder="例如：运维飞书群"
                  data-error="ach-name-error"
                  aria-invalid="false"
                />
                <div id="ach-name-error" className="error-msg">
                  <span role="img" aria-label="错误">!</span> 请输入通道名称。
                </div>
              </div>

              <div className="field">
                <label htmlFor="ach-type">通道类型</label>
                <select
                  id="ach-type"
                  value={chType}
                  onChange={(e) => setChType(e.target.value as AlertChannelType)}
                >
                  {(Object.keys(CHANNEL_LABELS) as AlertChannelType[]).map((k) => (
                    <option key={k} value={k}>
                      {CHANNEL_LABELS[k]}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            {chType === 'email' ? (
              <div className="form-grid">
                <div className="field">
                  <label htmlFor="ach-smtp-host">SMTP 服务器</label>
                  <input
                    id="ach-smtp-host"
                    type="text"
                    required
                    value={smtpHost}
                    onChange={(e) => setSmtpHost(e.target.value)}
                    placeholder="smtp.example.com"
                  />
                </div>
                <div className="field">
                  <label htmlFor="ach-smtp-port">端口</label>
                  <input
                    id="ach-smtp-port"
                    type="number"
                    value={smtpPort}
                    onChange={(e) => setSmtpPort(e.target.value)}
                    placeholder="587 或 465"
                  />
                </div>
                <div className="field">
                  <label htmlFor="ach-smtp-user">SMTP 用户名（可选）</label>
                  <input
                    id="ach-smtp-user"
                    type="text"
                    value={smtpUser}
                    onChange={(e) => setSmtpUser(e.target.value)}
                  />
                </div>
                <div className="field">
                  <label htmlFor="ach-smtp-pass">SMTP 密码 / 授权码</label>
                  <input
                    id="ach-smtp-pass"
                    type="password"
                    value={smtpPass}
                    onChange={(e) => setSmtpPass(e.target.value)}
                    autoComplete="new-password"
                  />
                </div>
                <div className="field">
                  <label htmlFor="ach-smtp-from">发件人 (From)</label>
                  <input
                    id="ach-smtp-from"
                    type="email"
                    required
                    value={smtpFrom}
                    onChange={(e) => setSmtpFrom(e.target.value)}
                    placeholder="alerts@example.com"
                  />
                </div>
                <div className="field">
                  <label htmlFor="ach-smtp-to">收件人（逗号分隔）</label>
                  <input
                    id="ach-smtp-to"
                    type="text"
                    required
                    value={smtpTo}
                    onChange={(e) => setSmtpTo(e.target.value)}
                    placeholder="ops@example.com"
                  />
                </div>
                <label className="checkbox-row">
                  <input
                    type="checkbox"
                    checked={smtpTls}
                    onChange={(e) => setSmtpTls(e.target.checked)}
                  />
                  <span>启用 TLS（465 端口使用隐式 SMTPS）</span>
                </label>
              </div>
            ) : (
              <>
                <div className="field">
                  <label htmlFor="ach-url">
                    {chType === 'ntfy' ? 'ntfy 主题地址' : 'Webhook 地址'}
                  </label>
                  <span id="ach-url-hint" className="field__hint">
                    {chType === 'feishu'
                      ? '飞书群机器人地址，如 https://open.feishu.cn/open-apis/bot/v2/hook/...'
                      : chType === 'wecom'
                        ? '企业微信群机器人地址，如 https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=...'
                        : chType === 'ntfy'
                          ? '如 https://ntfy.sh/my-freekiosk-alerts 或自建 ntfy 地址'
                          : '接收告警 POST JSON 的完整 http(s) URL'}
                  </span>
                  <input
                    id="ach-url"
                    type="url"
                    required
                    value={url}
                    onChange={(e) => setUrl(e.target.value)}
                    placeholder="https://..."
                    aria-describedby="ach-url-hint"
                    data-error="ach-url-error"
                    aria-invalid="false"
                  />
                  <div id="ach-url-error" className="error-msg">
                    <span role="img" aria-label="错误">!</span> 请输入有效的 http:// 或 https:// 地址。
                  </div>
                </div>

                {chType === 'ntfy' ? (
                  <div className="form-grid">
                    <div className="field">
                      <label htmlFor="ach-ntfy-token">Access Token（可选）</label>
                      <input
                        id="ach-ntfy-token"
                        type="password"
                        value={token}
                        onChange={(e) => setToken(e.target.value)}
                        autoComplete="new-password"
                        placeholder="Bearer Token"
                      />
                    </div>
                    <div className="field">
                      <label htmlFor="ach-ntfy-pri">默认优先级</label>
                      <select
                        id="ach-ntfy-pri"
                        value={priority}
                        onChange={(e) => setPriority(e.target.value)}
                      >
                        <option value="default">default</option>
                        <option value="high">high</option>
                        <option value="urgent">urgent</option>
                        <option value="low">low</option>
                      </select>
                    </div>
                  </div>
                ) : (
                  <div className="field">
                    <label htmlFor="ach-secret">签名密钥（可选）</label>
                    <span id="ach-secret-hint" className="field__hint">
                      填写后自动附加 X-FreeKiosk-Signature（飞书同时附加原生 timestamp + sign 校验）
                    </span>
                    <input
                      id="ach-secret"
                      type="password"
                      value={secret}
                      onChange={(e) => setSecret(e.target.value)}
                      autoComplete="new-password"
                      placeholder="HMAC-SHA256 Signing Secret"
                      aria-describedby="ach-secret-hint"
                    />
                  </div>
                )}
              </>
            )}

            <div className="form-actions">
              <button type="submit" className="btn btn--primary" disabled={busy}>
                <Plus size={15} aria-hidden="true" />
                添加通知通道
              </button>
            </div>
          </form>
        </section>
      </div>

      <section className="panel-card" aria-labelledby="channels-list-heading">
        <div className="panel-card__head">
          <div>
            <h2 id="channels-list-heading">已配置的通知通道 ({channels.length})</h2>
            <p>支持随时启停通道，并发送一条测试通知验证可达性。</p>
          </div>
        </div>

        {loading && channels.length === 0 ? (
          <p className="cell-sub">正在加载通知通道...</p>
        ) : channels.length === 0 ? (
          <div className="empty-state empty-state--compact">
            <Bell size={22} aria-hidden="true" />
            <p>尚未添加任何告警通知通道。</p>
          </div>
        ) : (
          <div tabIndex={0} role="region" aria-labelledby="channels-table-caption" className="table-wrapper">
            <table className="data-table data-table--channels">
              <caption id="channels-table-caption" className="visually-hidden">
                告警通知通道列表
              </caption>
              <thead>
                <tr>
                  <th scope="col">名称</th>
                  <th scope="col">类型</th>
                  <th scope="col">目标配置</th>
                  <th scope="col">状态</th>
                  <th scope="col">操作</th>
                </tr>
              </thead>
              <tbody>
                {channels.map((ch) => (
                  <tr key={ch.id}>
                    <th scope="row">{ch.name}</th>
                    <td>
                      <span className="status-badge status-badge--blue">
                        {CHANNEL_LABELS[ch.type] || ch.type}
                      </span>
                    </td>
                    <td>
                      <div className="mono-truncate" title={ch.config.url || ch.config.to || ''}>
                        {ch.config.url || `${ch.config.smtp_host || ''} → ${ch.config.to || ''}`}
                      </div>
                      {ch.has_secret ? <div className="cell-sub">已启用密钥/签名保护</div> : null}
                    </td>
                    <td>
                      <button
                        type="button"
                        className={
                          ch.enabled
                            ? 'status-badge status-badge--online clickable-badge'
                            : 'status-badge status-badge--muted clickable-badge'
                        }
                        onClick={() => void onToggleChannel(ch)}
                      >
                        {ch.enabled ? '已启用' : '已暂停'}
                      </button>
                    </td>
                    <td>
                      <div className="row-actions">
                        <button
                          type="button"
                          className="btn btn--secondary btn--sm"
                          disabled={busy}
                          onClick={() => void onTestChannel(ch)}
                        >
                          <Send size={13} aria-hidden="true" />
                          发送测试
                        </button>
                        <button
                          type="button"
                          className="btn btn--ghost btn--sm btn--danger-text"
                          onClick={() => onDeleteChannel(ch)}
                          aria-label={`删除通道 ${ch.name}`}
                        >
                          <Trash2 size={13} aria-hidden="true" />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section className="panel-card" aria-labelledby="alert-events-heading">
        <div className="panel-card__head">
          <div>
            <h2 id="alert-events-heading">最近告警事件 ({events.length})</h2>
            <p>记录每次触发的离线、上线恢复、低电量、低存储与测试告警投递结果。</p>
          </div>
        </div>

        {events.length === 0 ? (
          <div className="empty-state empty-state--compact">
            <p>目前没有触发过告警事件，所有设备运行平稳。</p>
          </div>
        ) : (
          <div tabIndex={0} role="region" aria-labelledby="alert-events-caption" className="table-wrapper">
            <table className="data-table data-table--history">
              <caption id="alert-events-caption" className="visually-hidden">
                最近告警事件列表
              </caption>
              <thead>
                <tr>
                  <th scope="col">告警内容</th>
                  <th scope="col">设备</th>
                  <th scope="col">级别 / 类型</th>
                  <th scope="col">触发时间</th>
                  <th scope="col">投递结果</th>
                </tr>
              </thead>
              <tbody>
                {events.map((ev) => (
                  <tr key={ev.id}>
                    <th scope="row">{ev.message}</th>
                    <td>{ev.device_name}</td>
                    <td>
                      <span
                        className={`status-badge ${
                          ev.severity === 'critical'
                            ? 'status-badge--error'
                            : ev.severity === 'warning'
                              ? 'status-badge--warn'
                              : 'status-badge--blue'
                        }`}
                      >
                        {RULE_LABELS[ev.rule_type] || ev.rule_type}
                      </span>
                    </td>
                    <td className="tabular cell-sub">{formatClock(ev.created_at)}</td>
                    <td>
                      <span className="tabular cell-sub">
                        成功 {ev.delivered_count} / 失败 {ev.failed_count}
                      </span>
                      {ev.delivery_error ? (
                        <div className="text-danger">{ev.delivery_error}</div>
                      ) : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}
