import { useState, type FormEvent } from 'react';
import { Copy, KeyRound, Plus, Terminal, Trash2 } from 'lucide-react';
import { formatClock } from '../api/client';
import type { EnrollmentToken } from '../types/cloud';

interface TokensAdbPanelProps {
  tokens: EnrollmentToken[];
  publicBaseUrl: string;
  creating: boolean;
  onCreateToken: (payload: {
    reusable: boolean;
    ttl_hours?: number;
    never_expires?: boolean;
    note?: string;
  }) => Promise<EnrollmentToken | null>;
  onDeleteToken: (token: string) => Promise<void>;
  onCopy: (text: string, label: string) => void;
}

export function TokensAdbPanel({
  tokens,
  publicBaseUrl,
  creating,
  onCreateToken,
  onDeleteToken,
  onCopy,
}: TokensAdbPanelProps) {
  const [note, setNote] = useState('');
  const [reusable, setReusable] = useState(false);
  const [ttlHours, setTtlHours] = useState('24');
  const [neverExpires, setNeverExpires] = useState(false);
  const [selectedToken, setSelectedToken] = useState<string>('');

  const activeToken = selectedToken || tokens[0]?.token || '<ENROLLMENT_TOKEN>';

  const step1Cmd = `adb shell am start -n com.freekiosk/.MainActivity \\
  --es cloud_url "${publicBaseUrl}" \\
  --es cloud_token "${activeToken}"`;

  const step2Cmd = `# 等待约 5 秒让平板完成首次云端注册（注册会重置本地设置一次），
# 随后再执行你现有的 ADB 配置下发命令，之后所有心跳 sync_action="none" 均不会覆盖：
adb shell am start -n com.freekiosk/.MainActivity \\
  --es display_mode "external_app" \\
  --es multi_app_appearance '{"backgroundColor":"#ffffff"}'`;

  const handleSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!e.currentTarget.checkValidity()) {
      e.currentTarget.reportValidity();
      return;
    }
    const created = await onCreateToken({
      reusable,
      never_expires: neverExpires,
      ttl_hours: neverExpires ? undefined : Number(ttlHours) || 24,
      note: note.trim() || undefined,
    });
    if (created) {
      setSelectedToken(created.token);
      setNote('');
    }
  };

  return (
    <div className="section-stack">
      <div className="two-col-grid">
        <section className="panel-card" aria-labelledby="token-create-heading">
          <div className="panel-card__head">
            <div>
              <h2 id="token-create-heading">生成设备注册令牌</h2>
              <p>供新平板通过 <code>POST /api/v1/devices/enroll/</code> 接入本地云端。</p>
            </div>
          </div>

          <form onSubmit={handleSubmit} className="stack-form">
            <div className="field">
              <label htmlFor="token-note">备注名称（可选）</label>
              <span id="token-note-hint" className="field__hint">
                例如：实验室 2 号联想平板、产线大屏批次
              </span>
              <input
                id="token-note"
                type="text"
                maxLength={120}
                value={note}
                onChange={(e) => setNote(e.target.value)}
                placeholder="输入设备或批次备注"
                aria-describedby="token-note-hint"
                aria-invalid="false"
              />
            </div>

            <div className="form-grid">
              <div className="field">
                <label htmlFor="token-ttl">有效时长（小时）</label>
                <span id="token-ttl-hint" className="field__hint">
                  过期后不可用于新设备注册，已注册设备不受影响
                </span>
                <input
                  id="token-ttl"
                  type="number"
                  min={1}
                  max={8760}
                  required={!neverExpires}
                  disabled={neverExpires}
                  value={ttlHours}
                  onChange={(e) => setTtlHours(e.target.value)}
                  aria-describedby="token-ttl-hint"
                  data-error="token-ttl-error"
                  aria-invalid="false"
                />
                <div id="token-ttl-error" className="error-msg">
                  <span role="img" aria-label="错误">!</span> 请输入 1 至 8760 之间的小时数。
                </div>
              </div>

              <div className="field checkbox-stack">
                <span className="field__label-text">令牌策略</span>
                <label className="checkbox-row">
                  <input
                    type="checkbox"
                    checked={reusable}
                    onChange={(e) => setReusable(e.target.checked)}
                  />
                  <span>允许批量重复使用（多台平板共用同一令牌）</span>
                </label>
                <label className="checkbox-row">
                  <input
                    type="checkbox"
                    checked={neverExpires}
                    onChange={(e) => setNeverExpires(e.target.checked)}
                  />
                  <span>永不过期</span>
                </label>
              </div>
            </div>

            <div className="form-actions">
              <button type="submit" className="btn btn--primary" disabled={creating}>
                <Plus size={16} aria-hidden="true" />
                {creating ? '正在生成...' : '生成注册令牌'}
              </button>
            </div>
          </form>
        </section>

        <section className="panel-card panel-card--tinted" aria-labelledby="adb-guide-heading">
          <div className="panel-card__head">
            <div>
              <h2 id="adb-guide-heading">ADB 两步上线指引（保留本地配置）</h2>
              <p>
                FreeKiosk 仅在首次注册瞬间重置本机设置一次；按以下顺序操作即可兼得静默 OTA 与完整 ADB 配置自由。
              </p>
            </div>
          </div>

          <div className="code-step">
            <div className="code-step__head">
              <span className="code-step__badge">
                <Terminal size={13} aria-hidden="true" />
                第 1 步 · 注册至本地云端
              </span>
              <button
                type="button"
                className="btn btn--ghost btn--sm"
                onClick={() => onCopy(step1Cmd, '第 1 步 ADB 注册命令')}
              >
                <Copy size={13} aria-hidden="true" />
                复制命令
              </button>
            </div>
            <pre className="code-block">
              <code>{step1Cmd}</code>
            </pre>
          </div>

          <div className="code-step">
            <div className="code-step__head">
              <span className="code-step__badge">
                <Terminal size={13} aria-hidden="true" />
                第 2 步 · 应用你的 ADB 配置
              </span>
              <button
                type="button"
                className="btn btn--ghost btn--sm"
                onClick={() => onCopy(step2Cmd, '第 2 步 ADB 配置示例')}
              >
                <Copy size={13} aria-hidden="true" />
                复制示例
              </button>
            </div>
            <pre className="code-block">
              <code>{step2Cmd}</code>
            </pre>
          </div>
        </section>
      </div>

      <section className="panel-card" aria-labelledby="tokens-list-heading">
        <div className="panel-card__head">
          <div>
            <h2 id="tokens-list-heading">注册令牌列表 ({tokens.length})</h2>
            <p>点击任意令牌可立即代入上方 ADB 命令模板。</p>
          </div>
        </div>

        {tokens.length === 0 ? (
          <div className="empty-state empty-state--compact">
            <KeyRound size={22} aria-hidden="true" />
            <p>还没有可用的注册令牌，可在上方表单创建一个。</p>
          </div>
        ) : (
          <div
            tabIndex={0}
            role="region"
            aria-labelledby="tokens-table-caption"
            className="table-wrapper"
          >
            <table className="data-table data-table--tokens">
              <caption id="tokens-table-caption" className="visually-hidden">
                设备注册令牌列表
              </caption>
              <thead>
                <tr>
                  <th scope="col">令牌值</th>
                  <th scope="col">类型</th>
                  <th scope="col">备注</th>
                  <th scope="col">已使用</th>
                  <th scope="col">过期时间</th>
                  <th scope="col">操作</th>
                </tr>
              </thead>
              <tbody>
                {tokens.map((t) => {
                  const expired = Boolean(
                    t.expires_at && new Date(t.expires_at).getTime() < Date.now(),
                  );
                  const exhausted = !t.reusable && t.used_count > 0;
                  return (
                    <tr
                      key={t.token}
                      className={activeToken === t.token ? 'is-selected-row' : undefined}
                    >
                      <th scope="row">
                        <button
                          type="button"
                          className="hash-btn"
                          onClick={() => {
                            setSelectedToken(t.token);
                            onCopy(t.token, '注册令牌');
                          }}
                        >
                          <code>{t.token}</code>
                          <Copy size={13} aria-hidden="true" />
                        </button>
                      </th>
                      <td>
                        <span className={t.reusable ? 'status-badge status-badge--blue' : 'status-badge status-badge--muted'}>
                          {t.reusable ? '可复用' : '一次性'}
                        </span>
                      </td>
                      <td>{t.note || '—'}</td>
                      <td className="tabular">
                        {t.used_count} 次
                        {exhausted ? <span className="cell-sub">（已耗尽）</span> : null}
                      </td>
                      <td className="tabular">
                        {t.expires_at ? (
                          <span className={expired ? 'text-danger' : undefined}>
                            {formatClock(t.expires_at)}
                            {expired ? '（已过期）' : ''}
                          </span>
                        ) : (
                          '永不过期'
                        )}
                      </td>
                      <td>
                        <button
                          type="button"
                          className="btn btn--ghost btn--sm btn--danger-text"
                          onClick={() => onDeleteToken(t.token)}
                          aria-label={`撤销令牌 ${t.token}`}
                        >
                          <Trash2 size={14} aria-hidden="true" />
                          撤销
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}
