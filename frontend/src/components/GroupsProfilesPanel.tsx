import { useState, type FormEvent } from 'react';
import {
  CopyPlus,
  Edit3,
  FolderKanban,
  Plus,
  Rocket,
  ShieldCheck,
  Sliders,
  Terminal,
  Trash2,
} from 'lucide-react';
import {
  getDeviceDisplayName,
  type DeviceSummary,
  type GroupSummary,
  type GroupSyncMode,
  type ProfileSummary,
  type SensitiveConfig,
} from '../types/cloud';

interface GroupsProfilesPanelProps {
  devices: DeviceSummary[];
  groups: GroupSummary[];
  profiles: ProfileSummary[];
  busy: boolean;
  onCreateGroup: (payload: {
    name: string;
    description?: string;
    profile_id?: string | null;
    sync_mode: GroupSyncMode;
  }) => Promise<void>;
  onUpdateGroup: (
    groupId: string,
    payload: {
      name?: string;
      description?: string;
      profile_id?: string;
      sync_mode?: GroupSyncMode;
    },
  ) => Promise<void>;
  onDeleteGroup: (group: GroupSummary) => void;
  onCreateProfile: (payload: {
    name: string;
    description?: string;
    config: Record<string, unknown>;
    sensitive_config?: SensitiveConfig;
  }) => Promise<void>;
  onUpdateProfile: (
    profileId: string,
    payload: {
      name?: string;
      description?: string;
      config?: Record<string, unknown>;
      sensitive_config?: SensitiveConfig;
    },
  ) => Promise<void>;
  onDeleteProfile: (profile: ProfileSummary) => void;
  onSaveDeviceAsProfile: (
    deviceId: string,
    payload: {
      name: string;
      description?: string;
      include_sensitive_config: boolean;
      bind_to_device: boolean;
    },
  ) => Promise<void>;
  onTargetGroupOta: (groupId: string) => void;
  onTargetGroupCommand: (groupId: string) => void;
}

interface VisualProfileState {
  displayMode: 'webview' | 'external_app' | 'media_player';
  url: string;
  autoReload: boolean;
  externalPackage: string;
  externalMode: 'single' | 'multi';
  multiBgColor: string;
  multiTitle: string;
  multiShowTitle: boolean;
  multiShowLogo: boolean;
  defaultBrightness: number; // 0..100 UI -> 0..1 config
  keepScreenOn: boolean;
  screenOrientation: string;
  statusBarEnabled: boolean;
  kioskEnabled: boolean;
  defaultLauncher: boolean;
  autoRelaunchApp: boolean;
  allowPowerButton: boolean;
  allowRemoteScreenshot: boolean;
  blockFactoryReset: boolean;
  volumeControlMode: string;
  volumeMinimumPercent: number;
}

const DEFAULT_VISUAL: VisualProfileState = {
  displayMode: 'external_app',
  url: '',
  autoReload: false,
  externalPackage: '',
  externalMode: 'multi',
  multiBgColor: '#ffffff',
  multiTitle: 'FreeKiosk',
  multiShowTitle: true,
  multiShowLogo: true,
  defaultBrightness: 80,
  keepScreenOn: true,
  screenOrientation: 'auto',
  statusBarEnabled: false,
  kioskEnabled: true,
  defaultLauncher: true,
  autoRelaunchApp: true,
  allowPowerButton: true,
  allowRemoteScreenshot: true,
  blockFactoryReset: false,
  volumeControlMode: 'normal',
  volumeMinimumPercent: 20,
};

function configToVisual(cfg: Record<string, unknown>): VisualProfileState {
  const g = (cfg.general as Record<string, unknown>) || {};
  const ext = (g.externalApp as Record<string, unknown>) || {};
  const app = (ext.appearance as Record<string, unknown>) || {};
  const d = (cfg.display as Record<string, unknown>) || {};
  const sb = (d.statusBar as Record<string, unknown>) || {};
  const sec = (cfg.security as Record<string, unknown>) || {};

  const dm = g.displayMode;
  const displayMode: VisualProfileState['displayMode'] =
    dm === 'webview' || dm === 'external_app' || dm === 'media_player'
      ? dm
      : DEFAULT_VISUAL.displayMode;

  const em = ext.mode === 'single' ? 'single' : 'multi';
  const rawBright = typeof d.defaultBrightness === 'number' ? d.defaultBrightness : 0.8;

  return {
    displayMode,
    url: typeof g.url === 'string' ? g.url : '',
    autoReload: Boolean(g.autoReload),
    externalPackage: typeof ext.package === 'string' ? ext.package : '',
    externalMode: em,
    multiBgColor: typeof app.backgroundColor === 'string' ? app.backgroundColor : '#ffffff',
    multiTitle: typeof app.title === 'string' ? app.title : 'FreeKiosk',
    multiShowTitle: typeof app.showTitle === 'boolean' ? app.showTitle : true,
    multiShowLogo: typeof app.showLogo === 'boolean' ? app.showLogo : true,
    defaultBrightness: Math.round(Math.min(1, Math.max(0, rawBright)) * 100),
    keepScreenOn: typeof d.keepScreenOn === 'boolean' ? d.keepScreenOn : true,
    screenOrientation: typeof d.screenOrientation === 'string' ? d.screenOrientation : 'auto',
    statusBarEnabled: Boolean(sb.enabled),
    kioskEnabled: typeof sec.kioskEnabled === 'boolean' ? sec.kioskEnabled : true,
    defaultLauncher: typeof sec.defaultLauncher === 'boolean' ? sec.defaultLauncher : true,
    autoRelaunchApp: typeof sec.autoRelaunchApp === 'boolean' ? sec.autoRelaunchApp : true,
    allowPowerButton: typeof sec.allowPowerButton === 'boolean' ? sec.allowPowerButton : true,
    allowRemoteScreenshot: typeof sec.allowRemoteScreenshot === 'boolean' ? sec.allowRemoteScreenshot : true,
    blockFactoryReset: Boolean(sec.blockFactoryReset),
    volumeControlMode: typeof sec.volumeControlMode === 'string' ? sec.volumeControlMode : 'normal',
    volumeMinimumPercent: typeof sec.volumeMinimumPercent === 'number' ? sec.volumeMinimumPercent : 20,
  };
}

function visualToConfig(v: VisualProfileState): Record<string, unknown> {
  return {
    general: {
      displayMode: v.displayMode,
      ...(v.url.trim() ? { url: v.url.trim() } : {}),
      autoReload: v.autoReload,
      externalApp: {
        ...(v.externalPackage.trim() ? { package: v.externalPackage.trim() } : {}),
        mode: v.externalMode,
        appearance: {
          backgroundColor: v.multiBgColor,
          title: v.multiTitle,
          showTitle: v.multiShowTitle,
          showLogo: v.multiShowLogo,
        },
      },
    },
    display: {
      brightnessManagement: true,
      defaultBrightness: Number((v.defaultBrightness / 100).toFixed(2)),
      keepScreenOn: v.keepScreenOn,
      screenOrientation: v.screenOrientation,
      statusBar: {
        enabled: v.statusBarEnabled,
      },
    },
    security: {
      kioskEnabled: v.kioskEnabled,
      defaultLauncher: v.defaultLauncher,
      autoRelaunchApp: v.autoRelaunchApp,
      allowPowerButton: v.allowPowerButton,
      allowRemoteScreenshot: v.allowRemoteScreenshot,
      blockFactoryReset: v.blockFactoryReset,
      volumeControlMode: v.volumeControlMode,
      volumeMinimumPercent: v.volumeMinimumPercent,
    },
  };
}

export function GroupsProfilesPanel({
  devices,
  groups,
  profiles,
  busy,
  onCreateGroup,
  onUpdateGroup,
  onDeleteGroup,
  onCreateProfile,
  onUpdateProfile,
  onDeleteProfile,
  onSaveDeviceAsProfile,
  onTargetGroupOta,
  onTargetGroupCommand,
}: GroupsProfilesPanelProps) {
  const [tab, setTab] = useState<'groups' | 'profiles'>('groups');

  // Group form state (Official FreeKiosk Cloud default: managed with drift auto-remediation)
  const [editingGroupId, setEditingGroupId] = useState<string | null>(null);
  const [groupName, setGroupName] = useState('');
  const [groupDesc, setGroupDesc] = useState('');
  const [groupProfileId, setGroupProfileId] = useState('');
  const [groupSyncMode, setGroupSyncMode] = useState<GroupSyncMode>('managed');

  // Reverse-clone device to profile form state
  const activeDevices = devices.filter((d) => !d.unenrolled_at);
  const [cloneDeviceId, setCloneDeviceId] = useState('');
  const [cloneName, setCloneName] = useState('');
  const [cloneIncludeSecrets, setCloneIncludeSecrets] = useState(false);
  const [cloneBindToDevice, setCloneBindToDevice] = useState(true);

  // Profile form state
  const [editingProfileId, setEditingProfileId] = useState<string | null>(null);
  const [profName, setProfName] = useState('');
  const [profDesc, setProfDesc] = useState('');
  const [editorMode, setEditorMode] = useState<'visual' | 'json'>('visual');
  const [visual, setVisual] = useState<VisualProfileState>(DEFAULT_VISUAL);
  const [rawJson, setRawJson] = useState<string>(() =>
    JSON.stringify(visualToConfig(DEFAULT_VISUAL), null, 2),
  );
  const [jsonError, setJsonError] = useState<string | null>(null);
  const [profPin, setProfPin] = useState('');
  const [profMqttPwd, setProfMqttPwd] = useState('');

  const resetGroupForm = () => {
    setEditingGroupId(null);
    setGroupName('');
    setGroupDesc('');
    setGroupProfileId('');
    setGroupSyncMode('managed');
  };

  const handleCloneSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!e.currentTarget.checkValidity()) {
      e.currentTarget.reportValidity();
      return;
    }
    const targetId = cloneDeviceId || activeDevices[0]?.device_id || '';
    if (!targetId) return;
    await onSaveDeviceAsProfile(targetId, {
      name: cloneName.trim(),
      include_sensitive_config: cloneIncludeSecrets,
      bind_to_device: cloneBindToDevice,
    });
    setCloneName('');
  };

  const handleGroupSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!e.currentTarget.checkValidity()) {
      e.currentTarget.reportValidity();
      return;
    }
    if (editingGroupId) {
      await onUpdateGroup(editingGroupId, {
        name: groupName.trim(),
        description: groupDesc.trim(),
        profile_id: groupProfileId,
        sync_mode: groupSyncMode,
      });
    } else {
      await onCreateGroup({
        name: groupName.trim(),
        description: groupDesc.trim(),
        profile_id: groupProfileId || null,
        sync_mode: groupSyncMode,
      });
    }
    resetGroupForm();
  };

  const startEditGroup = (g: GroupSummary) => {
    setEditingGroupId(g.id);
    setGroupName(g.name);
    setGroupDesc(g.description);
    setGroupProfileId(g.profile_id || '');
    setGroupSyncMode(g.sync_mode);
  };

  const resetProfileForm = () => {
    setEditingProfileId(null);
    setProfName('');
    setProfDesc('');
    setVisual(DEFAULT_VISUAL);
    setRawJson(JSON.stringify(visualToConfig(DEFAULT_VISUAL), null, 2));
    setJsonError(null);
    setProfPin('');
    setProfMqttPwd('');
  };

  const startEditProfile = (p: ProfileSummary) => {
    setTab('profiles');
    setEditingProfileId(p.id);
    setProfName(p.name);
    setProfDesc(p.description);
    setVisual(configToVisual(p.config || {}));
    setRawJson(JSON.stringify(p.config || {}, null, 2));
    setJsonError(null);
    setProfPin('');
    setProfMqttPwd('');
  };

  const handleSwitchEditorMode = (next: 'visual' | 'json') => {
    if (next === 'json') {
      setRawJson(JSON.stringify(visualToConfig(visual), null, 2));
      setJsonError(null);
    } else {
      try {
        const parsed = JSON.parse(rawJson) as Record<string, unknown>;
        setVisual(configToVisual(parsed));
        setJsonError(null);
      } catch {
        setJsonError('当前 JSON 存在语法错误，请修正后再切换可视化表单。');
        return;
      }
    }
    setEditorMode(next);
  };

  const handleProfileSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!e.currentTarget.checkValidity()) {
      e.currentTarget.reportValidity();
      return;
    }

    let configObj: Record<string, unknown>;
    if (editorMode === 'json') {
      try {
        const parsed = JSON.parse(rawJson);
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
          setJsonError('配置根节点必须是 JSON 对象。');
          return;
        }
        configObj = parsed as Record<string, unknown>;
        setJsonError(null);
      } catch {
        setJsonError('JSON 格式错误，请检查引号或逗号。');
        return;
      }
    } else {
      configObj = visualToConfig(visual);
    }

    const sensitive: SensitiveConfig = {};
    if (profPin.trim()) sensitive.pin = profPin.trim();
    if (profMqttPwd) sensitive.mqttPassword = profMqttPwd;

    if (editingProfileId) {
      await onUpdateProfile(editingProfileId, {
        name: profName.trim(),
        description: profDesc.trim(),
        config: configObj,
        ...(Object.keys(sensitive).length > 0 ? { sensitive_config: sensitive } : {}),
      });
    } else {
      await onCreateProfile({
        name: profName.trim(),
        description: profDesc.trim(),
        config: configObj,
        ...(Object.keys(sensitive).length > 0 ? { sensitive_config: sensitive } : {}),
      });
    }
    resetProfileForm();
  };

  return (
    <div className="section-stack">
      <div className="filter-bar" role="tablist" aria-label="分组与配置模板页签">
        <button
          type="button"
          role="tab"
          aria-selected={tab === 'groups'}
          className={tab === 'groups' ? 'filter-pill is-active' : 'filter-pill'}
          onClick={() => setTab('groups')}
        >
          设备分组 ({groups.length})
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === 'profiles'}
          className={tab === 'profiles' ? 'filter-pill is-active' : 'filter-pill'}
          onClick={() => setTab('profiles')}
        >
          配置模板 ({profiles.length})
        </button>
      </div>

      {tab === 'groups' ? (
        <div className="section-stack">
          <section className="panel-card" aria-labelledby="group-form-heading">
            <div className="panel-card__head">
              <div>
                <h2 id="group-form-heading">
                  {editingGroupId ? '编辑设备分组' : '新建设备分组'}
                </h2>
                <p>
                  按实验室、楼层或产线组织设备，支持按组批量推 OTA / 发指令。默认采用官方「云端托管 + 漂移自动纠偏」策略，也可按需切回「仅监控」。
                </p>
              </div>
              {editingGroupId ? (
                <button type="button" className="btn btn--ghost btn--sm" onClick={resetGroupForm}>
                  取消编辑
                </button>
              ) : null}
            </div>

            <form onSubmit={handleGroupSubmit} className="stack-form">
              <div className="form-grid">
                <div className="field">
                  <label htmlFor="grp-name">分组名称</label>
                  <span id="grp-name-hint" className="field__hint">
                    例如：1 号实验室、前台展示屏、产线工位 A
                  </span>
                  <input
                    id="grp-name"
                    type="text"
                    required
                    maxLength={120}
                    value={groupName}
                    onChange={(e) => setGroupName(e.target.value)}
                    placeholder="输入分组名称"
                    aria-describedby="grp-name-hint"
                    data-error="grp-name-error"
                    aria-invalid="false"
                  />
                  <div id="grp-name-error" className="error-msg">
                    <span role="img" aria-label="错误">!</span> 请输入分组名称。
                  </div>
                </div>

                <div className="field">
                  <label htmlFor="grp-desc">说明（可选）</label>
                  <span id="grp-desc-hint" className="field__hint">
                    备注所属地点、负责人或用途
                  </span>
                  <input
                    id="grp-desc"
                    type="text"
                    maxLength={255}
                    value={groupDesc}
                    onChange={(e) => setGroupDesc(e.target.value)}
                    placeholder="例如：全部展厅平板，运行业务应用"
                    aria-describedby="grp-desc-hint"
                    aria-invalid="false"
                  />
                </div>
              </div>

              <div className="form-grid">
                <div className="field">
                  <label htmlFor="grp-sync-mode">配置同步策略</label>
                  <span id="grp-sync-mode-hint" className="field__hint">
                    默认「云端托管」会在绑定模板后自动下发，并在平板本地配置被改偏时自动强制纠偏
                  </span>
                  <select
                    id="grp-sync-mode"
                    value={groupSyncMode}
                    onChange={(e) => setGroupSyncMode(e.target.value as GroupSyncMode)}
                    aria-describedby="grp-sync-mode-hint"
                    aria-invalid="false"
                  >
                    <option value="managed">云端托管 + 漂移自动纠偏（官方默认，sync_action: apply）</option>
                    <option value="monitor_only">仅监控 + 静默 OTA（sync_action: none，关闭配置同步）</option>
                  </select>
                </div>

                <div className="field">
                  <label htmlFor="grp-profile">绑定配置模板（可选）</label>
                  <span id="grp-profile-hint" className="field__hint">
                    当策略设为「云端托管配置」时，组内设备会自动拉取所选模板最新版
                  </span>
                  <select
                    id="grp-profile"
                    value={groupProfileId}
                    onChange={(e) => setGroupProfileId(e.target.value)}
                    aria-describedby="grp-profile-hint"
                    aria-invalid="false"
                  >
                    <option value="">不绑定配置模板</option>
                    {profiles.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name} (v{p.version})
                      </option>
                    ))}
                  </select>
                </div>
              </div>

              <div className="form-actions">
                <button type="submit" className="btn btn--primary" disabled={busy}>
                  <Plus size={15} aria-hidden="true" />
                  {editingGroupId ? '保存分组修改' : '创建设备分组'}
                </button>
              </div>
            </form>
          </section>

          <section className="panel-card" aria-labelledby="groups-list-heading">
            <div className="panel-card__head">
              <div>
                <h2 id="groups-list-heading">已有设备分组 ({groups.length})</h2>
                <p>在「概览与设备」表格中点击设备行的「分组」按钮即可将设备分配到对应分组。</p>
              </div>
            </div>

            {groups.length === 0 ? (
              <div className="empty-state empty-state--compact">
                <FolderKanban size={22} aria-hidden="true" />
                <p>尚未创建分组，可在上方创建一个站点或产线分组。</p>
              </div>
            ) : (
              <div tabIndex={0} role="region" aria-labelledby="groups-table-caption" className="table-wrapper">
                <table className="data-table data-table--groups">
                  <caption id="groups-table-caption" className="visually-hidden">
                    设备分组列表
                  </caption>
                  <thead>
                    <tr>
                      <th scope="col">分组名称</th>
                      <th scope="col">同步策略</th>
                      <th scope="col">绑定模板</th>
                      <th scope="col">在线 / 设备数</th>
                      <th scope="col">操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {groups.map((g) => (
                      <tr key={g.id}>
                        <th scope="row">
                          <div className="cell-main">{g.name}</div>
                          {g.description ? <div className="cell-sub">{g.description}</div> : null}
                        </th>
                        <td>
                          {g.sync_mode === 'managed' ? (
                            <span className="status-badge status-badge--blue">
                              <Sliders size={12} aria-hidden="true" />
                              云端托管 · 漂移保护
                            </span>
                          ) : (
                            <span className="status-badge status-badge--muted">
                              <ShieldCheck size={12} aria-hidden="true" />
                              仅监控 (none)
                            </span>
                          )}
                        </td>
                        <td>{g.profile_name || <span className="cell-sub">未绑定</span>}</td>
                        <td className="tabular">
                          {g.online_count} / {g.device_count} 台
                        </td>
                        <td>
                          <div className="row-actions">
                            <button
                              type="button"
                              className="btn btn--secondary btn--sm"
                              disabled={g.device_count === 0}
                              onClick={() => onTargetGroupOta(g.id)}
                            >
                              <Rocket size={13} aria-hidden="true" />
                              按组推 OTA
                            </button>
                            <button
                              type="button"
                              className="btn btn--ghost btn--sm"
                              disabled={g.device_count === 0}
                              onClick={() => onTargetGroupCommand(g.id)}
                            >
                              <Terminal size={13} aria-hidden="true" />
                              按组发指令
                            </button>
                            <button
                              type="button"
                              className="btn btn--ghost btn--sm"
                              onClick={() => startEditGroup(g)}
                            >
                              <Edit3 size={13} aria-hidden="true" />
                              编辑
                            </button>
                            <button
                              type="button"
                              className="btn btn--ghost btn--sm btn--danger-text"
                              onClick={() => onDeleteGroup(g)}
                              aria-label={`删除分组 ${g.name}`}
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
        </div>
      ) : (
        <div className="section-stack">
          {activeDevices.length > 0 ? (
            <section className="panel-card" aria-labelledby="clone-device-heading">
              <div className="panel-card__head">
                <div>
                  <h2 id="clone-device-heading">从已有设备一键克隆为配置模板</h2>
                  <p>
                    把一台已调好的平板当前真实配置反向提取为标准模板，可选立即绑定该设备并开启云端防篡改漂移纠偏。
                  </p>
                </div>
              </div>
              <form onSubmit={handleCloneSubmit} className="stack-form">
                <div className="form-grid">
                  <div className="field">
                    <label htmlFor="clone-device-select">来源设备</label>
                    <span id="clone-device-hint" className="field__hint">
                      将提取该设备最近一次心跳上报的规范化完整配置
                    </span>
                    <select
                      id="clone-device-select"
                      value={cloneDeviceId || activeDevices[0]?.device_id || ''}
                      onChange={(e) => {
                        const nextId = e.target.value;
                        setCloneDeviceId(nextId);
                        const dev = activeDevices.find((d) => d.device_id === nextId);
                        if (dev && !cloneName.trim()) {
                          setCloneName(`${getDeviceDisplayName(dev)} 标准模板`);
                        }
                      }}
                      aria-describedby="clone-device-hint"
                    >
                      {activeDevices.map((d) => (
                        <option key={d.device_id} value={d.device_id}>
                          {getDeviceDisplayName(d)} (v{d.config_version})
                        </option>
                      ))}
                    </select>
                  </div>

                  <div className="field">
                    <label htmlFor="clone-profile-name">新模板名称</label>
                    <span id="clone-name-hint" className="field__hint">
                      留空将按设备型号自动命名
                    </span>
                    <input
                      id="clone-profile-name"
                      type="text"
                      maxLength={120}
                      value={cloneName}
                      onChange={(e) => setCloneName(e.target.value)}
                      placeholder="例如：实验室联想平板基准配置"
                      aria-describedby="clone-name-hint"
                    />
                  </div>
                </div>

                <div className="checkbox-grid">
                  <label className="checkbox-row">
                    <input
                      type="checkbox"
                      checked={cloneBindToDevice}
                      onChange={(e) => setCloneBindToDevice(e.target.checked)}
                    />
                    <span>创建后立即绑定该设备并启用「云端托管 + 漂移保护」</span>
                  </label>
                  <label className="checkbox-row">
                    <input
                      type="checkbox"
                      checked={cloneIncludeSecrets}
                      onChange={(e) => setCloneIncludeSecrets(e.target.checked)}
                    />
                    <span>同时克隆已加密存储的 MQTT / REST API 凭据</span>
                  </label>
                </div>

                <div className="form-actions">
                  <button type="submit" className="btn btn--secondary" disabled={busy}>
                    <CopyPlus size={15} aria-hidden="true" />
                    从设备反向生成模板
                  </button>
                </div>
              </form>
            </section>
          ) : null}

          <section className="panel-card" aria-labelledby="profile-form-heading">
            <div className="panel-card__head">
              <div>
                <h2 id="profile-form-heading">
                  {editingProfileId ? '编辑配置模板（保存将自动递增版本并同步至托管设备）' : '新建可视化配置模板'}
                </h2>
                <p>
                  字段完全对应 FreeKiosk <code>StorageService.importConfig</code> 结构，支持可视化表单与完整 JSON 双向切换。
                </p>
              </div>
              <div className="panel-card__actions">
                <div className="segmented-control" role="group" aria-label="编辑模式">
                  <button
                    type="button"
                    className={editorMode === 'visual' ? 'segmented-control__item is-active' : 'segmented-control__item'}
                    onClick={() => handleSwitchEditorMode('visual')}
                  >
                    可视化表单
                  </button>
                  <button
                    type="button"
                    className={editorMode === 'json' ? 'segmented-control__item is-active' : 'segmented-control__item'}
                    onClick={() => handleSwitchEditorMode('json')}
                  >
                    高级 JSON
                  </button>
                </div>
                {editingProfileId ? (
                  <button type="button" className="btn btn--ghost btn--sm" onClick={resetProfileForm}>
                    取消编辑
                  </button>
                ) : null}
              </div>
            </div>

            {jsonError ? (
              <div className="inline-alert inline-alert--error" role="alert">
                {jsonError}
              </div>
            ) : null}

            <form onSubmit={handleProfileSubmit} className="stack-form">
              <div className="form-grid">
                <div className="field">
                  <label htmlFor="prof-name">模板名称</label>
                  <span id="prof-name-hint" className="field__hint">
                    例如：实验台纯白多应用模板、展厅 WebView 大屏模板
                  </span>
                  <input
                    id="prof-name"
                    type="text"
                    required
                    maxLength={120}
                    value={profName}
                    onChange={(e) => setProfName(e.target.value)}
                    placeholder="输入模板名称"
                    aria-describedby="prof-name-hint"
                    data-error="prof-name-error"
                    aria-invalid="false"
                  />
                  <div id="prof-name-error" className="error-msg">
                    <span role="img" aria-label="错误">!</span> 请输入配置模板名称。
                  </div>
                </div>

                <div className="field">
                  <label htmlFor="prof-desc">模板说明（可选）</label>
                  <span id="prof-desc-hint" className="field__hint">
                    记录适用设备型号或特殊配置项
                  </span>
                  <input
                    id="prof-desc"
                    type="text"
                    maxLength={255}
                    value={profDesc}
                    onChange={(e) => setProfDesc(e.target.value)}
                    placeholder="说明文字"
                    aria-describedby="prof-desc-hint"
                    aria-invalid="false"
                  />
                </div>
              </div>

              {editorMode === 'visual' ? (
                <div className="section-stack">
                  <div className="telemetry-card">
                    <h3>运行模式与外观 (general)</h3>
                    <div className="form-grid">
                      <div className="field">
                        <label htmlFor="vp-mode">显示模式 (displayMode)</label>
                        <select
                          id="vp-mode"
                          value={visual.displayMode}
                          onChange={(e) =>
                            setVisual((v) => ({
                              ...v,
                              displayMode: e.target.value as VisualProfileState['displayMode'],
                            }))
                          }
                        >
                          <option value="external_app">外部应用模式 (external_app)</option>
                          <option value="webview">网页模式 (webview)</option>
                          <option value="media_player">媒体播放模式 (media_player)</option>
                        </select>
                      </div>

                      {visual.displayMode === 'webview' ? (
                        <div className="field">
                          <label htmlFor="vp-url">主页面 URL</label>
                          <input
                            id="vp-url"
                            type="url"
                            value={visual.url}
                            onChange={(e) => setVisual((v) => ({ ...v, url: e.target.value }))}
                            placeholder="https://dashboard.example.com"
                          />
                        </div>
                      ) : (
                        <div className="field">
                          <label htmlFor="vp-ext-pkg">默认外部应用包名</label>
                          <input
                            id="vp-ext-pkg"
                            type="text"
                            value={visual.externalPackage}
                            onChange={(e) => setVisual((v) => ({ ...v, externalPackage: e.target.value }))}
                            placeholder="com.example.kioskapp"
                          />
                        </div>
                      )}

                      <div className="field">
                        <label htmlFor="vp-ext-mode">外部应用模式</label>
                        <select
                          id="vp-ext-mode"
                          value={visual.externalMode}
                          onChange={(e) =>
                            setVisual((v) => ({
                              ...v,
                              externalMode: e.target.value as 'single' | 'multi',
                            }))
                          }
                        >
                          <option value="multi">多应用九宫格 (multi)</option>
                          <option value="single">单应用锁定 (single)</option>
                        </select>
                      </div>

                      <div className="field">
                        <label htmlFor="vp-bg-color">多应用首页背景色 (multi_app_appearance)</label>
                        <div className="color-picker-row">
                          <input
                            id="vp-bg-color"
                            type="color"
                            value={visual.multiBgColor}
                            onChange={(e) => setVisual((v) => ({ ...v, multiBgColor: e.target.value }))}
                          />
                          <input
                            type="text"
                            aria-label="背景色十六进制值"
                            value={visual.multiBgColor}
                            pattern="^#[0-9a-fA-F]{6}$"
                            onChange={(e) => setVisual((v) => ({ ...v, multiBgColor: e.target.value }))}
                          />
                          <button
                            type="button"
                            className="chip-btn"
                            onClick={() => setVisual((v) => ({ ...v, multiBgColor: '#ffffff' }))}
                          >
                            #ffffff
                          </button>
                          <button
                            type="button"
                            className="chip-btn"
                            onClick={() => setVisual((v) => ({ ...v, multiBgColor: '#2b7fff' }))}
                          >
                            #2b7fff
                          </button>
                        </div>
                      </div>
                    </div>
                  </div>

                  <div className="telemetry-card">
                    <h3>显示与锁定安全 (display &amp; security)</h3>
                    <div className="form-grid">
                      <div className="field">
                        <label htmlFor="vp-brightness">
                          默认屏幕亮度：<strong className="tabular">{visual.defaultBrightness}%</strong>
                        </label>
                        <input
                          id="vp-brightness"
                          type="range"
                          min={5}
                          max={100}
                          value={visual.defaultBrightness}
                          onChange={(e) =>
                            setVisual((v) => ({ ...v, defaultBrightness: Number(e.target.value) }))
                          }
                        />
                      </div>

                      <div className="field">
                        <label htmlFor="vp-orientation">屏幕方向</label>
                        <select
                          id="vp-orientation"
                          value={visual.screenOrientation}
                          onChange={(e) => setVisual((v) => ({ ...v, screenOrientation: e.target.value }))}
                        >
                          <option value="auto">跟随系统 (auto)</option>
                          <option value="landscape">横屏 (landscape)</option>
                          <option value="portrait">竖屏 (portrait)</option>
                          <option value="reverse_landscape">反向横屏</option>
                          <option value="reverse_portrait">反向竖屏</option>
                        </select>
                      </div>

                      <div className="field">
                        <label htmlFor="vp-volume-mode">音量控制策略</label>
                        <select
                          id="vp-volume-mode"
                          value={visual.volumeControlMode}
                          onChange={(e) => setVisual((v) => ({ ...v, volumeControlMode: e.target.value }))}
                        >
                          <option value="normal">允许调节 (normal)</option>
                          <option value="locked">锁定音量键 (locked)</option>
                          <option value="minimum">限制最低音量 (minimum)</option>
                        </select>
                      </div>

                      <div className="field">
                        <label htmlFor="vp-pin">模板附带管理 PIN（可选，加密存储单向下发）</label>
                        <input
                          id="vp-pin"
                          type="password"
                          value={profPin}
                          onChange={(e) => setProfPin(e.target.value)}
                          autoComplete="new-password"
                          placeholder="留空则不修改设备 PIN"
                        />
                      </div>
                    </div>

                    <div className="checkbox-grid">
                      <label className="checkbox-row">
                        <input
                          type="checkbox"
                          checked={visual.kioskEnabled}
                          onChange={(e) => setVisual((v) => ({ ...v, kioskEnabled: e.target.checked }))}
                        />
                        <span>启用 Kiosk 锁定模式</span>
                      </label>
                      <label className="checkbox-row">
                        <input
                          type="checkbox"
                          checked={visual.defaultLauncher}
                          onChange={(e) => setVisual((v) => ({ ...v, defaultLauncher: e.target.checked }))}
                        />
                        <span>设为默认桌面 (Default Launcher)</span>
                      </label>
                      <label className="checkbox-row">
                        <input
                          type="checkbox"
                          checked={visual.keepScreenOn}
                          onChange={(e) => setVisual((v) => ({ ...v, keepScreenOn: e.target.checked }))}
                        />
                        <span>保持屏幕常亮 (keepScreenOn)</span>
                      </label>
                      <label className="checkbox-row">
                        <input
                          type="checkbox"
                          checked={visual.autoRelaunchApp}
                          onChange={(e) => setVisual((v) => ({ ...v, autoRelaunchApp: e.target.checked }))}
                        />
                        <span>外部应用退出后自动拉起</span>
                      </label>
                      <label className="checkbox-row">
                        <input
                          type="checkbox"
                          checked={visual.allowRemoteScreenshot}
                          onChange={(e) => setVisual((v) => ({ ...v, allowRemoteScreenshot: e.target.checked }))}
                        />
                        <span>允许云端远程截屏</span>
                      </label>
                      <label className="checkbox-row">
                        <input
                          type="checkbox"
                          checked={visual.blockFactoryReset}
                          onChange={(e) => setVisual((v) => ({ ...v, blockFactoryReset: e.target.checked }))}
                        />
                        <span>禁止系统设置恢复出厂</span>
                      </label>
                      <label className="checkbox-row">
                        <input
                          type="checkbox"
                          checked={visual.statusBarEnabled}
                          onChange={(e) => setVisual((v) => ({ ...v, statusBarEnabled: e.target.checked }))}
                        />
                        <span>显示 FreeKiosk 自定义状态栏</span>
                      </label>
                      <label className="checkbox-row">
                        <input
                          type="checkbox"
                          checked={visual.autoReload}
                          onChange={(e) => setVisual((v) => ({ ...v, autoReload: e.target.checked }))}
                        />
                        <span>网页出错自动重载</span>
                      </label>
                    </div>
                  </div>
                </div>
              ) : (
                <div className="field">
                  <label htmlFor="prof-raw-json">完整配置模板 JSON</label>
                  <span id="prof-raw-hint" className="field__hint">
                    支持 FreeKiosk 所有 general / display / security / advanced 嵌套配置键，下发时自动与设备现有配置深度合并
                  </span>
                  <textarea
                    id="prof-raw-json"
                    rows={14}
                    className="code-textarea"
                    value={rawJson}
                    onChange={(e) => setRawJson(e.target.value)}
                    aria-describedby="prof-raw-hint"
                  />
                </div>
              )}

              <div className="form-actions">
                <button type="submit" className="btn btn--primary" disabled={busy}>
                  <Plus size={15} aria-hidden="true" />
                  {editingProfileId ? '保存模板（递增版本）' : '创建配置模板'}
                </button>
              </div>
            </form>
          </section>

          <section className="panel-card" aria-labelledby="profiles-list-heading">
            <div className="panel-card__head">
              <div>
                <h2 id="profiles-list-heading">配置模板列表 ({profiles.length})</h2>
                <p>将模板绑定给分组或设备，并开启「云端托管」策略后，修改模板会自动推送新版本。</p>
              </div>
            </div>

            {profiles.length === 0 ? (
              <div className="empty-state empty-state--compact">
                <Sliders size={22} aria-hidden="true" />
                <p>尚未创建配置模板。</p>
              </div>
            ) : (
              <div tabIndex={0} role="region" aria-labelledby="profiles-table-caption" className="table-wrapper">
                <table className="data-table data-table--profiles">
                  <caption id="profiles-table-caption" className="visually-hidden">
                    配置模板列表
                  </caption>
                  <thead>
                    <tr>
                      <th scope="col">模板名称</th>
                      <th scope="col">版本</th>
                      <th scope="col">绑定范围</th>
                      <th scope="col">包含敏感凭据</th>
                      <th scope="col">操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {profiles.map((p) => (
                      <tr key={p.id}>
                        <th scope="row">
                          <div className="cell-main">{p.name}</div>
                          {p.description ? <div className="cell-sub">{p.description}</div> : null}
                        </th>
                        <td className="tabular">
                          <span className="status-badge status-badge--blue">v{p.version}</span>
                        </td>
                        <td className="tabular">
                          {p.group_count} 个分组 · {p.device_count} 台直绑设备
                        </td>
                        <td>
                          {p.has_sensitive_config ? (
                            <span className="status-badge status-badge--online">已加密附带</span>
                          ) : (
                            <span className="cell-sub">无</span>
                          )}
                        </td>
                        <td>
                          <div className="row-actions">
                            <button
                              type="button"
                              className="btn btn--secondary btn--sm"
                              onClick={() => startEditProfile(p)}
                            >
                              <Edit3 size={13} aria-hidden="true" />
                              编辑
                            </button>
                            <button
                              type="button"
                              className="btn btn--ghost btn--sm btn--danger-text"
                              onClick={() => onDeleteProfile(p)}
                              aria-label={`删除模板 ${p.name}`}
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
        </div>
      )}
    </div>
  );
}
