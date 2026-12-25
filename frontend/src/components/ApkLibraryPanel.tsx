import { useRef, useState, type ChangeEvent, type DragEvent } from 'react';
import { Copy, Package, Rocket, Trash2, UploadCloud } from 'lucide-react';
import { formatBytes, formatClock } from '../api/client';
import type { APKInfo } from '../types/cloud';

interface ApkLibraryPanelProps {
  apks: APKInfo[];
  uploading: boolean;
  onUpload: (file: File) => Promise<void>;
  onDelete: (filename: string) => Promise<void>;
  onUseForOta: (filename: string) => void;
  onCopy: (text: string, label: string) => void;
}

export function ApkLibraryPanel({
  apks,
  uploading,
  onUpload,
  onDelete,
  onUseForOta,
  onCopy,
}: ApkLibraryPanelProps) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [dragging, setDragging] = useState(false);

  const handleFiles = async (files: FileList | null) => {
    const file = files?.[0];
    if (!file) return;
    await onUpload(file);
    if (inputRef.current) inputRef.current.value = '';
  };

  const onFileChange = (e: ChangeEvent<HTMLInputElement>) => {
    void handleFiles(e.target.files);
  };

  const onDrop = (e: DragEvent<HTMLDivElement>) => {
    e.preventDefault();
    setDragging(false);
    void handleFiles(e.dataTransfer.files);
  };

  return (
    <div className="section-stack">
      <section className="panel-card" aria-labelledby="apk-upload-heading">
        <div className="panel-card__head">
          <div>
            <h2 id="apk-upload-heading">上传已签名的 APK 安装包</h2>
            <p>
              后端会自动校验 ZIP 文件头与 50 KB 最小体积，并计算 SHA-256 摘要，直接存储于本地磁盘。
            </p>
          </div>
        </div>

        <div
          className={`dropzone${dragging ? ' is-dragging' : ''}`}
          onDragOver={(e) => {
            e.preventDefault();
            setDragging(true);
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={onDrop}
        >
          <UploadCloud size={28} className="dropzone__icon" aria-hidden="true" />
          <div className="dropzone__title">
            {uploading ? '正在上传并校验 APK...' : '拖拽 .apk 文件到此处，或点击选择文件'}
          </div>
          <p className="dropzone__hint">
            文件名仅支持字母、数字、点、横线和下划线（最大 250 MB），同签名 Release 包支持无感覆盖升级。
          </p>
          <input
            ref={inputRef}
            type="file"
            accept=".apk,application/vnd.android.package-archive"
            className="visually-hidden"
            onChange={onFileChange}
            disabled={uploading}
          />
          <button
            type="button"
            className="btn btn--primary"
            disabled={uploading}
            onClick={() => inputRef.current?.click()}
          >
            选择 APK 文件上传
          </button>
        </div>
      </section>

      <section className="panel-card" aria-labelledby="apk-list-heading">
        <div className="panel-card__head">
          <div>
            <h2 id="apk-list-heading">本地安装包库 ({apks.length})</h2>
            <p>可通过已鉴权的 <code>/api/v1/apks/&lt;filename&gt;</code> 端点向已注册设备分发。</p>
          </div>
        </div>

        {apks.length === 0 ? (
          <div className="empty-state empty-state--compact">
            <Package size={22} aria-hidden="true" />
            <p>当前尚未上传任何 APK 文件。</p>
          </div>
        ) : (
          <div
            tabIndex={0}
            role="region"
            aria-labelledby="apk-table-caption"
            className="table-wrapper"
          >
            <table className="data-table data-table--apks">
              <caption id="apk-table-caption" className="visually-hidden">
                本地已存储的 APK 安装包列表
              </caption>
              <thead>
                <tr>
                  <th scope="col">文件名</th>
                  <th scope="col">大小</th>
                  <th scope="col">SHA-256 指纹</th>
                  <th scope="col">更新时间</th>
                  <th scope="col">操作</th>
                </tr>
              </thead>
              <tbody>
                {apks.map((apk) => (
                  <tr key={apk.filename}>
                    <th scope="row">
                      <code className="mono-strong">{apk.filename}</code>
                    </th>
                    <td className="tabular">{formatBytes(apk.size_bytes)}</td>
                    <td>
                      <button
                        type="button"
                        className="hash-btn"
                        onClick={() => onCopy(apk.sha256, 'SHA-256 指纹')}
                        title="点击复制完整 SHA-256"
                      >
                        <code>{apk.sha256.slice(0, 16)}…</code>
                        <Copy size={13} aria-hidden="true" />
                      </button>
                    </td>
                    <td className="tabular cell-sub">{formatClock(apk.updated_at)}</td>
                    <td>
                      <div className="row-actions">
                        <button
                          type="button"
                          className="btn btn--secondary btn--sm"
                          onClick={() => onUseForOta(apk.filename)}
                        >
                          <Rocket size={14} aria-hidden="true" />
                          用于 OTA 推送
                        </button>
                        <button
                          type="button"
                          className="btn btn--ghost btn--sm btn--danger-text"
                          onClick={() => onDelete(apk.filename)}
                          aria-label={`删除 ${apk.filename}`}
                        >
                          <Trash2 size={14} aria-hidden="true" />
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
    </div>
  );
}
