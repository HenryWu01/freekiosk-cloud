import { useEffect, useState, type FormEvent } from 'react';
import QRCode from 'qrcode';
import { Copy, Download, QrCode, ShieldCheck, TriangleAlert } from 'lucide-react';
import type { APKInfo, EnrollmentToken, ProvisioningQRResponse } from '../types/cloud';
import { formatBytes } from '../api/client';

interface ProvisioningQrCardProps {
  apks: APKInfo[];
  tokens: EnrollmentToken[];
  busy: boolean;
  onGenerate: (payload: {
    apk_filename?: string;
    apk_url?: string;
    signature_checksum?: string;
    package_checksum?: string;
    token?: string;
    auto_create_token?: boolean;
    token_reusable?: boolean;
    token_ttl_hours?: number;
    token_note?: string;
    wifi_ssid?: string;
    wifi_password?: string;
    wifi_security_type?: string;
    wifi_hidden?: boolean;
    skip_encryption?: boolean;
    leave_system_apps?: boolean;
    locale?: string;
    time_zone?: string;
  }) => Promise<ProvisioningQRResponse | null>;
  onCopy: (text: string, label: string) => void;
  onGoToApks: () => void;
}

export function ProvisioningQrCard({
  apks,
  tokens,
  busy,
  onGenerate,
  onCopy,
  onGoToApks,
}: ProvisioningQrCardProps) {
  const [apkMode, setApkMode] = useState<'stored' | 'external'>(
    apks.length > 0 ? 'stored' : 'external',
  );
  const [apkFilename, setApkFilename] = useState(apks[0]?.filename || '');
  const [apkUrl, setApkUrl] = useState('');
  const [checksum, setChecksum] = useState('');
  const [checksumMode, setChecksumMode] = useState<'signature' | 'package'>('signature');

  const [tokenMode, setTokenMode] = useState<'auto' | 'existing'>('auto');
  const [existingToken, setExistingToken] = useState(tokens[0]?.token || '');
  const [tokenReusable, setTokenReusable] = useState(true);
  const [tokenTtlHours, setTokenTtlHours] = useState('24');

  const [wifiSsid, setWifiSsid] = useState('');
  const [wifiPassword, setWifiPassword] = useState('');
  const [wifiSec, setWifiSec] = useState('WPA');
  const [skipEncryption, setSkipEncryption] = useState(true);
  const [leaveSystemApps, setLeaveSystemApps] = useState(true);

  const [result, setResult] = useState<ProvisioningQRResponse | null>(null);
  const [qrDataUrl, setQrDataUrl] = useState<string>('');

  useEffect(() => {
    if (!apkFilename && apks.length > 0) {
      setApkFilename(apks[0].filename);
    }
  }, [apks, apkFilename]);

  useEffect(() => {
    if (!existingToken && tokens.length > 0) {
      setExistingToken(tokens[0].token);
    }
  }, [tokens, existingToken]);

  useEffect(() => {
    if (!result?.qr_json) {
      setQrDataUrl('');
      return;
    }
    let cancelled = false;
    void QRCode.toDataURL(result.qr_json, {
      width: 520,
      margin: 2,
      errorCorrectionLevel: 'M',
      color: {
        dark: '#0F2342',
        light: '#FFFFFF',
      },
    }).then((url) => {
      if (!cancelled) setQrDataUrl(url);
    });
    return () => {
      cancelled = true;
    };
  }, [result]);

  const handleSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!e.currentTarget.checkValidity()) {
      e.currentTarget.reportValidity();
      return;
    }
    const res = await onGenerate({
      apk_filename: apkMode === 'stored' ? apkFilename : undefined,
      apk_url: apkMode === 'external' ? apkUrl.trim() : undefined,
      signature_checksum:
        apkMode === 'external' && checksumMode === 'signature' ? checksum.trim() : undefined,
      package_checksum:
        apkMode === 'external' && checksumMode === 'package' ? checksum.trim() : undefined,
      auto_create_token: tokenMode === 'auto',
      token: tokenMode === 'existing' ? existingToken : undefined,
      token_reusable: tokenReusable,
      token_ttl_hours: Number(tokenTtlHours) || 24,
      token_note: 'Zero-Touch Provisioning QR',
      wifi_ssid: wifiSsid.trim() || undefined,
      wifi_password: wifiPassword || undefined,
      wifi_security_type: wifiSsid.trim() ? wifiSec : undefined,
      skip_encryption: skipEncryption,
      leave_system_apps: leaveSystemApps,
    });
    if (res) {
      setResult(res);
    }
  };

  const handleDownloadPng = () => {
    if (!qrDataUrl) return;
    const a = document.createElement('a');
    a.href = qrDataUrl;
    a.download = `freekiosk-provisioning-qr-${new Date().toISOString().slice(0, 10)}.png`;
    document.body.appendChild(a);
    a.click();
    a.remove();
  };

  return (
    <section className="panel-card" aria-labelledby="qr-heading">
      <div className="panel-card__head">
        <div>
          <h2 id="qr-heading">零接触 Device Owner Provisioning QR 码生成器</h2>
          <p>
            全新或恢复出厂的 Android 平板在开机向导欢迎页连续点击空白处 6 次打开扫码器，扫描此二维码即可自动连 Wi-Fi、下载安装 FreeKiosk、设为 Device Owner 并携带 <code>enroll_token</code> 自动入云。
          </p>
        </div>
      </div>

      <div className="qr-grid">
        <form onSubmit={handleSubmit} className="stack-form">
          <div className="field">
            <span className="field__label-text">1. FreeKiosk 安装包来源</span>
            <span className="field__hint">
              选择本地 APK 时，后端会自动计算 URL-safe Base64 SHA-256 校验和并签发限时免鉴权下载链接
            </span>
            <div className="segmented-control" role="group" aria-label="QR APK 来源">
              <button
                type="button"
                className={apkMode === 'stored' ? 'segmented-control__item is-active' : 'segmented-control__item'}
                onClick={() => setApkMode('stored')}
              >
                本地 APK 库 ({apks.length})
              </button>
              <button
                type="button"
                className={apkMode === 'external' ? 'segmented-control__item is-active' : 'segmented-control__item'}
                onClick={() => setApkMode('external')}
              >
                外部 HTTPS APK 链接
              </button>
            </div>
          </div>

          {apkMode === 'stored' ? (
            apks.length === 0 ? (
              <div className="inline-callout">
                <span>尚未上传 FreeKiosk Release APK。</span>
                <button type="button" className="btn btn--secondary btn--sm" onClick={onGoToApks}>
                  前往上传 APK
                </button>
              </div>
            ) : (
              <div className="field">
                <label htmlFor="qr-apk-select">选择 FreeKiosk 安装包</label>
                <select
                  id="qr-apk-select"
                  required
                  value={apkFilename}
                  onChange={(e) => setApkFilename(e.target.value)}
                >
                  {apks.map((a) => (
                    <option key={a.filename} value={a.filename}>
                      {a.filename} ({formatBytes(a.size_bytes)})
                    </option>
                  ))}
                </select>
              </div>
            )
          ) : (
            <div className="stack-form">
              <div className="field">
                <label htmlFor="qr-apk-url">外部 APK 下载地址</label>
                <span id="qr-apk-url-hint" className="field__hint">
                  例如 GitHub Release 或内网 HTTPS 仓库的 FreeKiosk APK 地址
                </span>
                <input
                  id="qr-apk-url"
                  type="url"
                  required
                  value={apkUrl}
                  onChange={(e) => setApkUrl(e.target.value)}
                  placeholder="https://github.com/.../app-release.apk"
                  aria-describedby="qr-apk-url-hint"
                  data-error="qr-apk-url-error"
                  aria-invalid="false"
                />
                <div id="qr-apk-url-error" className="error-msg">
                  <span role="img" aria-label="错误">!</span> 请输入有效的 APK 下载 URL。
                </div>
              </div>

              <div className="form-grid">
                <div className="field">
                  <label htmlFor="qr-cs-type">校验和类型</label>
                  <select
                    id="qr-cs-type"
                    value={checksumMode}
                    onChange={(e) => setChecksumMode(e.target.value as 'signature' | 'package')}
                  >
                    <option value="signature">签名证书校验和 (SIGNATURE_CHECKSUM)</option>
                    <option value="package">APK 文件校验和 (PACKAGE_CHECKSUM)</option>
                  </select>
                </div>
                <div className="field">
                  <label htmlFor="qr-cs-val">URL-Safe Base64 SHA-256 值</label>
                  <input
                    id="qr-cs-val"
                    type="text"
                    required
                    value={checksum}
                    onChange={(e) => setChecksum(e.target.value)}
                    placeholder="无填充 URL-safe Base64 SHA-256"
                    data-error="qr-cs-error"
                    aria-invalid="false"
                  />
                  <div id="qr-cs-error" className="error-msg">
                    <span role="img" aria-label="错误">!</span> 外部 APK 必须提供校验和。
                  </div>
                </div>
              </div>
            </div>
          )}

          <div className="form-grid">
            <div className="field">
              <label htmlFor="qr-token-mode">2. 云端注册令牌</label>
              <select
                id="qr-token-mode"
                value={tokenMode}
                onChange={(e) => setTokenMode(e.target.value as 'auto' | 'existing')}
              >
                <option value="auto">自动签发新令牌</option>
                <option value="existing" disabled={tokens.length === 0}>
                  使用已有令牌 ({tokens.length})
                </option>
              </select>
            </div>

            {tokenMode === 'auto' ? (
              <div className="field">
                <label htmlFor="qr-ttl">二维码与令牌有效期（小时）</label>
                <input
                  id="qr-ttl"
                  type="number"
                  min={1}
                  max={720}
                  value={tokenTtlHours}
                  onChange={(e) => setTokenTtlHours(e.target.value)}
                />
              </div>
            ) : (
              <div className="field">
                <label htmlFor="qr-existing-tok">选择已有令牌</label>
                <select
                  id="qr-existing-tok"
                  value={existingToken}
                  onChange={(e) => setExistingToken(e.target.value)}
                >
                  {tokens.map((t) => (
                    <option key={t.token} value={t.token}>
                      {t.token.slice(0, 12)}… {t.note ? `(${t.note})` : ''}
                    </option>
                  ))}
                </select>
              </div>
            )}
          </div>

          <div className="form-grid">
            <div className="field">
              <label htmlFor="qr-wifi-ssid">3. 预配 Wi-Fi SSID（可选）</label>
              <span id="qr-wifi-hint" className="field__hint">
                填写后开机向导将自动连接该 Wi-Fi 再下载 APK
              </span>
              <input
                id="qr-wifi-ssid"
                type="text"
                value={wifiSsid}
                onChange={(e) => setWifiSsid(e.target.value)}
                placeholder="例如 Lab-WiFi-5G"
                aria-describedby="qr-wifi-hint"
              />
            </div>

            <div className="field">
              <label htmlFor="qr-wifi-pwd">Wi-Fi 密码与加密方式</label>
              <div className="inline-pair">
                <input
                  id="qr-wifi-pwd"
                  type="password"
                  value={wifiPassword}
                  onChange={(e) => setWifiPassword(e.target.value)}
                  disabled={!wifiSsid.trim()}
                  placeholder="Wi-Fi 密码"
                  autoComplete="new-password"
                />
                <select
                  aria-label="Wi-Fi 加密类型"
                  value={wifiSec}
                  disabled={!wifiSsid.trim()}
                  onChange={(e) => setWifiSec(e.target.value)}
                >
                  <option value="WPA">WPA/WPA2</option>
                  <option value="WEP">WEP</option>
                  <option value="NONE">开放</option>
                </select>
              </div>
            </div>
          </div>

          <div className="checkbox-grid">
            <label className="checkbox-row">
              <input
                type="checkbox"
                checked={tokenReusable}
                disabled={tokenMode !== 'auto'}
                onChange={(e) => setTokenReusable(e.target.checked)}
              />
              <span>令牌支持多台批量扫码复用</span>
            </label>
            <label className="checkbox-row">
              <input
                type="checkbox"
                checked={leaveSystemApps}
                onChange={(e) => setLeaveSystemApps(e.target.checked)}
              />
              <span>保留系统预装应用 (LEAVE_ALL_SYSTEM_APPS)</span>
            </label>
            <label className="checkbox-row">
              <input
                type="checkbox"
                checked={skipEncryption}
                onChange={(e) => setSkipEncryption(e.target.checked)}
              />
              <span>跳过初始化加密步骤 (SKIP_ENCRYPTION)</span>
            </label>
          </div>

          <div className="form-actions">
            <button
              type="submit"
              className="btn btn--primary"
              disabled={busy || (apkMode === 'stored' && !apkFilename)}
            >
              <QrCode size={16} aria-hidden="true" />
              {busy ? '正在生成二维码...' : '生成零接触 Provisioning QR'}
            </button>
          </div>
        </form>

        <div className="qr-preview-box">
          {qrDataUrl && result ? (
            <>
              <div className="qr-image-frame">
                <img src={qrDataUrl} alt="Android Device Owner Provisioning QR 码" />
              </div>

              <div className="qr-meta">
                {result.https_ready ? (
                  <span className="status-badge status-badge--online">
                    <ShieldCheck size={13} aria-hidden="true" />
                    HTTPS 就绪
                  </span>
                ) : (
                  <span className="status-badge status-badge--warn">
                    <TriangleAlert size={13} aria-hidden="true" />
                    当前为 HTTP（实机向导建议 HTTPS）
                  </span>
                )}
                <span className="cell-sub">
                  校验方式：{result.checksum_type === 'package' ? 'PACKAGE_CHECKSUM' : 'SIGNATURE_CHECKSUM'}
                </span>
              </div>

              {result.warnings.length > 0 ? (
                <div className="inline-alert inline-alert--warn">
                  <div>
                    {result.warnings.map((w, i) => (
                      <div key={i}>{w}</div>
                    ))}
                  </div>
                </div>
              ) : null}

              <div className="row-actions">
                <button type="button" className="btn btn--primary btn--sm" onClick={handleDownloadPng}>
                  <Download size={14} aria-hidden="true" />
                  下载 PNG 二维码
                </button>
                <button
                  type="button"
                  className="btn btn--secondary btn--sm"
                  onClick={() => onCopy(result.qr_json, 'Provisioning QR JSON')}
                >
                  <Copy size={14} aria-hidden="true" />
                  复制 JSON 载荷
                </button>
              </div>
            </>
          ) : (
            <div className="empty-state empty-state--compact">
              <QrCode size={36} className="dropzone__icon" aria-hidden="true" />
              <p>配置左侧 APK 与 Wi-Fi 后点击生成，即可获得可供 Android 开机向导扫描的高清二维码。</p>
            </div>
          )}
        </div>
      </div>
    </section>
  );
}
