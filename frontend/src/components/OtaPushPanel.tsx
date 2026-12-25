import { useEffect, useState, type FormEvent } from 'react';
import { Rocket, ShieldCheck, TriangleAlert } from 'lucide-react';
import {
  getDeviceDisplayName,
  isDeviceOwnerCapable,
  type APKInfo,
  type DeviceSummary,
  type GroupSummary,
} from '../types/cloud';
import { formatBytes } from '../api/client';

interface OtaPushPanelProps {
  devices: DeviceSummary[];
  groups: GroupSummary[];
  apks: APKInfo[];
  publicBaseUrl: string;
  httpsReady: boolean;
  preselectedApk: string;
  preselectedTarget: string;
  submitting: boolean;
  onSubmit: (payload: {
    device_id: string;
    package_name: string;
    version_name?: string;
    apk_filename?: string;
    download_url?: string;
  }) => Promise<void>;
  onGoToApks: () => void;
}

export function OtaPushPanel({
  devices,
  groups,
  apks,
  publicBaseUrl,
  httpsReady,
  preselectedApk,
  preselectedTarget,
  submitting,
  onSubmit,
  onGoToApks,
}: OtaPushPanelProps) {
  const activeDevices = devices.filter((d) => !d.unenrolled_at);
  const [targetDevice, setTargetDevice] = useState(preselectedTarget || 'all');
  const [packageName, setPackageName] = useState('com.freekiosk');
  const [versionName, setVersionName] = useState('');
  const [sourceMode, setSourceMode] = useState<'stored' | 'url'>('stored');
  const [apkFilename, setApkFilename] = useState(apks[0]?.filename ?? '');
  const [downloadUrl, setDownloadUrl] = useState('');

  useEffect(() => {
    if (preselectedTarget) {
      setTargetDevice(preselectedTarget);
    }
  }, [preselectedTarget]);

  useEffect(() => {
    if (preselectedApk) {
      setSourceMode('stored');
      setApkFilename(preselectedApk);
    } else if (!apkFilename && apks.length > 0) {
      setApkFilename(apks[0].filename);
    }
  }, [preselectedApk, apks, apkFilename]);

  // Capability-aware check: silent OTA requires Device Owner
  const matchedTargets =
    targetDevice === 'all'
      ? activeDevices
      : targetDevice.startsWith('group:')
        ? activeDevices.filter((d) => d.group_id === targetDevice.slice(6))
        : activeDevices.filter((d) => d.device_id === targetDevice);

  const nonDoTargets = matchedTargets.filter((d) => !isDeviceOwnerCapable(d));
  const blockedSingleNonDo =
    !targetDevice.startsWith('group:') &&
    targetDevice !== 'all' &&
    matchedTargets.length === 1 &&
    nonDoTargets.length === 1;

  const previewUrl =
    sourceMode === 'url'
      ? downloadUrl.trim()
      : apkFilename
        ? `${publicBaseUrl}/api/v1/apks/${encodeURIComponent(apkFilename)}`
        : '';

  const previewIsHttps = previewUrl.toLowerCase().startsWith('https://');

  const handleSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!e.currentTarget.checkValidity()) {
      e.currentTarget.reportValidity();
      return;
    }
    await onSubmit({
      device_id: targetDevice,
      package_name: packageName.trim(),
      version_name: versionName.trim() || undefined,
      apk_filename: sourceMode === 'stored' ? apkFilename : undefined,
      download_url: sourceMode === 'url' ? downloadUrl.trim() : undefined,
    });
  };

  return (
    <section className="panel-card" aria-labelledby="ota-heading">
      <div className="panel-card__head">
        <div>
          <h2 id="ota-heading">静默 OTA 安装包推送</h2>
          <p>
            通过 Device Owner 静默安装 FreeKiosk 新版本或受管第三方应用，支持全集群、按设备分组或单台设备推送。
          </p>
        </div>
      </div>

      {!httpsReady && sourceMode === 'stored' ? (
        <div className="inline-alert inline-alert--warn" role="status">
          <TriangleAlert size={16} aria-hidden="true" />
          <div>
            <strong>当前服务公网地址为 HTTP</strong>：FreeKiosk 客户端的{' '}
            <code>ManagedAppInstaller</code> 强制校验 <code>https://</code>{' '}
            下载地址。请前置 Caddy / Nginx / Cloudflare Tunnel 并设置环境变量{' '}
            <code>PUBLIC_BASE_URL=https://...</code>，或改用外部 HTTPS 链接。
          </div>
        </div>
      ) : null}

      {blockedSingleNonDo ? (
        <div className="inline-alert inline-alert--error" role="alert">
          <TriangleAlert size={16} aria-hidden="true" />
          <div>
            <strong>所选设备未授予 Device Owner 权限</strong>：Android 仅允许 Device Owner 执行无感静默安装，已禁用此设备的 OTA 推送。请先通过零接触二维码或 <code>adb shell dpm set-device-owner com.freekiosk/.DeviceAdminReceiver</code> 授权。
          </div>
        </div>
      ) : nonDoTargets.length > 0 && matchedTargets.length > 0 ? (
        <div className="inline-alert inline-alert--warn" role="status">
          <TriangleAlert size={16} aria-hidden="true" />
          <div>
            当前目标共 {matchedTargets.length} 台设备，其中 <strong>{nonDoTargets.length} 台</strong> 非 Device Owner（仅 {matchedTargets.length - nonDoTargets.length} 台支持静默安装，其余设备收到后将回报权限不足）。
          </div>
        </div>
      ) : null}

      <form onSubmit={handleSubmit} className="stack-form">
        <div className="form-grid">
          <div className="field">
            <label htmlFor="ota-target">目标设备或分组</label>
            <span id="ota-target-hint" className="field__hint">
              已按实时 capabilities 标识各设备的 Device Owner 静默安装能力
            </span>
            <select
              id="ota-target"
              value={targetDevice}
              onChange={(e) => setTargetDevice(e.target.value)}
              aria-describedby="ota-target-hint"
              aria-invalid="false"
            >
              <option value="all">全部活跃设备 ({activeDevices.length} 台)</option>
              {groups.length > 0 ? (
                <optgroup label="按设备分组推送">
                  {groups.map((g) => (
                    <option key={g.id} value={`group:${g.id}`}>
                      分组：{g.name} ({g.device_count} 台)
                    </option>
                  ))}
                </optgroup>
              ) : null}
              {activeDevices.length > 0 ? (
                <optgroup label="单台设备">
                  {activeDevices.map((d) => {
                    const isDo = isDeviceOwnerCapable(d);
                    return (
                      <option key={d.device_id} value={d.device_id}>
                        {getDeviceDisplayName(d)} ({d.online ? '在线' : '离线'} ·{' '}
                        {isDo ? 'Device Owner' : '无静默权限'})
                      </option>
                    );
                  })}
                </optgroup>
              ) : null}
            </select>
          </div>

          <div className="field">
            <label htmlFor="ota-package">目标 Android 包名</label>
            <span id="ota-package-hint" className="field__hint">
              安装前客户端会校验 APK 内声明的 packageName 与此处完全一致
            </span>
            <input
              id="ota-package"
              type="text"
              required
              pattern="^[a-zA-Z][a-zA-Z0-9_]*(\.[a-zA-Z0-9_]+)+$"
              value={packageName}
              onChange={(e) => setPackageName(e.target.value)}
              placeholder="com.freekiosk"
              aria-describedby="ota-package-hint"
              data-error="ota-package-error"
              aria-invalid="false"
            />
            <div id="ota-package-error" className="error-msg">
              <span role="img" aria-label="错误">!</span> 请输入合法的 Android 包名，例如 com.freekiosk。
            </div>
            <div className="quick-chips">
              <button
                type="button"
                className="chip-btn"
                onClick={() => setPackageName('com.freekiosk')}
              >
                com.freekiosk
              </button>
            </div>
          </div>
        </div>

        <div className="form-grid">
          <div className="field">
            <label htmlFor="ota-version">版本标签（可选）</label>
            <span id="ota-version-hint" className="field__hint">
              用于后台执行记录展示，例如 2.2.1-beta.3
            </span>
            <input
              id="ota-version"
              type="text"
              value={versionName}
              onChange={(e) => setVersionName(e.target.value)}
              placeholder="例如 2.2.2"
              aria-describedby="ota-version-hint"
              aria-invalid="false"
            />
          </div>

          <div className="field">
            <span className="field__label-text">APK 来源方式</span>
            <span className="field__hint">选择本机已上传的安装包，或直接指定 HTTPS 下载地址</span>
            <div className="segmented-control" role="group" aria-label="APK 来源方式">
              <button
                type="button"
                className={sourceMode === 'stored' ? 'segmented-control__item is-active' : 'segmented-control__item'}
                onClick={() => setSourceMode('stored')}
              >
                本地安装包库 ({apks.length})
              </button>
              <button
                type="button"
                className={sourceMode === 'url' ? 'segmented-control__item is-active' : 'segmented-control__item'}
                onClick={() => setSourceMode('url')}
              >
                外部 HTTPS 链接
              </button>
            </div>
          </div>
        </div>

        {sourceMode === 'stored' ? (
          <div className="field">
            <label htmlFor="ota-apk-select">选择已上传的 APK 文件</label>
            <span id="ota-apk-select-hint" className="field__hint">
              设备下载时会自动携带 Bearer API Key 鉴权
            </span>
            {apks.length === 0 ? (
              <div className="inline-callout">
                <span>安装包库为空，请先上传已签名的 Release APK。</span>
                <button
                  type="button"
                  className="btn btn--secondary btn--sm"
                  onClick={onGoToApks}
                >
                  前往上传 APK
                </button>
              </div>
            ) : (
              <>
                <select
                  id="ota-apk-select"
                  required
                  value={apkFilename}
                  onChange={(e) => setApkFilename(e.target.value)}
                  aria-describedby="ota-apk-select-hint"
                  data-error="ota-apk-select-error"
                  aria-invalid="false"
                >
                  {apks.map((apk) => (
                    <option key={apk.filename} value={apk.filename}>
                      {apk.filename} ({formatBytes(apk.size_bytes)})
                    </option>
                  ))}
                </select>
                <div id="ota-apk-select-error" className="error-msg">
                  <span role="img" aria-label="错误">!</span> 请选择一个有效的 APK 文件。
                </div>
              </>
            )}
          </div>
        ) : (
          <div className="field">
            <label htmlFor="ota-download-url">HTTPS 下载地址</label>
            <span id="ota-download-url-hint" className="field__hint">
              必须以 https:// 开头，例如内网对象存储或签名发布服务器链接
            </span>
            <input
              id="ota-download-url"
              type="url"
              required
              pattern="^https://.+"
              value={downloadUrl}
              onChange={(e) => setDownloadUrl(e.target.value)}
              placeholder="https://releases.example.com/freekiosk-2.2.2.apk"
              aria-describedby="ota-download-url-hint"
              data-error="ota-download-url-error"
              aria-invalid="false"
            />
            <div id="ota-download-url-error" className="error-msg">
              <span role="img" aria-label="错误">!</span> 必须输入以 https:// 开头的有效下载地址。
            </div>
          </div>
        )}

        {previewUrl ? (
          <div className="preview-strip">
            <span className="preview-strip__label">下发下载地址预览</span>
            <code className="preview-strip__code">{previewUrl}</code>
            {previewIsHttps ? (
              <span className="status-badge status-badge--online">
                <ShieldCheck size={13} aria-hidden="true" />
                HTTPS 合规
              </span>
            ) : (
              <span className="status-badge status-badge--warn">需 HTTPS 代理</span>
            )}
          </div>
        ) : null}

        <div className="form-actions">
          <button
            type="submit"
            className="btn btn--primary"
            disabled={
              submitting ||
              matchedTargets.length === 0 ||
              blockedSingleNonDo ||
              (sourceMode === 'stored' && !apkFilename)
            }
          >
            <Rocket size={16} aria-hidden="true" />
            {submitting ? '正在入队推送...' : '推送静默更新'}
          </button>
          <span className="form-actions__note">
            设备将在下次心跳（默认 30 秒内）拉取并执行静默安装。
          </span>
        </div>
      </form>
    </section>
  );
}
