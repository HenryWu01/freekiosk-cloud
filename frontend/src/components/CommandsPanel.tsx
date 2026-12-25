import { useEffect, useState, type FormEvent } from 'react';
import { Eye, EyeOff, Send, TriangleAlert } from 'lucide-react';
import {
  getDeviceDisplayName,
  isDeviceOwnerCapable,
  type DeviceSummary,
  type GroupSummary,
} from '../types/cloud';

interface CommandsPanelProps {
  devices: DeviceSummary[];
  groups: GroupSummary[];
  preselectedTarget: string;
  submitting: boolean;
  onSendCommand: (payload: {
    device_id: string;
    type: string;
    params: Record<string, unknown>;
  }) => Promise<void>;
}

type ParamKind =
  | 'toast'
  | 'launch_app'
  | 'speak'
  | 'play_sound'
  | 'execute_js'
  | 'add_wifi_network';

const COMMAND_OPTIONS: Array<{
  type: string;
  label: string;
  desc: string;
  paramKind?: ParamKind;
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
  { type: 'launch_app', label: '启动指定应用 (launch_app)', desc: '切换到指定 Android 包名应用（传递 package_name）', paramKind: 'launch_app' },
  { type: 'add_wifi_network', label: '预置 Wi-Fi 网络 (add_wifi_network)', desc: '将新 Wi-Fi 凭据写入系统备选网络，不会立即断网切换', paramKind: 'add_wifi_network' },
  { type: 'speak', label: '语音播报 (speak)', desc: '使用系统 TTS 朗读一段文本', paramKind: 'speak' },
  { type: 'play_sound', label: '播放音频 (play_sound)', desc: '从指定 URL 播放提示音或音频文件', paramKind: 'play_sound' },
  { type: 'audio_stop', label: '停止音频播放 (audio_stop)', desc: '立即停止当前正在播放的语音或音频' },
  { type: 'execute_js', label: '执行网页脚本 (execute_js)', desc: '在 WebView 中执行自定义 JavaScript', paramKind: 'execute_js' },
  { type: 'reboot', label: '重启设备 (reboot)', desc: '需要 Device Owner 权限重启整机' },
];

export function CommandsPanel({
  devices,
  groups,
  preselectedTarget,
  submitting,
  onSendCommand,
}: CommandsPanelProps) {
  const activeDevices = devices.filter((d) => !d.unenrolled_at);
  const [targetDevice, setTargetDevice] = useState(preselectedTarget || 'all');
  const [cmdType, setCmdType] = useState('screenshot');
  const [message, setMessage] = useState('');
  const [pkgName, setPkgName] = useState('');
  const [soundUrl, setSoundUrl] = useState('');
  const [wifiSsid, setWifiSsid] = useState('');
  const [wifiPassword, setWifiPassword] = useState('');
  const [showWifiPwd, setShowWifiPwd] = useState(false);
  const [jsCode, setJsCode] = useState('');

  useEffect(() => {
    if (preselectedTarget) setTargetDevice(preselectedTarget);
  }, [preselectedTarget]);

  const matchedTargets =
    targetDevice === 'all'
      ? activeDevices
      : targetDevice.startsWith('group:')
        ? activeDevices.filter((d) => d.group_id === targetDevice.slice(6))
        : activeDevices.filter((d) => d.device_id === targetDevice);

  const nonDoTargets = matchedTargets.filter((d) => !isDeviceOwnerCapable(d));
  const rebootBlockedSingle =
    cmdType === 'reboot' &&
    !targetDevice.startsWith('group:') &&
    targetDevice !== 'all' &&
    matchedTargets.length === 1 &&
    nonDoTargets.length === 1;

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
    if (cmdType === 'launch_app') params.package_name = pkgName.trim();
    if (cmdType === 'play_sound') params.url = soundUrl.trim();
    if (cmdType === 'add_wifi_network') {
      params.ssid = wifiSsid.trim();
      params.password = wifiPassword;
    }
    if (cmdType === 'execute_js') params.code = jsCode;

    await onSendCommand({
      device_id: targetDevice,
      type: cmdType,
      params,
    });
    if (cmdType === 'add_wifi_network') {
      setWifiPassword('');
    }
  };

  return (
    <section className="panel-card" aria-labelledby="commands-heading">
      <div className="panel-card__head">
        <div>
          <h2 id="commands-heading">远程运维指令</h2>
          <p>
            与 FreeKiosk 客户端 <code>CloudCommandService</code> 全部 16 项指令完全对齐，执行结果会自动回传至执行记录。
          </p>
        </div>
      </div>

      {rebootBlockedSingle ? (
        <div className="inline-alert inline-alert--error" role="alert">
          <TriangleAlert size={16} aria-hidden="true" />
          <div>
            <strong>所选设备未授予 Device Owner 权限</strong>：远程重启 (<code>reboot</code>) 仅支持 Device Owner 设备，已禁用提交。
          </div>
        </div>
      ) : cmdType === 'reboot' && nonDoTargets.length > 0 && matchedTargets.length > 0 ? (
        <div className="inline-alert inline-alert--warn" role="status">
          <TriangleAlert size={16} aria-hidden="true" />
          <div>
            当前目标中有 {nonDoTargets.length} 台设备不是 Device Owner，执行 <code>reboot</code> 将返回权限不足。
          </div>
        </div>
      ) : null}

      <form onSubmit={handleSubmit} className="stack-form">
        <div className="form-grid">
          <div className="field">
            <label htmlFor="cmd-target">目标设备或分组</label>
            <span id="cmd-target-hint" className="field__hint">
              支持全集群、按设备分组或单台设备下发（共 {matchedTargets.length} 台命中）
            </span>
            <select
              id="cmd-target"
              value={targetDevice}
              onChange={(e) => setTargetDevice(e.target.value)}
              aria-describedby="cmd-target-hint"
              aria-invalid="false"
            >
              <option value="all">全部活跃设备 ({activeDevices.length} 台)</option>
              {groups.length > 0 ? (
                <optgroup label="按设备分组下发">
                  {groups.map((g) => (
                    <option key={g.id} value={`group:${g.id}`}>
                      分组：{g.name} ({g.device_count} 台)
                    </option>
                  ))}
                </optgroup>
              ) : null}
              {activeDevices.length > 0 ? (
                <optgroup label="单台设备">
                  {activeDevices.map((d) => (
                    <option key={d.device_id} value={d.device_id}>
                      {getDeviceDisplayName(d)} ({d.online ? '在线' : '离线'}
                      {isDeviceOwnerCapable(d) ? ' · DO' : ''})
                    </option>
                  ))}
                </optgroup>
              ) : null}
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
            <label htmlFor="cmd-pkg">启动应用包名 (package_name)</label>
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
            <div className="quick-chips">
              <button type="button" className="chip-btn" onClick={() => setPkgName('com.example.kioskapp')}>
                com.example.kioskapp
              </button>
              <button type="button" className="chip-btn" onClick={() => setPkgName('com.freekiosk')}>
                com.freekiosk
              </button>
            </div>
          </div>
        ) : null}

        {selectedMeta?.paramKind === 'add_wifi_network' ? (
          <div className="form-grid">
            <div className="field">
              <label htmlFor="cmd-wifi-ssid">Wi-Fi 名称 (SSID)</label>
              <span id="cmd-wifi-ssid-hint" className="field__hint">
                平板已保存同名网络时会安全拒绝覆盖，避免远程断网
              </span>
              <input
                id="cmd-wifi-ssid"
                type="text"
                required
                value={wifiSsid}
                onChange={(e) => setWifiSsid(e.target.value)}
                placeholder="例如 Lab-WiFi-5G"
                aria-describedby="cmd-wifi-ssid-hint"
                data-error="cmd-wifi-ssid-error"
                aria-invalid="false"
              />
              <div id="cmd-wifi-ssid-error" className="error-msg">
                <span role="img" aria-label="错误">!</span> 请输入要预置的 Wi-Fi SSID 名称。
              </div>
            </div>

            <div className="field">
              <label htmlFor="cmd-wifi-password">Wi-Fi 密码（开放网络留空）</label>
              <span id="cmd-wifi-password-hint" className="field__hint">
                执行历史记录中将自动脱敏，不回显明文密码
              </span>
              <div className="input-with-action">
                <input
                  id="cmd-wifi-password"
                  type={showWifiPwd ? 'text' : 'password'}
                  value={wifiPassword}
                  onChange={(e) => setWifiPassword(e.target.value)}
                  autoComplete="new-password"
                  placeholder="WPA2 / WPA3 密码"
                  aria-describedby="cmd-wifi-password-hint"
                  aria-invalid="false"
                />
                <button
                  type="button"
                  className="icon-btn icon-btn--inset"
                  onClick={() => setShowWifiPwd((v) => !v)}
                  aria-label={showWifiPwd ? '隐藏 Wi-Fi 密码' : '显示 Wi-Fi 密码'}
                >
                  {showWifiPwd ? <EyeOff size={16} aria-hidden="true" /> : <Eye size={16} aria-hidden="true" />}
                </button>
              </div>
            </div>
          </div>
        ) : null}

        {selectedMeta?.paramKind === 'play_sound' ? (
          <div className="field">
            <label htmlFor="cmd-sound-url">音频文件地址 (URL)</label>
            <span id="cmd-sound-url-hint" className="field__hint">
              支持 http:// 或 https:// 可直接访问的音频资源（MP3 / WAV / OGG）
            </span>
            <input
              id="cmd-sound-url"
              type="url"
              required
              pattern="^https?://.+"
              value={soundUrl}
              onChange={(e) => setSoundUrl(e.target.value)}
              placeholder="https://assets.example.com/chime.mp3"
              aria-describedby="cmd-sound-url-hint"
              data-error="cmd-sound-url-error"
              aria-invalid="false"
            />
            <div id="cmd-sound-url-error" className="error-msg">
              <span role="img" aria-label="错误">!</span> 请输入以 http:// 或 https:// 开头的音频 URL。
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
            disabled={submitting || matchedTargets.length === 0 || rebootBlockedSingle}
          >
            <Send size={15} aria-hidden="true" />
            {submitting ? '正在下发...' : '发送远程指令'}
          </button>
        </div>
      </form>
    </section>
  );
}
