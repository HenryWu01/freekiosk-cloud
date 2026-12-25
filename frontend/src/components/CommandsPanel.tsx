import { useState, type FormEvent } from 'react';
import { Send } from 'lucide-react';
import type { DeviceSummary } from '../types/cloud';

interface CommandsPanelProps {
  devices: DeviceSummary[];
  submitting: boolean;
  onSendCommand: (payload: {
    device_id: string;
    type: string;
    params: Record<string, unknown>;
  }) => Promise<void>;
}

const COMMAND_OPTIONS: Array<{
  type: string;
  label: string;
  desc: string;
  paramKind?: 'toast' | 'launch_app' | 'speak' | 'execute_js';
}> = [
  { type: 'screenshot', label: '远程截屏 (screenshot)', desc: '立即截取当前屏幕并回传至控制台' },
  { type: 'reload', label: '刷新界面 (reload)', desc: '重新加载当前 Kiosk 页面或界面' },
  { type: 'wake', label: '唤醒设备 (wake)', desc: '退出屏保并点亮屏幕' },
  { type: 'screen_on', label: '点亮屏幕 (screen_on)', desc: '强制开启屏幕背光' },
  { type: 'screen_off', label: '熄灭屏幕 (screen_off)', desc: '强制关闭屏幕显示' },
  { type: 'screensaver_on', label: '启动屏保 (screensaver_on)', desc: '立即进入屏保模式' },
  { type: 'screensaver_off', label: '关闭屏保 (screensaver_off)', desc: '退出屏保回到主界面' },
  { type: 'clear_cache', label: '清理缓存 (clear_cache)', desc: '清除 WebView 缓存文件' },
  { type: 'toast', label: '弹出提示消息 (toast)', desc: '在平板底部显示一条提示文字', paramKind: 'toast' },
  { type: 'launch_app', label: '启动指定应用 (launch_app)', desc: '切换到指定 Android 包名应用', paramKind: 'launch_app' },
  { type: 'speak', label: '语音播报 (speak)', desc: '使用系统 TTS 朗读一段文本', paramKind: 'speak' },
  { type: 'execute_js', label: '执行网页脚本 (execute_js)', desc: '在 WebView 中执行自定义 JavaScript', paramKind: 'execute_js' },
  { type: 'reboot', label: '重启设备 (reboot)', desc: '需要 Device Owner 权限重启整机' },
];

export function CommandsPanel({
  devices,
  submitting,
  onSendCommand,
}: CommandsPanelProps) {
  const activeDevices = devices.filter((d) => !d.unenrolled_at);
  const [targetDevice, setTargetDevice] = useState('all');
  const [cmdType, setCmdType] = useState('screenshot');
  const [message, setMessage] = useState('');
  const [pkgName, setPkgName] = useState('');
  const [jsCode, setJsCode] = useState('');

  const selectedMeta = COMMAND_OPTIONS.find((c) => c.type === cmdType);

  const handleSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!e.currentTarget.checkValidity()) {
      e.currentTarget.reportValidity();
      return;
    }
    const params: Record<string, unknown> = {};
    if (cmdType === 'toast') params.message = message.trim();
    if (cmdType === 'speak') params.text = message.trim();
    if (cmdType === 'launch_app') params.package = pkgName.trim();
    if (cmdType === 'execute_js') params.code = jsCode;

    await onSendCommand({
      device_id: targetDevice,
      type: cmdType,
      params,
    });
  };

  return (
    <section className="panel-card" aria-labelledby="commands-heading">
      <div className="panel-card__head">
        <div>
          <h2 id="commands-heading">远程运维指令</h2>
          <p>
            向单台或全部在线平板下发标准 FreeKiosk Cloud 控制指令，结果会自动回传至执行记录。
          </p>
        </div>
      </div>

      <form onSubmit={handleSubmit} className="stack-form">
        <div className="form-grid">
          <div className="field">
            <label htmlFor="cmd-target">目标设备</label>
            <span id="cmd-target-hint" className="field__hint">
              共 {activeDevices.length} 台活跃设备可接收指令
            </span>
            <select
              id="cmd-target"
              value={targetDevice}
              onChange={(e) => setTargetDevice(e.target.value)}
              aria-describedby="cmd-target-hint"
              aria-invalid="false"
            >
              <option value="all">全部活跃设备 ({activeDevices.length} 台)</option>
              {activeDevices.map((d) => (
                <option key={d.device_id} value={d.device_id}>
                  {[d.device_info?.manufacturer, d.device_info?.model]
                    .filter(Boolean)
                    .join(' ') || d.device_id.slice(0, 8)}{' '}
                  ({d.online ? '在线' : '离线'})
                </option>
              ))}
            </select>
          </div>

          <div className="field">
            <label htmlFor="cmd-type">指令类型</label>
            <span id="cmd-type-hint" className="field__hint">
              {selectedMeta?.desc}
            </span>
            <select
              id="cmd-type"
              value={cmdType}
              onChange={(e) => setCmdType(e.target.value)}
              aria-describedby="cmd-type-hint"
              aria-invalid="false"
            >
              {COMMAND_OPTIONS.map((opt) => (
                <option key={opt.type} value={opt.type}>
                  {opt.label}
                </option>
              ))}
            </select>
          </div>
        </div>

        {selectedMeta?.paramKind === 'toast' || selectedMeta?.paramKind === 'speak' ? (
          <div className="field">
            <label htmlFor="cmd-message">
              {cmdType === 'toast' ? '提示消息内容' : '语音播报文本'}
            </label>
            <span id="cmd-message-hint" className="field__hint">
              将直接展示或播报在目标设备上
            </span>
            <input
              id="cmd-message"
              type="text"
              required
              value={message}
              onChange={(e) => setMessage(e.target.value)}
              placeholder="输入要发送的内容"
              aria-describedby="cmd-message-hint"
              data-error="cmd-message-error"
              aria-invalid="false"
            />
            <div id="cmd-message-error" className="error-msg">
              <span role="img" aria-label="错误">!</span> 请输入要发送的文字内容。
            </div>
          </div>
        ) : null}

        {selectedMeta?.paramKind === 'launch_app' ? (
          <div className="field">
            <label htmlFor="cmd-pkg">启动应用包名</label>
            <span id="cmd-pkg-hint" className="field__hint">
              填写已安装在平板上的 Android 应用包名
            </span>
            <input
              id="cmd-pkg"
              type="text"
              required
              pattern="^[a-zA-Z][a-zA-Z0-9_]*(\.[a-zA-Z0-9_]+)+$"
              value={pkgName}
              onChange={(e) => setPkgName(e.target.value)}
              placeholder="com.example.kioskapp"
              aria-describedby="cmd-pkg-hint"
              data-error="cmd-pkg-error"
              aria-invalid="false"
            />
            <div id="cmd-pkg-error" className="error-msg">
              <span role="img" aria-label="错误">!</span> 请输入合法的 Android 包名。
            </div>
          </div>
        ) : null}

        {selectedMeta?.paramKind === 'execute_js' ? (
          <div className="field">
            <label htmlFor="cmd-js">JavaScript 脚本内容</label>
            <span id="cmd-js-hint" className="field__hint">
              仅在 WebView 模式下生效
            </span>
            <textarea
              id="cmd-js"
              rows={4}
              required
              value={jsCode}
              onChange={(e) => setJsCode(e.target.value)}
              placeholder="window.location.reload();"
              aria-describedby="cmd-js-hint"
              data-error="cmd-js-error"
              aria-invalid="false"
            />
            <div id="cmd-js-error" className="error-msg">
              <span role="img" aria-label="错误">!</span> 请输入要执行的 JavaScript 代码。
            </div>
          </div>
        ) : null}

        <div className="form-actions">
          <button
            type="submit"
            className="btn btn--primary"
            disabled={submitting || activeDevices.length === 0}
          >
            <Send size={15} aria-hidden="true" />
            {submitting ? '正在下发...' : '发送远程指令'}
          </button>
        </div>
      </form>
    </section>
  );
}
