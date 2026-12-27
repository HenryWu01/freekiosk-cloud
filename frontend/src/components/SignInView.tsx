import { useState, type FormEvent } from 'react';
import { Eye, EyeOff, LockKeyhole, ShieldCheck, Radio, Database } from 'lucide-react';

interface SignInViewProps {
  initialBaseUrl: string;
  loading: boolean;
  error: string | null;
  onConnect: (baseUrl: string, token: string) => void;
}

export function SignInView({
  initialBaseUrl,
  loading,
  error,
  onConnect,
}: SignInViewProps) {
  const [token, setToken] = useState('');
  const [baseUrl, setBaseUrl] = useState(initialBaseUrl);
  const [showToken, setShowToken] = useState(false);
  const [showAdvanced, setShowAdvanced] = useState(Boolean(initialBaseUrl));

  const handleSubmit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!e.currentTarget.checkValidity()) {
      e.currentTarget.reportValidity();
      return;
    }
    onConnect(baseUrl.trim(), token.trim());
  };

  return (
    <main className="signin-shell">
      <section className="signin-layout" aria-label="连接 Open FreeKiosk Cloud 控制台">
        <aside className="signin-hero">
          <div className="signin-brand">
            <span className="brand-mark brand-mark--light" aria-hidden="true">
              FK
            </span>
            <div>
              <div className="signin-brand__title">Open FreeKiosk Cloud</div>
              <div className="signin-brand__sub">一个轻量化的 FreeKiosk Cloud 实现</div>
            </div>
          </div>

          <h1 className="signin-hero__headline">
            Open FreeKiosk Cloud
          </h1>
          <p className="signin-hero__lead">
            一个轻量化的 FreeKiosk Cloud 实现。基于 Go + GORM 与 Laravel Go 构建的轻量本地控制面，实现 FreeKiosk Cloud 的核心功能。
          </p>

          <ul className="signin-pillars">
            <li>
              <ShieldCheck size={18} aria-hidden="true" />
              <div>
                <strong>配置漂移检测与自动纠偏</strong>
                <span>绑定配置模板后持续比对平板本地状态，检测到篡改即自动拉回，并保留完整版本 Diff 与一键回滚。</span>
              </div>
            </li>
            <li>
              <Radio size={18} aria-hidden="true" />
              <div>
                <strong>静默 APK 推送通道</strong>
                <span>支持 FreeKiosk 自更新及第三方业务应用无感安装。</span>
              </div>
            </li>
            <li>
              <Database size={18} aria-hidden="true" />
              <div>
                <strong>SQLite 持久化存储</strong>
                <span>设备凭证、注册令牌与执行记录落盘保存，服务重启不丢失已注册设备。</span>
              </div>
            </li>
          </ul>
        </aside>

        <div className="signin-card">
          <div className="signin-card__head">
            <div className="signin-card__icon" aria-hidden="true">
              <LockKeyhole size={20} />
            </div>
            <h2>管理员凭证验证</h2>
            <p>输入后端启动日志中打印的 Admin Token（或环境变量 ADMIN_TOKEN）。</p>
          </div>

          {error ? (
            <div className="inline-alert inline-alert--error" role="alert">
              {error}
            </div>
          ) : null}

          <form onSubmit={handleSubmit} className="stack-form" noValidate={false}>
            <div className="field">
              <label htmlFor="admin-token">管理员令牌 (ADMIN_TOKEN)</label>
              <span id="admin-token-hint" className="field__hint">
                可在 Go 后端控制台启动输出的 Admin token 一行复制
              </span>
              <div className="input-with-action">
                <input
                  id="admin-token"
                  name="adminToken"
                  type={showToken ? 'text' : 'password'}
                  value={token}
                  onChange={(e) => setToken(e.target.value)}
                  required
                  minLength={4}
                  autoComplete="current-password"
                  placeholder="粘贴 Admin Token"
                  aria-describedby="admin-token-hint"
                  data-error="admin-token-error"
                  aria-invalid="false"
                />
                <button
                  type="button"
                  className="icon-btn icon-btn--inset"
                  onClick={() => setShowToken((v) => !v)}
                  aria-label={showToken ? '隐藏令牌' : '显示令牌'}
                >
                  {showToken ? <EyeOff size={16} aria-hidden="true" /> : <Eye size={16} aria-hidden="true" />}
                </button>
              </div>
              <div id="admin-token-error" className="error-msg">
                <span role="img" aria-label="错误">!</span> 请输入至少 4 位管理员令牌。
              </div>
            </div>

            <div className="signin-advanced-toggle">
              <button
                type="button"
                className="text-btn"
                onClick={() => setShowAdvanced((v) => !v)}
              >
                {showAdvanced ? '收起后端地址设置' : '自定义后端 API 地址（跨域调试时使用）'}
              </button>
            </div>

            {showAdvanced ? (
              <div className="field">
                <label htmlFor="api-base-url">后端服务地址（可选）</label>
                <span id="api-base-url-hint" className="field__hint">
                  留空则使用当前站点同源或 Vite 本地代理（http://127.0.0.1:8787）
                </span>
                <input
                  id="api-base-url"
                  name="baseUrl"
                  type="url"
                  value={baseUrl}
                  onChange={(e) => setBaseUrl(e.target.value)}
                  placeholder="https://kiosk-cloud.example.com"
                  aria-describedby="api-base-url-hint"
                  data-error="api-base-url-error"
                  aria-invalid="false"
                />
                <div id="api-base-url-error" className="error-msg">
                  <span role="img" aria-label="错误">!</span> 请输入以 http:// 或 https:// 开头的完整地址。
                </div>
              </div>
            ) : null}

            <button type="submit" className="btn btn--primary btn--block" disabled={loading}>
              {loading ? '正在验证并加载设备...' : '进入控制台'}
            </button>
          </form>
        </div>
      </section>
    </main>
  );
}
