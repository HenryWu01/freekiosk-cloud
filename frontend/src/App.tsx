import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Bell,
  CopyPlus,
  Eye,
  EyeOff,
  FolderKanban,
  History,
  KeyRound,
  LayoutGrid,
  LogOut,
  Package,
  RefreshCw,
  Rocket,
  RotateCcw,
  ShieldCheck,
  Terminal,
  TriangleAlert,
  Zap,
} from 'lucide-react';
import {
  ApiError,
  CloudApiClient,
  formatBytes,
  formatClock,
  formatUptime,
  formatUtcOffset,
} from './api/client';
import { AlertsPanel } from './components/AlertsPanel';
import { ApkLibraryPanel } from './components/ApkLibraryPanel';
import { AuditLogsPanel } from './components/AuditLogsPanel';
import { CommandsPanel } from './components/CommandsPanel';
import { DevicesTable } from './components/DevicesTable';
import { GroupsProfilesPanel } from './components/GroupsProfilesPanel';
import { HistoryTable } from './components/HistoryTable';
import { ModalDialog } from './components/ModalDialog';
import { OtaPushPanel } from './components/OtaPushPanel';
import { ProvisioningQrCard } from './components/ProvisioningQrCard';
import { SignInView } from './components/SignInView';
import { TelemetryCharts } from './components/TelemetryCharts';
import { ToastRegion } from './components/ToastRegion';
import { TokensAdbPanel } from './components/TokensAdbPanel';
import { useAdminWebSocket, type AdminWsEvent } from './hooks/useAdminWebSocket';
import {
  getDeviceDisplayName,
  type AlertChannelConfig,
  type AlertChannelSummary,
  type AlertChannelType,
  type AlertRules,
  type AlertsOverviewResponse,
  type AuditLogItem,
  type ConfigRevisionItem,
  type DeviceConfigResponse,
  type DeviceSummary,
  type EnrollmentToken,
  type GroupSummary,
  type GroupSyncMode,
  type NavSection,
  type OverviewResponse,
  type ProfileSummary,
  type ProvisioningQRResponse,
  type SensitiveConfig,
  type SyncMode,
  type TelemetrySample,
  type ToastMessage,
  type ToastTone,
} from './types/cloud';
import { attachFormAriaSync } from './utils/formAriaSync';

const STORAGE_TOKEN_KEY = 'freekiosk_cloud_admin_token';
const STORAGE_BASE_URL_KEY = 'freekiosk_cloud_api_base';

const NAV_ITEMS: Array<{
  id: NavSection;
  label: string;
  icon: typeof LayoutGrid;
}> = [
  { id: 'overview', label: '概览与设备', icon: LayoutGrid },
  { id: 'groups', label: '分组与配置模板', icon: FolderKanban },
  { id: 'ota', label: '静默 OTA 推送', icon: Rocket },
  { id: 'apks', label: 'APK 安装包库', icon: Package },
  { id: 'tokens', label: '令牌与零接触 QR', icon: KeyRound },
  { id: 'commands', label: '远程指令', icon: Terminal },
  { id: 'alerts', label: '告警与通知', icon: Bell },
  { id: 'history', label: '执行与审计日志', icon: History },
];

const DEFAULT_ALERT_RULES: AlertRules = {
  enabled: true,
  offline_threshold_seconds: 120,
  battery_low_percent: 15,
  storage_low_mb: 512,
  notify_on_online_recovery: true,
  cooldown_minutes: 15,
};

const REVISION_SOURCE_META: Record<string, { label: string; cls: string }> = {
  device_heartbeat: { label: '设备本地变更', cls: 'status-badge--warn' },
  profile_sync: { label: '模板同步', cls: 'status-badge--blue' },
  drift_remediation: { label: '漂移纠偏', cls: 'status-badge--error' },
  rollback: { label: '配置回滚', cls: 'status-badge--online' },
  config_push: { label: '单次推送', cls: 'status-badge--blue' },
  sensitive_push: { label: '敏感凭据下发', cls: 'status-badge--blue' },
};

function formatDiffVal(val: unknown): string {
  if (val === undefined) return '（未设置）';
  if (val === null) return 'null';
  if (typeof val === 'string') return val === '' ? '""' : val;
  if (typeof val === 'boolean' || typeof val === 'number') return String(val);
  const raw = JSON.stringify(val);
  return raw.length > 140 ? `${raw.slice(0, 137)}...` : raw;
}

export function App() {
  const [adminToken, setAdminToken] = useState<string>(
    () => sessionStorage.getItem(STORAGE_TOKEN_KEY) || '',
  );
  const [apiBaseUrl, setApiBaseUrl] = useState<string>(
    () => localStorage.getItem(STORAGE_BASE_URL_KEY) || '',
  );
  const [overview, setOverview] = useState<OverviewResponse | null>(null);
  const [authLoading, setAuthLoading] = useState<boolean>(false);
  const [authError, setAuthError] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState<boolean>(false);

  const [section, setSection] = useState<NavSection>('overview');
  const [preselectedApk, setPreselectedApk] = useState<string>('');
  const [preselectedOtaTarget, setPreselectedOtaTarget] = useState<string>('');
  const [preselectedCmdTarget, setPreselectedCmdTarget] = useState<string>('');
  const [historyTab, setHistoryTab] = useState<'tasks' | 'audit'>('tasks');
  const [busyAction, setBusyAction] = useState<string | null>(null);

  const [alertsData, setAlertsData] = useState<AlertsOverviewResponse | null>(null);
  const [alertsLoading, setAlertsLoading] = useState<boolean>(false);
  const [auditLogs, setAuditLogs] = useState<AuditLogItem[]>([]);
  const [auditLoading, setAuditLoading] = useState<boolean>(false);

  const [toasts, setToasts] = useState<ToastMessage[]>([]);

  // Modal states
  const [editDeviceModal, setEditDeviceModal] = useState<DeviceSummary | null>(null);
  const [editDevName, setEditDevName] = useState<string>('');
  const [editDevGroupId, setEditDevGroupId] = useState<string>('');
  const [editDevProfileId, setEditDevProfileId] = useState<string>('');
  const [editDevSyncMode, setEditDevSyncMode] = useState<SyncMode>('inherit');

  const [telemetryModalDevice, setTelemetryModalDevice] = useState<DeviceSummary | null>(null);
  const [telemetrySamples, setTelemetrySamples] = useState<TelemetrySample[]>([]);
  const [telemetryHours, setTelemetryHours] = useState<number>(24);
  const [telemetryLoading, setTelemetryLoading] = useState<boolean>(false);
  const [configModalDevice, setConfigModalDevice] = useState<DeviceSummary | null>(null);
  const [configData, setConfigData] = useState<DeviceConfigResponse | null>(null);
  const [configRevisions, setConfigRevisions] = useState<ConfigRevisionItem[]>([]);
  const [configLoading, setConfigLoading] = useState<boolean>(false);
  const [configTab, setConfigTab] = useState<'readonly' | 'history' | 'sensitive' | 'push'>('readonly');
  const [revealSecrets, setRevealSecrets] = useState<boolean>(false);
  const [configEditorText, setConfigEditorText] = useState<string>('');
  const [sensPin, setSensPin] = useState<string>('');
  const [sensMqttPwd, setSensMqttPwd] = useState<string>('');
  const [sensRestKey, setSensRestKey] = useState<string>('');
  const [sensBasicPwd, setSensBasicPwd] = useState<string>('');
  const [showSensInputs, setShowSensInputs] = useState<boolean>(false);
  const [saveProfileOpen, setSaveProfileOpen] = useState<boolean>(false);
  const [saveProfileName, setSaveProfileName] = useState<string>('');
  const [saveProfileIncludeSecrets, setSaveProfileIncludeSecrets] = useState<boolean>(false);
  const [saveProfileBind, setSaveProfileBind] = useState<boolean>(true);

  const [screenshotModalDevice, setScreenshotModalDevice] = useState<DeviceSummary | null>(null);
  const [screenshotUrl, setScreenshotUrl] = useState<string | null>(null);
  const [screenshotLoading, setScreenshotLoading] = useState<boolean>(false);

  const [confirmState, setConfirmState] = useState<{
    title: string;
    message: string;
    confirmLabel: string;
    danger?: boolean;
    onConfirm: () => Promise<void>;
  } | null>(null);

  const client = useMemo(
    () => (adminToken ? new CloudApiClient(apiBaseUrl, adminToken) : null),
    [apiBaseUrl, adminToken],
  );

  // Wire ARIA :user-invalid sync once at app root
  useEffect(() => attachFormAriaSync(), []);

  const pushToast = useCallback((text: string, tone: ToastTone = 'info') => {
    // Do not display background toasts while a modal dialog is open
    if (document.querySelector('dialog:modal')) {
      return;
    }
    const id = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
    setToasts((prev) => [...prev.slice(-3), { id, text, tone }]);
  }, []);

  const dismissToast = useCallback((id: string) => {
    setToasts((prev) => prev.filter((t) => t.id !== id));
  }, []);

  const loadOverview = useCallback(
    async (c: CloudApiClient, opts?: { silent?: boolean }) => {
      if (!opts?.silent) setRefreshing(true);
      try {
        const data = await c.getOverview();
        setOverview(data);
        setAuthError(null);
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          sessionStorage.removeItem(STORAGE_TOKEN_KEY);
          setAdminToken('');
          setOverview(null);
          setAuthError('管理员令牌无效或已变更，请重新输入。');
        } else if (!opts?.silent) {
          pushToast(
            err instanceof Error ? err.message : '无法获取后端状态，请检查服务是否在线。',
            'error',
          );
        }
      } finally {
        if (!opts?.silent) setRefreshing(false);
      }
    },
    [pushToast],
  );

  const wsRefreshTimerRef = useRef<number | null>(null);
  const sectionRef = useRef<NavSection>(section);
  sectionRef.current = section;

  const loadAlertsRef = useRef<() => Promise<void>>(async () => {});

  const handleWsEvent = useCallback(
    (evt: AdminWsEvent) => {
      if (!client) return;
      if (wsRefreshTimerRef.current !== null) return;
      wsRefreshTimerRef.current = window.setTimeout(() => {
        wsRefreshTimerRef.current = null;
        void loadOverview(client, { silent: true });
        if (sectionRef.current === 'alerts' && evt.event === 'alert.triggered') {
          void loadAlertsRef.current();
        }
      }, 160);
    },
    [client, loadOverview],
  );

  useEffect(() => {
    return () => {
      if (wsRefreshTimerRef.current !== null) {
        window.clearTimeout(wsRefreshTimerRef.current);
      }
    };
  }, []);

  const handleWsAuthFailed = useCallback(() => {
    sessionStorage.removeItem(STORAGE_TOKEN_KEY);
    setAdminToken('');
    setOverview(null);
    setAuthError('管理员令牌无效或已变更，请重新输入。');
  }, []);

  const adminWsState = useAdminWebSocket({
    apiBaseUrl,
    adminToken,
    enabled: Boolean(client && overview),
    onEvent: handleWsEvent,
    onAuthFailed: handleWsAuthFailed,
  });

  // Fallback HTTP polling: 30s safety sync when /admin/ws is live, 2s/5s when reconnecting
  const hasAnyPending = Boolean(
    overview?.devices?.some((d) => !d.unenrolled_at && (d.has_pending_config || d.pending_commands > 0)),
  );
  useEffect(() => {
    if (!client) return;
    let active = true;
    if (!overview) {
      setAuthLoading(true);
      void loadOverview(client).finally(() => {
        if (active) setAuthLoading(false);
      });
    }
    const pollMs = adminWsState === 'connected' ? 30_000 : hasAnyPending ? 2000 : 5000;
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') {
        void loadOverview(client, { silent: true });
      }
    }, pollMs);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [client, loadOverview, hasAnyPending, adminWsState]); // eslint-disable-line react-hooks/exhaustive-deps

  // Load Alerts when visiting the alerts tab
  const loadAlerts = useCallback(async () => {
    if (!client) return;
    setAlertsLoading(true);
    try {
      const data = await client.getAlerts();
      setAlertsData(data);
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '加载告警配置失败', 'error');
    } finally {
      setAlertsLoading(false);
    }
  }, [client, pushToast]);
  loadAlertsRef.current = loadAlerts;

  useEffect(() => {
    if (section === 'alerts' && client) {
      void loadAlerts();
    }
  }, [section, client, loadAlerts]);

  // Fetch telemetry history when opening the Telemetry Modal or changing time window
  const loadTelemetryHistory = useCallback(
    async (deviceId: string, hours: number) => {
      if (!client) return;
      setTelemetryLoading(true);
      try {
        const res = await client.getDeviceTelemetry(deviceId, hours);
        setTelemetrySamples(res.samples || []);
      } catch {
        setTelemetrySamples([]);
      } finally {
        setTelemetryLoading(false);
      }
    },
    [client],
  );

  const handleOpenTelemetry = (device: DeviceSummary) => {
    setTelemetryModalDevice(device);
    setTelemetryHours(24);
    setTelemetrySamples([]);
    void loadTelemetryHistory(device.device_id, 24);
  };

  const handleOpenEditDevice = (device: DeviceSummary) => {
    setEditDeviceModal(device);
    setEditDevName(device.name || '');
    setEditDevGroupId(device.group_id || '');
    setEditDevProfileId(device.profile_id || '');
    setEditDevSyncMode(device.sync_mode || 'inherit');
  };

  const handleSaveEditDevice = async () => {
    if (!client || !editDeviceModal) return;
    setBusyAction('edit-device');
    try {
      await client.updateDevice(editDeviceModal.device_id, {
        name: editDevName.trim(),
        group_id: editDevGroupId,
        profile_id: editDevProfileId,
        sync_mode: editDevSyncMode,
      });
      setEditDeviceModal(null);
      pushToast('已更新设备分组与同步策略', 'success');
      await loadOverview(client, { silent: true });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '更新设备失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  // Groups & Profiles handlers
  const handleCreateGroup = async (payload: {
    name: string;
    description?: string;
    profile_id?: string | null;
    sync_mode: GroupSyncMode;
  }) => {
    if (!client) return;
    setBusyAction('fleet');
    try {
      await client.createGroup(payload);
      pushToast(`已创建设备分组「${payload.name}」`, 'success');
      await loadOverview(client, { silent: true });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '创建分组失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  const handleUpdateGroup = async (
    groupId: string,
    payload: {
      name?: string;
      description?: string;
      profile_id?: string;
      sync_mode?: GroupSyncMode;
    },
  ) => {
    if (!client) return;
    setBusyAction('fleet');
    try {
      await client.updateGroup(groupId, payload);
      pushToast('已保存分组配置', 'success');
      await loadOverview(client, { silent: true });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '更新分组失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  const handleDeleteGroup = (group: GroupSummary) => {
    if (!client) return;
    setConfirmState({
      title: '删除设备分组',
      message: `确定删除分组「${group.name}」吗？组内设备不会被删除，仅会移回未分组状态。`,
      confirmLabel: '删除分组',
      danger: true,
      onConfirm: async () => {
        await client.deleteGroup(group.id);
        setConfirmState(null);
        pushToast(`已删除分组「${group.name}」`, 'success');
        await loadOverview(client, { silent: true });
      },
    });
  };

  const handleCreateProfile = async (payload: {
    name: string;
    description?: string;
    config: Record<string, unknown>;
    sensitive_config?: SensitiveConfig;
  }) => {
    if (!client) return;
    setBusyAction('fleet');
    try {
      await client.createProfile(payload);
      pushToast(`已创建配置模板「${payload.name}」`, 'success');
      await loadOverview(client, { silent: true });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '创建模板失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  const handleUpdateProfile = async (
    profileId: string,
    payload: {
      name?: string;
      description?: string;
      config?: Record<string, unknown>;
      sensitive_config?: SensitiveConfig;
    },
  ) => {
    if (!client) return;
    setBusyAction('fleet');
    try {
      const updated = await client.updateProfile(profileId, payload);
      pushToast(`已更新配置模板至 v${updated.version}，托管设备将在下次心跳自动同步`, 'success');
      await loadOverview(client, { silent: true });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '更新模板失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  const handleDeleteProfile = (profile: ProfileSummary) => {
    if (!client) return;
    setConfirmState({
      title: '删除配置模板',
      message: `确定删除模板「${profile.name}」吗？已绑定此模板的分组与设备会自动解绑。`,
      confirmLabel: '删除模板',
      danger: true,
      onConfirm: async () => {
        await client.deleteProfile(profile.id);
        setConfirmState(null);
        pushToast(`已删除模板「${profile.name}」`, 'success');
        await loadOverview(client, { silent: true });
      },
    });
  };

  const handleGenerateQr = async (
    payload: Parameters<CloudApiClient['generateProvisioningQR']>[0],
  ): Promise<ProvisioningQRResponse | null> => {
    if (!client) return null;
    setBusyAction('qr');
    try {
      const res = await client.generateProvisioningQR(payload);
      pushToast('已生成零接触 Device Owner Provisioning QR 码', 'success');
      await loadOverview(client, { silent: true });
      return res;
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '生成二维码失败', 'error');
      return null;
    } finally {
      setBusyAction(null);
    }
  };

  // Alerts handlers
  const handleSaveAlertRules = async (rules: AlertRules) => {
    if (!client) return;
    setBusyAction('alerts');
    try {
      await client.updateAlertRules(rules);
      pushToast('已保存告警巡检规则', 'success');
      await loadAlerts();
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '保存告警规则失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  const handleCreateAlertChannel = async (payload: {
    name: string;
    type: AlertChannelType;
    enabled: boolean;
    config: AlertChannelConfig;
  }) => {
    if (!client) return;
    setBusyAction('alerts');
    try {
      await client.createAlertChannel(payload);
      pushToast(`已添加通知通道「${payload.name}」`, 'success');
      await loadAlerts();
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '添加通道失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  const handleToggleAlertChannel = async (ch: AlertChannelSummary) => {
    if (!client) return;
    try {
      await client.updateAlertChannel(ch.id, { enabled: !ch.enabled });
      pushToast(`${ch.name} 已${ch.enabled ? '暂停' : '启用'}`, 'success');
      await loadAlerts();
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '切换通道状态失败', 'error');
    }
  };

  const handleTestAlertChannel = async (ch: AlertChannelSummary) => {
    if (!client) return;
    setBusyAction('alerts');
    try {
      await client.testAlertChannel(ch.id);
      pushToast(`测试告警已发送至「${ch.name}」`, 'success');
      await loadAlerts();
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '测试告警发送失败', 'error');
      await loadAlerts();
    } finally {
      setBusyAction(null);
    }
  };

  const handleDeleteAlertChannel = (ch: AlertChannelSummary) => {
    if (!client) return;
    setConfirmState({
      title: '删除通知通道',
      message: `确定删除告警通道「${ch.name}」吗？`,
      confirmLabel: '删除通道',
      danger: true,
      onConfirm: async () => {
        await client.deleteAlertChannel(ch.id);
        setConfirmState(null);
        pushToast(`已删除通道「${ch.name}」`, 'success');
        await loadAlerts();
      },
    });
  };

  const handleEvaluateAlertsNow = async () => {
    if (!client) return;
    setBusyAction('alerts');
    try {
      const res = await client.evaluateAlertsNow();
      pushToast(
        res.triggered > 0
          ? `巡检完成，本次新触发 ${res.triggered} 条告警`
          : '巡检完成，未发现新增异常',
        res.triggered > 0 ? 'warning' : 'success',
      );
      await loadAlerts();
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '执行巡检失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  // Audit logs handlers
  const handleQueryAuditLogs = useCallback(
    async (params: { q?: string; category?: string; device_id?: string }) => {
      if (!client) return;
      setAuditLoading(true);
      try {
        const res = await client.getAuditLogs({ ...params, limit: 300 });
        setAuditLogs(res.logs || []);
      } catch (err) {
        pushToast(err instanceof Error ? err.message : '检索审计日志失败', 'error');
      } finally {
        setAuditLoading(false);
      }
    },
    [client, pushToast],
  );

  const handleExportAuditCsv = async (params: {
    q?: string;
    category?: string;
    device_id?: string;
  }) => {
    if (!client) return;
    try {
      await client.downloadAuditLogsCSV(params);
      pushToast('已导出审计日志 CSV 文件', 'success');
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '导出 CSV 失败', 'error');
    }
  };

  // Revoke object URL when screenshot modal closes
  useEffect(() => {
    return () => {
      if (screenshotUrl) URL.revokeObjectURL(screenshotUrl);
    };
  }, [screenshotUrl]);

  const handleConnect = async (baseUrl: string, token: string) => {
    setAuthLoading(true);
    setAuthError(null);
    const probe = new CloudApiClient(baseUrl, token);
    try {
      const data = await probe.getOverview();
      sessionStorage.setItem(STORAGE_TOKEN_KEY, token);
      if (baseUrl) localStorage.setItem(STORAGE_BASE_URL_KEY, baseUrl);
      else localStorage.removeItem(STORAGE_BASE_URL_KEY);
      setApiBaseUrl(baseUrl);
      setAdminToken(token);
      setOverview(data);
    } catch (err) {
      setAuthError(
        err instanceof Error ? err.message : '连接后端失败，请确认 Go 服务已启动。',
      );
    } finally {
      setAuthLoading(false);
    }
  };

  const handleSignOut = () => {
    sessionStorage.removeItem(STORAGE_TOKEN_KEY);
    setAdminToken('');
    setOverview(null);
    setAuthError(null);
  };

  const handleCopy = async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      pushToast(`已复制${label}`, 'success');
    } catch {
      pushToast(`复制${label}失败，请手动选中复制`, 'warning');
    }
  };

  const handleInspectConfig = async (device: DeviceSummary) => {
    if (!client) return;
    setConfigModalDevice(device);
    setConfigData(null);
    setConfigRevisions([]);
    setConfigTab('readonly');
    setRevealSecrets(false);
    setSensPin('');
    setSensMqttPwd('');
    setSensRestKey('');
    setSensBasicPwd('');
    setShowSensInputs(false);
    setSaveProfileOpen(false);
    setSaveProfileName(`${getDeviceDisplayName(device)} 标准模板`);
    setSaveProfileIncludeSecrets(false);
    setSaveProfileBind(true);
    setConfigLoading(true);
    try {
      const [res, revRes] = await Promise.all([
        client.getDeviceConfig(device.device_id, false),
        client.getDeviceConfigRevisions(device.device_id).catch(() => ({
          device_id: device.device_id,
          revisions: [],
        })),
      ]);
      setConfigData(res);
      setConfigRevisions(revRes.revisions || []);
      setConfigEditorText(JSON.stringify(res.config ?? {}, null, 2));
    } catch (err) {
      setConfigModalDevice(null);
      pushToast(err instanceof Error ? err.message : '获取配置失败', 'error');
    } finally {
      setConfigLoading(false);
    }
  };

  const handleRemediateDrift = async (device: DeviceSummary) => {
    if (!client) return;
    setBusyAction('remediate-drift');
    try {
      const res = await client.remediateDeviceDrift(device.device_id);
      setConfigModalDevice(null);
      pushToast(
        res.ws_notified
          ? `已通过 WebSocket 实时唤醒 ${getDeviceDisplayName(device)} 执行强制纠偏（v${res.config_version}）`
          : `已为 ${getDeviceDisplayName(device)} 排队强制纠偏（v${res.config_version}），下次心跳将恢复模板配置`,
        'success',
      );
      await loadOverview(client, { silent: true });
    } catch (err) {
      setConfigModalDevice(null);
      pushToast(err instanceof Error ? err.message : '强制纠偏失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  const handleSaveDeviceAsProfile = async (
    deviceId: string,
    payload: {
      name: string;
      description?: string;
      include_sensitive_config: boolean;
      bind_to_device: boolean;
    },
  ) => {
    if (!client) return;
    setBusyAction('fleet');
    try {
      const created = await client.saveDeviceAsProfile(deviceId, payload);
      setConfigModalDevice(null);
      setSaveProfileOpen(false);
      pushToast(
        `已生成配置模板「${created.name}」${created.bound_to_device ? '，并立即启用云端托管与漂移保护' : ''}`,
        'success',
      );
      await loadOverview(client, { silent: true });
    } catch (err) {
      setConfigModalDevice(null);
      pushToast(err instanceof Error ? err.message : '反向生成模板失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  const handleRequestRollbackRevision = (
    device: DeviceSummary,
    rev: ConfigRevisionItem,
  ) => {
    if (!client) return;
    setConfigModalDevice(null);
    setConfirmState({
      title: '确认回滚设备配置',
      message: `确定将设备 ${getDeviceDisplayName(device)} 回滚到历史快照 #${rev.id}（v${rev.config_version} · ${formatClock(rev.created_at)}）吗？设备将在下次心跳应用该版本。`,
      confirmLabel: '确认回滚',
      danger: false,
      onConfirm: async () => {
        const res = await client.rollbackDeviceConfigRevision(device.device_id, rev.id);
        setConfirmState(null);
        pushToast(
          res.ws_notified
            ? `已通过 WebSocket 实时唤醒设备回滚至快照 #${rev.id}（v${res.config_version}）`
            : `已排队回滚至快照 #${rev.id}（目标配置 v${res.config_version}），等待设备下次心跳生效`,
          'success',
        );
        await loadOverview(client, { silent: true });
      },
    });
  };

  const handleToggleRevealSecrets = async () => {
    if (!client || !configModalDevice) return;
    const next = !revealSecrets;
    setRevealSecrets(next);
    if (next && !configData?.sensitive_config) {
      try {
        const res = await client.getDeviceConfig(configModalDevice.device_id, true);
        setConfigData(res);
      } catch (err) {
        setRevealSecrets(false);
        pushToast(err instanceof Error ? err.message : '解密敏感配置失败', 'error');
      }
    }
  };

  const handlePushSensitiveConfig = async () => {
    if (!client || !configModalDevice) return;
    const sensitive: SensitiveConfig = {};
    if (sensPin.trim()) sensitive.pin = sensPin.trim();
    if (sensMqttPwd !== '') sensitive.mqttPassword = sensMqttPwd;
    if (sensRestKey !== '') sensitive.restApiKey = sensRestKey;
    if (sensBasicPwd !== '') sensitive.httpBasicAuthPassword = sensBasicPwd;

    if (Object.keys(sensitive).length === 0) {
      pushToast('请至少填写一项要更新的敏感凭据（例如新 PIN）', 'warning');
      return;
    }

    setBusyAction('push-config');
    try {
      const res = await client.pushDeviceConfig(configModalDevice.device_id, {
        sensitive_config: sensitive,
      });
      setConfigModalDevice(null);
      pushToast(
        res.ws_notified
          ? `已加密并实时唤醒设备下发敏感凭据（v${res.config_version}）`
          : `已加密排队单次敏感配置下发（v${res.config_version}），等待设备下次心跳拉取`,
        'success',
      );
      await loadOverview(client, { silent: true });
    } catch (err) {
      setConfigModalDevice(null);
      pushToast(err instanceof Error ? err.message : '敏感配置下发失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  const handlePushOneShotConfig = async () => {
    if (!client || !configModalDevice) return;
    let parsed: Record<string, unknown>;
    try {
      const val = JSON.parse(configEditorText);
      if (!val || typeof val !== 'object' || Array.isArray(val)) {
        throw new Error('配置必须是一个 JSON 对象');
      }
      parsed = val as Record<string, unknown>;
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'JSON 格式有误', 'error');
      return;
    }

    setBusyAction('push-config');
    try {
      const res = await client.pushDeviceConfig(configModalDevice.device_id, {
        config: parsed,
      });
      setConfigModalDevice(null);
      const convHint =
        res.converted_flat_keys && res.converted_flat_keys > 0
          ? `（已自动将 ${res.converted_flat_keys} 项扁平/备份键转换为云端嵌套格式）`
          : '';
      pushToast(
        res.ws_notified
          ? `已通过 WebSocket 实时唤醒设备拉取配置 v${res.config_version}${convHint}`
          : `已排队单次配置下发 v${res.config_version}${convHint}，平板将在下次心跳拉取生效`,
        'success',
      );
      await loadOverview(client, { silent: true });
    } catch (err) {
      setConfigModalDevice(null);
      pushToast(err instanceof Error ? err.message : '下发配置失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  const handleViewScreenshot = async (device: DeviceSummary) => {
    if (!client) return;
    if (screenshotUrl) URL.revokeObjectURL(screenshotUrl);
    setScreenshotUrl(null);
    setScreenshotModalDevice(device);
    setScreenshotLoading(true);
    try {
      const blobUrl = await client.fetchScreenshotBlobUrl(device.device_id);
      setScreenshotUrl(blobUrl);
    } catch (err) {
      setScreenshotModalDevice(null);
      pushToast(err instanceof Error ? err.message : '获取截图失败', 'error');
    } finally {
      setScreenshotLoading(false);
    }
  };

  const handleRequestScreenshot = async (device: DeviceSummary) => {
    if (!client) return;
    try {
      await client.queueCommand({
        device_id: device.device_id,
        type: 'screenshot',
        params: {},
      });
      pushToast('已下发截屏指令，设备下次心跳后将自动回传画面', 'success');
      await loadOverview(client, { silent: true });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '截屏指令下发失败', 'error');
    }
  };

  const handleForceUnenroll = (device: DeviceSummary) => {
    if (!client) return;
    setConfirmState({
      title: '确认强制解绑设备',
      message: `设备 ${device.device_info?.model || device.device_id.slice(0, 8)} 将在下次心跳时收到 force_unenroll 通知并清除云端绑定凭证。`,
      confirmLabel: '确认强制解绑',
      danger: true,
      onConfirm: async () => {
        await client.forceUnenrollDevice(device.device_id);
        setConfirmState(null);
        pushToast('已排队强制解绑指令', 'warning');
        await loadOverview(client, { silent: true });
      },
    });
  };

  const handleDeleteDevice = (device: DeviceSummary) => {
    if (!client) return;
    setConfirmState({
      title: '删除设备记录',
      message: `将从本地 SQLite 数据库移除设备 ${device.device_info?.model || device.device_id.slice(0, 8)} 及其关联截图与历史记录，此操作不可恢复。`,
      confirmLabel: '永久删除',
      danger: true,
      onConfirm: async () => {
        await client.deleteDevice(device.device_id);
        setConfirmState(null);
        pushToast('已删除设备记录', 'success');
        await loadOverview(client, { silent: true });
      },
    });
  };

  const handleUploadApk = async (file: File) => {
    if (!client) return;
    setBusyAction('upload-apk');
    try {
      const info = await client.uploadApk(file);
      pushToast(`已上传安装包 ${info.filename}`, 'success');
      await loadOverview(client, { silent: true });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'APK 上传失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  const handleDeleteApk = async (filename: string) => {
    if (!client) return;
    setConfirmState({
      title: '删除安装包',
      message: `确定从本地安装包库删除 ${filename} 吗？尚未完成下载的设备将无法继续拉取此文件。`,
      confirmLabel: '删除安装包',
      danger: true,
      onConfirm: async () => {
        await client.deleteApk(filename);
        setConfirmState(null);
        pushToast(`已删除 ${filename}`, 'success');
        await loadOverview(client, { silent: true });
      },
    });
  };

  const handleQueueUpdate = async (payload: {
    device_id: string;
    package_name: string;
    version_name?: string;
    apk_filename?: string;
    download_url?: string;
  }) => {
    if (!client) return;
    setBusyAction('queue-ota');
    try {
      const res = await client.queueUpdate(payload);
      if (res.warning) {
        pushToast(`已入队 ${res.queued} 台设备（注意：当前地址为 HTTP，客户端需 HTTPS 才能安装）`, 'warning');
      } else if (res.ws_notified && res.ws_notified > 0) {
        pushToast(`已向 ${res.queued} 台设备推送静默更新（${res.ws_notified} 台已通过 WebSocket 实时唤醒）`, 'success');
      } else {
        pushToast(`已向 ${res.queued} 台设备推送静默更新任务`, 'success');
      }
      await loadOverview(client, { silent: true });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '推送更新失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  const handleCreateToken = async (payload: {
    reusable: boolean;
    ttl_hours?: number;
    never_expires?: boolean;
    note?: string;
  }): Promise<EnrollmentToken | null> => {
    if (!client) return null;
    setBusyAction('create-token');
    try {
      const rec = await client.createToken(payload);
      pushToast('已生成新的设备注册令牌', 'success');
      await loadOverview(client, { silent: true });
      return rec;
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '生成令牌失败', 'error');
      return null;
    } finally {
      setBusyAction(null);
    }
  };

  const handleDeleteToken = async (token: string) => {
    if (!client) return;
    try {
      await client.deleteToken(token);
      pushToast('已撤销注册令牌', 'success');
      await loadOverview(client, { silent: true });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '撤销令牌失败', 'error');
    }
  };

  const handleSendCommand = async (payload: {
    device_id: string;
    type: string;
    params: Record<string, unknown>;
  }) => {
    if (!client) return;
    setBusyAction('send-cmd');
    try {
      const res = await client.queueCommand(payload);
      pushToast(
        res.ws_notified && res.ws_notified > 0
          ? `已向 ${res.queued} 台设备下发 ${payload.type}（${res.ws_notified} 台已通过 WebSocket 实时唤醒）`
          : `已向 ${res.queued} 台设备下发 ${payload.type} 指令`,
        'success',
      );
      await loadOverview(client, { silent: true });
    } catch (err) {
      pushToast(err instanceof Error ? err.message : '指令下发失败', 'error');
    } finally {
      setBusyAction(null);
    }
  };

  if (!adminToken || (!overview && !authLoading)) {
    return (
      <>
        <SignInView
          initialBaseUrl={apiBaseUrl}
          loading={authLoading}
          error={authError}
          onConnect={handleConnect}
        />
        <ToastRegion toasts={toasts} onDismiss={dismissToast} />
      </>
    );
  }

  const devices = overview?.devices ?? [];
  const groups = overview?.groups ?? [];
  const profiles = overview?.profiles ?? [];
  const activeDevices = devices.filter((d) => !d.unenrolled_at);
  const onlineCount = activeDevices.filter((d) => d.online).length;
  const wsDeviceCount = activeDevices.filter((d) => d.ws_connected).length;
  const managedCount = activeDevices.filter((d) => d.effective_sync_mode === 'managed').length;
  const driftedCount = activeDevices.filter((d) => d.config_drifted).length;
  const pendingTotal = activeDevices.reduce((sum, d) => sum + d.pending_commands, 0);
  const apks = overview?.apks ?? [];
  const tokens = overview?.tokens ?? [];
  const history = overview?.history ?? [];
  const publicBaseUrl = overview?.public_base_url || window.location.origin;
  const httpsReady = Boolean(overview?.https_ready);

  return (
    <div className="app-frame">
      <aside className="sidebar" aria-label="主导航">
        <div className="sidebar__brand">
          <span className="brand-mark" aria-hidden="true">
            FK
          </span>
          <div>
            <div className="sidebar__org">{overview?.organization_name || 'Open FreeKiosk Cloud'}</div>
            <div className="sidebar__stack">Go · GORM · Laravel Go</div>
          </div>
        </div>

        <nav className="sidebar__nav">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            const isCurrent = section === item.id;
            return (
              <button
                key={item.id}
                type="button"
                className={isCurrent ? 'nav-item is-current' : 'nav-item'}
                aria-current={isCurrent ? 'page' : undefined}
                onClick={() => setSection(item.id)}
              >
                <Icon size={17} aria-hidden="true" />
                <span>{item.label}</span>
              </button>
            );
          })}
        </nav>

        <div className="sidebar__footer">
          <div className="sidebar__endpoint">
            <span className="sidebar__endpoint-label">公网 / 代理地址</span>
            <code className="sidebar__endpoint-url" title={publicBaseUrl}>
              {publicBaseUrl}
            </code>
          </div>
          <button type="button" className="btn btn--ghost btn--block" onClick={handleSignOut}>
            <LogOut size={15} aria-hidden="true" />
            退出登录
          </button>
        </div>
      </aside>

      <div className="workspace">
        <header className="topbar">
          <div className="topbar__title-group">
            <h1 className="topbar__title">
              {NAV_ITEMS.find((n) => n.id === section)?.label}
            </h1>
            <span className="topbar__time tabular">
              同步于 {formatClock(overview?.server_time)}
            </span>
          </div>

          <div className="topbar__actions">
            {adminWsState === 'connected' ? (
              <span
                className="status-badge status-badge--online"
                title={`已连接 /admin/ws 实时推送；当前 ${wsDeviceCount} 台设备处于 WebSocket 实时通道`}
              >
                <span className="ws-dot" aria-hidden="true" />
                WS 实时推送
              </span>
            ) : adminWsState === 'reconnecting' || adminWsState === 'connecting' ? (
              <span className="status-badge status-badge--warn">
                <Zap size={13} aria-hidden="true" />
                WS 重连中…
              </span>
            ) : (
              <span className="status-badge status-badge--muted">HTTP 轮询</span>
            )}
            {httpsReady ? (
              <span className="status-badge status-badge--online">
                <ShieldCheck size={14} aria-hidden="true" />
                HTTPS 就绪
              </span>
            ) : (
              <span className="status-badge status-badge--warn">
                <TriangleAlert size={14} aria-hidden="true" />
                HTTP 模式（OTA 需 HTTPS）
              </span>
            )}
            <button
              type="button"
              className="btn btn--secondary btn--sm"
              onClick={() => client && void loadOverview(client)}
              disabled={refreshing}
            >
              <RefreshCw
                size={14}
                className={refreshing ? 'is-spinning' : undefined}
                aria-hidden="true"
              />
              刷新
            </button>
          </div>
        </header>

        <section className="ledger-strip" aria-label="集群运行概览">
          <div className="ledger-cell">
            <span className="ledger-cell__label">在线设备</span>
            <strong className="ledger-cell__value tabular">
              {onlineCount} <span className="ledger-cell__sub">/ {activeDevices.length} 台{wsDeviceCount > 0 ? ` · ${wsDeviceCount} 台 WS` : ''}</span>
            </strong>
          </div>
          <div className="ledger-cell">
            <span className="ledger-cell__label">安装包库存</span>
            <strong className="ledger-cell__value tabular">
              {apks.length} <span className="ledger-cell__sub">个 APK</span>
            </strong>
          </div>
          <div className="ledger-cell">
            <span className="ledger-cell__label">待拉取任务</span>
            <strong className="ledger-cell__value tabular">
              {pendingTotal} <span className="ledger-cell__sub">项</span>
            </strong>
          </div>
          <div className="ledger-cell ledger-cell--accent">
            <span className="ledger-cell__label">云端托管与漂移</span>
            <strong className="ledger-cell__value">
              <code>{groups.length} 分组 · {profiles.length} 模板</code>
              <span className="ledger-cell__sub">
                {' '}
                {driftedCount > 0
                  ? `${managedCount} 台托管 · ${driftedCount} 台配置漂移`
                  : managedCount > 0
                    ? `${managedCount} 台托管 · 配置全部一致`
                    : `${activeDevices.length} 台未绑定模板`}
              </span>
            </strong>
          </div>
        </section>

        <main className="workspace__main">
          {section === 'overview' ? (
            <div className="section-stack">
              <section className="panel-card" aria-labelledby="devices-heading">
                <div className="panel-card__head">
                  <div>
                    <h2 id="devices-heading">已注册平板设备 ({devices.length})</h2>
                    <p>
                      {adminWsState === 'connected'
                        ? '已通过 /admin/ws 实时同步设备上线、心跳、配置漂移与指令回执。'
                        : '每 5 秒自动同步设备心跳、电量、网络与配置版本状态。'}
                    </p>
                  </div>
                  <div className="panel-card__actions">
                    <button
                      type="button"
                      className="btn btn--secondary btn--sm"
                      onClick={() => setSection('tokens')}
                    >
                      新增设备令牌
                    </button>
                    <button
                      type="button"
                      className="btn btn--primary btn--sm"
                      onClick={() => setSection('ota')}
                    >
                      推送静默更新
                    </button>
                  </div>
                </div>
                <DevicesTable
                  devices={devices}
                  groups={groups}
                  onEditDevice={handleOpenEditDevice}
                  onInspectTelemetry={handleOpenTelemetry}
                  onInspectConfig={handleInspectConfig}
                  onRemediateDrift={(dev) => void handleRemediateDrift(dev)}
                  onViewScreenshot={handleViewScreenshot}
                  onRequestScreenshot={handleRequestScreenshot}
                  onForceUnenroll={handleForceUnenroll}
                  onDeleteDevice={handleDeleteDevice}
                  onGoToTokens={() => setSection('tokens')}
                />
              </section>

              <section className="panel-card" aria-labelledby="recent-history-heading">
                <div className="panel-card__head">
                  <div>
                    <h2 id="recent-history-heading">最近执行记录</h2>
                    <p>展示最近 10 条静默安装与远程指令状态。</p>
                  </div>
                  <button
                    type="button"
                    className="btn btn--ghost btn--sm"
                    onClick={() => setSection('history')}
                  >
                    查看全部与审计日志
                  </button>
                </div>
                <HistoryTable
                  items={history}
                  devices={devices}
                  compact
                  onViewScreenshot={handleViewScreenshot}
                />
              </section>
            </div>
          ) : null}

          {section === 'groups' ? (
            <GroupsProfilesPanel
              devices={devices}
              groups={groups}
              profiles={profiles}
              busy={busyAction === 'fleet'}
              onCreateGroup={handleCreateGroup}
              onUpdateGroup={handleUpdateGroup}
              onDeleteGroup={handleDeleteGroup}
              onCreateProfile={handleCreateProfile}
              onUpdateProfile={handleUpdateProfile}
              onDeleteProfile={handleDeleteProfile}
              onSaveDeviceAsProfile={handleSaveDeviceAsProfile}
              onTargetGroupOta={(gid) => {
                setPreselectedOtaTarget(`group:${gid}`);
                setSection('ota');
              }}
              onTargetGroupCommand={(gid) => {
                setPreselectedCmdTarget(`group:${gid}`);
                setSection('commands');
              }}
            />
          ) : null}

          {section === 'ota' ? (
            <OtaPushPanel
              devices={devices}
              groups={groups}
              apks={apks}
              publicBaseUrl={publicBaseUrl}
              httpsReady={httpsReady}
              preselectedApk={preselectedApk}
              preselectedTarget={preselectedOtaTarget}
              submitting={busyAction === 'queue-ota'}
              onSubmit={handleQueueUpdate}
              onGoToApks={() => setSection('apks')}
            />
          ) : null}

          {section === 'apks' ? (
            <ApkLibraryPanel
              apks={apks}
              uploading={busyAction === 'upload-apk'}
              onUpload={handleUploadApk}
              onDelete={handleDeleteApk}
              onUseForOta={(filename) => {
                setPreselectedApk(filename);
                setSection('ota');
              }}
              onCopy={handleCopy}
            />
          ) : null}

          {section === 'tokens' ? (
            <div className="section-stack">
              <ProvisioningQrCard
                apks={apks}
                tokens={tokens}
                busy={busyAction === 'qr'}
                onGenerate={handleGenerateQr}
                onCopy={handleCopy}
                onGoToApks={() => setSection('apks')}
              />
              <TokensAdbPanel
                tokens={tokens}
                publicBaseUrl={publicBaseUrl}
                creating={busyAction === 'create-token'}
                onCreateToken={handleCreateToken}
                onDeleteToken={handleDeleteToken}
                onCopy={handleCopy}
              />
            </div>
          ) : null}

          {section === 'commands' ? (
            <CommandsPanel
              devices={devices}
              groups={groups}
              preselectedTarget={preselectedCmdTarget}
              submitting={busyAction === 'send-cmd'}
              onSendCommand={handleSendCommand}
            />
          ) : null}

          {section === 'alerts' ? (
            <AlertsPanel
              rules={alertsData?.rules ?? DEFAULT_ALERT_RULES}
              channels={alertsData?.channels ?? []}
              events={alertsData?.events ?? []}
              loading={alertsLoading}
              busy={busyAction === 'alerts'}
              onSaveRules={handleSaveAlertRules}
              onCreateChannel={handleCreateAlertChannel}
              onToggleChannel={handleToggleAlertChannel}
              onTestChannel={handleTestAlertChannel}
              onDeleteChannel={handleDeleteAlertChannel}
              onEvaluateNow={handleEvaluateAlertsNow}
            />
          ) : null}

          {section === 'history' ? (
            <section className="panel-card" aria-labelledby="all-history-heading">
              <div className="panel-card__head">
                <div>
                  <h2 id="all-history-heading">执行记录与全量审计日志</h2>
                  <p>切换查看 OTA / 远程指令回执，或按关键词与分类检索完整活动日志并导出 CSV。</p>
                </div>
                <div className="segmented-control" role="tablist" aria-label="日志视图">
                  <button
                    type="button"
                    role="tab"
                    aria-selected={historyTab === 'tasks'}
                    className={historyTab === 'tasks' ? 'segmented-control__item is-active' : 'segmented-control__item'}
                    onClick={() => setHistoryTab('tasks')}
                  >
                    OTA 与指令回执
                  </button>
                  <button
                    type="button"
                    role="tab"
                    aria-selected={historyTab === 'audit'}
                    className={historyTab === 'audit' ? 'segmented-control__item is-active' : 'segmented-control__item'}
                    onClick={() => setHistoryTab('audit')}
                  >
                    审计日志 &amp; CSV 导出
                  </button>
                </div>
              </div>
              {historyTab === 'tasks' ? (
                <HistoryTable
                  items={history}
                  devices={devices}
                  onViewScreenshot={handleViewScreenshot}
                />
              ) : (
                <AuditLogsPanel
                  devices={devices}
                  logs={auditLogs}
                  loading={auditLoading}
                  onQuery={handleQueryAuditLogs}
                  onExportCsv={handleExportAuditCsv}
                />
              )}
            </section>
          ) : null}
        </main>
      </div>

      {/* Device Group / Profile / SyncMode Assignment Modal */}
      <ModalDialog
        open={Boolean(editDeviceModal)}
        title={
          editDeviceModal
            ? `设备分组与同步策略 · ${getDeviceDisplayName(editDeviceModal)}`
            : '设备分组与同步策略'
        }
        subtitle="可为单台设备指定别名、归属分组、直绑配置模板，以及独立覆盖同步策略（保留 ADB vs 云端托管）。"
        onClose={() => setEditDeviceModal(null)}
        footer={
          <div className="modal-footer-right">
            <button
              type="button"
              className="btn btn--ghost"
              onClick={() => setEditDeviceModal(null)}
            >
              取消
            </button>
            <button
              type="button"
              className="btn btn--primary"
              disabled={busyAction === 'edit-device'}
              onClick={() => void handleSaveEditDevice()}
            >
              {busyAction === 'edit-device' ? '正在保存...' : '保存设置'}
            </button>
          </div>
        }
      >
        <div className="stack-form">
          <div className="field">
            <label htmlFor="ed-name">自定义设备别名（可选）</label>
            <span id="ed-name-hint" className="field__hint">
              留空则自动显示上报的厂商与型号
            </span>
            <input
              id="ed-name"
              type="text"
              value={editDevName}
              onChange={(e) => setEditDevName(e.target.value)}
              placeholder="例如：3 号实验台联想平板"
              aria-describedby="ed-name-hint"
            />
          </div>

          <div className="field">
            <label htmlFor="ed-group">所属分组</label>
            <select
              id="ed-group"
              value={editDevGroupId}
              onChange={(e) => setEditDevGroupId(e.target.value)}
            >
              <option value="">不分配分组</option>
              {groups.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.name} ({g.sync_mode === 'managed' ? '云端托管' : '仅监控'})
                </option>
              ))}
            </select>
          </div>

          <div className="field">
            <label htmlFor="ed-sync">设备级配置同步策略</label>
            <span id="ed-sync-hint" className="field__hint">
              绑定配置模板后默认开启云端托管与漂移自动纠偏；如需暂停配置下发可手动设为「仅监控」
            </span>
            <select
              id="ed-sync"
              value={editDevSyncMode}
              onChange={(e) => setEditDevSyncMode(e.target.value as SyncMode)}
              aria-describedby="ed-sync-hint"
            >
              <option value="inherit">自动继承（绑定模板或所在分组托管时自动启用漂移保护）</option>
              <option value="managed">云端托管 + 漂移自动纠偏（强制 sync_action: apply）</option>
              <option value="monitor_only">仅监控 + 静默 OTA（强制 sync_action: none，关闭配置同步）</option>
            </select>
          </div>

          <div className="field">
            <label htmlFor="ed-profile">直绑配置模板（可选，优先级高于分组模板）</label>
            <select
              id="ed-profile"
              value={editDevProfileId}
              onChange={(e) => setEditDevProfileId(e.target.value)}
            >
              <option value="">不直绑（使用所属分组模板）</option>
              {profiles.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name} (v{p.version})
                </option>
              ))}
            </select>
          </div>
        </div>
      </ModalDialog>

      {/* Device Telemetry & Capabilities Inspector Modal */}
      <ModalDialog
        open={Boolean(telemetryModalDevice)}
        wide
        title={
          telemetryModalDevice
            ? `设备遥测详情 · ${
                telemetryModalDevice.telemetry?.system?.model ||
                telemetryModalDevice.device_info?.model ||
                telemetryModalDevice.device_id.slice(0, 8)
              }`
            : '设备遥测详情'
        }
        subtitle="完整对齐 FreeKiosk CloudSyncService 心跳上报字段（系统、网络、显示、应用能力与离线缓存）。"
        onClose={() => setTelemetryModalDevice(null)}
        footer={
          <div className="modal-footer-right">
            <button
              type="button"
              className="btn btn--primary"
              onClick={() => setTelemetryModalDevice(null)}
            >
              关闭
            </button>
          </div>
        }
      >
        {telemetryModalDevice
          ? (() => {
              const t = telemetryModalDevice.telemetry || {};
              const sys = t.system || {};
              const net = t.network || {};
              const app = t.app || {};
              const disp = t.display || {};
              const bat = t.battery;
              const caps = Array.isArray(app.capabilities)
                ? app.capabilities
                : Array.isArray(telemetryModalDevice.device_info?.capabilities)
                  ? telemetryModalDevice.device_info.capabilities
                  : [];
              const mc = sys.media_cache;
              const tzOffset = formatUtcOffset(sys.utc_offset_minutes);

              return (
                <div className="section-stack">
                  <div className="telemetry-grid">
                    <div className="telemetry-card">
                      <h3>系统与硬件</h3>
                      <dl className="kv-list">
                        <div>
                          <dt>形态</dt>
                          <dd>{(sys.form_factor || telemetryModalDevice.device_info?.form_factor || 'tablet') === 'tv' ? 'Android TV' : '平板 / Tablet'}</dd>
                        </div>
                        <div>
                          <dt>Android ID</dt>
                          <dd><code>{sys.android_id || telemetryModalDevice.device_info?.android_id || '—'}</code></dd>
                        </div>
                        <div>
                          <dt>硬件序列号 (Serial)</dt>
                          <dd>
                            <code>
                              {sys.serial_number ||
                                telemetryModalDevice.serial_number ||
                                telemetryModalDevice.device_info?.serial_number ||
                                '—（需 Device Owner）'}
                            </code>
                          </dd>
                        </div>
                        <div>
                          <dt>IMEI / MEID</dt>
                          <dd>
                            <code>
                              {sys.imei ||
                                telemetryModalDevice.imei ||
                                '—（需 SIM + Device Owner）'}
                            </code>
                          </dd>
                        </div>
                        <div>
                          <dt>FreeKiosk / OS</dt>
                          <dd className="tabular">
                            v{sys.app_version || telemetryModalDevice.device_info?.app_version || '—'} · Android {sys.android_version || telemetryModalDevice.device_info?.android_version || '—'}
                          </dd>
                        </div>
                        <div>
                          <dt>剩余存储 / 内存</dt>
                          <dd className="tabular">
                            {typeof sys.free_storage_mb === 'number' ? `${sys.free_storage_mb} MB` : '—'} / {typeof sys.free_memory_mb === 'number' ? `${sys.free_memory_mb} MB` : '—'}
                          </dd>
                        </div>
                        <div>
                          <dt>已运行时长</dt>
                          <dd className="tabular">{formatUptime(sys.uptime_seconds ?? sys.uptime)}</dd>
                        </div>
                        <div>
                          <dt>设备时区</dt>
                          <dd>{[sys.timezone, tzOffset].filter(Boolean).join(' ') || '—'}</dd>
                        </div>
                      </dl>
                    </div>

                    <div className="telemetry-card">
                      <h3>网络与显示</h3>
                      <dl className="kv-list">
                        <div>
                          <dt>Wi-Fi</dt>
                          <dd>
                            {net.wifi_ssid || net.ssid || '—'}
                            {typeof net.wifi_signal_dbm === 'number' ? ` (${net.wifi_signal_dbm} dBm)` : ''}
                          </dd>
                        </div>
                        <div>
                          <dt>IP / 以太网</dt>
                          <dd>
                            <code>{net.ip_address || '—'}</code> · {net.ethernet_connected ? '有线已连' : '非有线'}
                          </dd>
                        </div>
                        <div>
                          <dt>蜂窝网络</dt>
                          <dd>
                            {net.cellular_connected
                              ? `${[net.cellular_carrier, net.cellular_network_type].filter(Boolean).join(' ') || '已连接'}${typeof net.cellular_signal_dbm === 'number' ? ` (${net.cellular_signal_dbm} dBm)` : ''}`
                              : '未连接'}
                          </dd>
                        </div>
                        <div>
                          <dt>飞行模式</dt>
                          <dd>{net.airplane_mode ? '已开启' : '关闭'}</dd>
                        </div>
                        <div>
                          <dt>屏幕 / 亮度</dt>
                          <dd className="tabular">
                            {typeof disp.screen_on === 'boolean' ? (disp.screen_on ? '亮屏' : '息屏') : '—'}
                            {typeof disp.brightness === 'number' ? ` · ${disp.brightness}%` : ''}
                          </dd>
                        </div>
                        <div>
                          <dt>电池</dt>
                          <dd className="tabular">
                            {typeof bat?.level === 'number'
                              ? `${bat.level}%${bat.charging ? '（充电中）' : ''}`
                              : '无电池 / 外接供电'}
                          </dd>
                        </div>
                      </dl>
                    </div>
                  </div>

                  <div className="telemetry-card">
                    <h3>运行态与实时能力集 ({caps.length})</h3>
                    <dl className="kv-list kv-list--inline">
                      <div>
                        <dt>Device Owner</dt>
                        <dd>{app.device_owner ? '是' : '否'}</dd>
                      </div>
                      <div>
                        <dt>Kiosk 锁定</dt>
                        <dd>{app.kiosk_mode ? '已启用' : '未启用'}</dd>
                      </div>
                      <div>
                        <dt>当前 URL</dt>
                        <dd><code>{app.current_url || '—'}</code></dd>
                      </div>
                      <div>
                        <dt>标牌播放列表版本</dt>
                        <dd><code>{sys.signage_playlist_version !== undefined ? (sys.signage_playlist_version || 'none') : '未启用'}</code></dd>
                      </div>
                    </dl>
                    {caps.length > 0 ? (
                      <div className="cap-tags">
                        {caps.map((cap) => (
                          <code key={cap} className="mono-chip">{cap}</code>
                        ))}
                      </div>
                    ) : (
                      <p className="cell-sub">暂无上报的能力标识。</p>
                    )}
                  </div>

                  <TelemetryCharts
                    samples={telemetrySamples}
                    hours={telemetryHours}
                    loading={telemetryLoading}
                    isTv={(sys.form_factor || telemetryModalDevice.device_info?.form_factor) === 'tv'}
                    onChangeHours={(h) => {
                      setTelemetryHours(h);
                      void loadTelemetryHistory(telemetryModalDevice.device_id, h);
                    }}
                  />

                  {mc ? (
                    <div className="telemetry-card">
                      <h3>离线媒体缓存 (media_cache)</h3>
                      <dl className="kv-list kv-list--inline">
                        <div>
                          <dt>状态</dt>
                          <dd>{mc.enabled ? '已开启' : '已关闭'}</dd>
                        </div>
                        <div>
                          <dt>缓存进度</dt>
                          <dd className="tabular">{mc.cached} / {mc.wanted} 个文件</dd>
                        </div>
                        <div>
                          <dt>占用空间</dt>
                          <dd className="tabular">{formatBytes(mc.bytes)}（断点续传 {formatBytes(mc.partial_bytes)}）</dd>
                        </div>
                        <div>
                          <dt>最近检查</dt>
                          <dd>{formatClock(mc.last_check_at)}{mc.error ? ` · 错误码 ${mc.error}` : ''}</dd>
                        </div>
                      </dl>
                    </div>
                  ) : null}
                </div>
              );
            })()
          : null}
      </ModalDialog>

      {/* Device Config Inspection, Drift Diff, Revision History & Encrypted Secrets Modal */}
      <ModalDialog
        open={Boolean(configModalDevice)}
        wide
        title={
          configModalDevice
            ? `设备配置、漂移与历史 · ${getDeviceDisplayName(configModalDevice)}`
            : '设备配置、漂移与历史'
        }
        subtitle="支持查看漂移差异与强制纠偏、将当前配置一键反向另存为模板、浏览字段级变更历史并一键回滚。"
        onClose={() => setConfigModalDevice(null)}
        footer={
          <div className="modal-footer-row">
            <div className="segmented-control segmented-control--quad" role="tablist" aria-label="配置模式">
              <button
                type="button"
                role="tab"
                aria-selected={configTab === 'readonly'}
                className={configTab === 'readonly' ? 'segmented-control__item is-active' : 'segmented-control__item'}
                onClick={() => setConfigTab('readonly')}
              >
                快照与漂移{configData?.config_drifted ? ` (${configData.drift_count})` : ''}
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={configTab === 'history'}
                className={configTab === 'history' ? 'segmented-control__item is-active' : 'segmented-control__item'}
                disabled={configLoading}
                onClick={() => setConfigTab('history')}
              >
                变更历史 ({configRevisions.length})
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={configTab === 'sensitive'}
                className={configTab === 'sensitive' ? 'segmented-control__item is-active' : 'segmented-control__item'}
                disabled={configLoading || Boolean(configModalDevice?.unenrolled_at)}
                onClick={() => setConfigTab('sensitive')}
              >
                加密凭据 / 改 PIN
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={configTab === 'push'}
                className={configTab === 'push' ? 'segmented-control__item is-active' : 'segmented-control__item'}
                disabled={configLoading || Boolean(configModalDevice?.unenrolled_at)}
                onClick={() => setConfigTab('push')}
              >
                单次推送 JSON
              </button>
            </div>
            <div className="modal-footer-right">
              {configTab === 'sensitive' ? (
                <button
                  type="button"
                  className="btn btn--primary"
                  disabled={busyAction === 'push-config'}
                  onClick={handlePushSensitiveConfig}
                >
                  {busyAction === 'push-config' ? '正在加密排队...' : '下发敏感凭据'}
                </button>
              ) : null}
              {configTab === 'push' ? (
                <button
                  type="button"
                  className="btn btn--primary"
                  disabled={busyAction === 'push-config'}
                  onClick={handlePushOneShotConfig}
                >
                  {busyAction === 'push-config' ? '正在排队...' : '确认单次推送'}
                </button>
              ) : null}
              <button
                type="button"
                className="btn btn--ghost"
                onClick={() => setConfigModalDevice(null)}
              >
                关闭
              </button>
            </div>
          </div>
        }
      >
        {configLoading ? (
          <p className="cell-sub">正在读取设备配置快照与变更历史...</p>
        ) : configTab === 'history' ? (
          <div className="section-stack">
            <div className="inline-callout">
              <span>
                每次设备配置发生变化（本地修改、模板同步、自动纠偏或回滚）都会自动去重归档，最多保留最近 50 条快照。展开任意节点查看字段级变更 Diff。
              </span>
            </div>

            {configRevisions.length === 0 ? (
              <div className="empty-state empty-state--compact">
                <History size={22} aria-hidden="true" />
                <p>暂无配置历史快照，设备完成首次带配置心跳后会自动生成基线。</p>
              </div>
            ) : (
              <div className="revision-accordion">
                {configRevisions.map((rev, idx) => {
                  const meta = REVISION_SOURCE_META[rev.source] ?? {
                    label: rev.source,
                    cls: 'status-badge--muted',
                  };
                  const isCurrent = idx === 0;
                  return (
                    <details
                      key={rev.id}
                      className="revision-details"
                      open={idx === 0}
                    >
                      <summary className="revision-summary">
                        <span className="revision-summary__main">
                          <code className="mono-chip">#{rev.id} · v{rev.config_version}</code>
                          <span className={`status-badge ${meta.cls}`}>{meta.label}</span>
                          {isCurrent ? (
                            <span className="status-badge status-badge--online">当前生效</span>
                          ) : null}
                          <span className="revision-summary__title">{rev.summary}</span>
                        </span>
                        <span className="revision-summary__meta tabular">
                          {rev.diff.length > 0 ? `${rev.diff.length} 项字段变更` : '初始基线'} · {formatClock(rev.created_at)}
                        </span>
                      </summary>
                      <div className="revision-body">
                        {rev.diff.length > 0 ? (
                          <div className="diff-table-wrap">
                            <table className="diff-table">
                              <thead>
                                <tr>
                                  <th scope="col">配置字段路径</th>
                                  <th scope="col">变更前</th>
                                  <th scope="col">变更后</th>
                                </tr>
                              </thead>
                              <tbody>
                                {rev.diff.map((entry) => (
                                  <tr key={entry.path}>
                                    <td>
                                      <code className="diff-path">{entry.path}</code>
                                    </td>
                                    <td>
                                      <code className="diff-val diff-val--before">
                                        {formatDiffVal(entry.before)}
                                      </code>
                                    </td>
                                    <td>
                                      <code className="diff-val diff-val--after">
                                        {formatDiffVal(entry.after)}
                                      </code>
                                    </td>
                                  </tr>
                                ))}
                              </tbody>
                            </table>
                          </div>
                        ) : (
                          <p className="cell-sub">这是该设备的初始配置基线快照，无前序差异。</p>
                        )}
                        <div className="revision-footer">
                          <code className="mono-chip">SHA-256: {rev.config_hash.slice(0, 12)}</code>
                          {!isCurrent && configModalDevice && !configModalDevice.unenrolled_at ? (
                            <button
                              type="button"
                              className="btn btn--secondary btn--sm"
                              onClick={() => handleRequestRollbackRevision(configModalDevice, rev)}
                            >
                              <RotateCcw size={13} aria-hidden="true" />
                              一键回滚到此版本
                            </button>
                          ) : null}
                        </div>
                      </div>
                    </details>
                  );
                })}
              </div>
            )}
          </div>
        ) : configTab === 'sensitive' ? (
          <div className="section-stack">
            <div className="inline-callout">
              <span>
                留空的字段不会改动设备原有值；只填写敏感凭据时，后端会自动回带设备最新普通配置，避免清空 ADB 或本机设置。
              </span>
              <button
                type="button"
                className="btn btn--ghost btn--sm"
                onClick={() => setShowSensInputs((v) => !v)}
              >
                {showSensInputs ? <EyeOff size={14} aria-hidden="true" /> : <Eye size={14} aria-hidden="true" />}
                {showSensInputs ? '隐藏明文' : '显示明文'}
              </button>
            </div>

            <div className="form-grid">
              <div className="field">
                <label htmlFor="sens-pin">远程重置管理 PIN（单向下发）</label>
                <span id="sens-pin-hint" className="field__hint">
                  客户端永不上报 PIN，仅支持从云端单向覆盖写入设备 Keystore
                </span>
                <input
                  id="sens-pin"
                  type={showSensInputs ? 'text' : 'password'}
                  value={sensPin}
                  onChange={(e) => setSensPin(e.target.value)}
                  autoComplete="new-password"
                  placeholder="留空则保持原 PIN"
                  aria-describedby="sens-pin-hint"
                  aria-invalid="false"
                />
              </div>

              <div className="field">
                <label htmlFor="sens-mqtt">MQTT 密码 (mqttPassword)</label>
                <span id="sens-mqtt-hint" className="field__hint">
                  当前上报：{configData?.sensitive_config_summary?.has_mqtt_password ? configData.sensitive_config_summary.mqtt_password_masked : '未设置'}
                </span>
                <input
                  id="sens-mqtt"
                  type={showSensInputs ? 'text' : 'password'}
                  value={sensMqttPwd}
                  onChange={(e) => setSensMqttPwd(e.target.value)}
                  autoComplete="new-password"
                  placeholder="留空则保持不变"
                  aria-describedby="sens-mqtt-hint"
                  aria-invalid="false"
                />
              </div>

              <div className="field">
                <label htmlFor="sens-rest">本地 REST API Key (restApiKey)</label>
                <span id="sens-rest-hint" className="field__hint">
                  当前上报：{configData?.sensitive_config_summary?.has_rest_api_key ? configData.sensitive_config_summary.rest_api_key_masked : '未设置'}
                </span>
                <input
                  id="sens-rest"
                  type={showSensInputs ? 'text' : 'password'}
                  value={sensRestKey}
                  onChange={(e) => setSensRestKey(e.target.value)}
                  autoComplete="new-password"
                  placeholder="留空则保持不变"
                  aria-describedby="sens-rest-hint"
                  aria-invalid="false"
                />
              </div>

              <div className="field">
                <label htmlFor="sens-basic">HTTP Basic Auth 密码 (httpBasicAuthPassword)</label>
                <span id="sens-basic-hint" className="field__hint">
                  当前上报：{configData?.sensitive_config_summary?.has_http_basic_auth_password ? configData.sensitive_config_summary.http_basic_auth_password_masked : '未设置'}
                </span>
                <input
                  id="sens-basic"
                  type={showSensInputs ? 'text' : 'password'}
                  value={sensBasicPwd}
                  onChange={(e) => setSensBasicPwd(e.target.value)}
                  autoComplete="new-password"
                  placeholder="留空则保持不变"
                  aria-describedby="sens-basic-hint"
                  aria-invalid="false"
                />
              </div>
            </div>
          </div>
        ) : configTab === 'push' ? (
          <div className="field">
            <label htmlFor="oneshot-config-json">单次覆盖配置 JSON</label>
            <span id="oneshot-config-hint" className="field__hint">
              同时兼容 FreeKiosk 云端嵌套 JSON（general/display/security/advanced）和本地备份/ADB 扁平 JSON（后端自动转换）。设备在下次 30 秒心跳拉取生效后自动恢复 sync_action: &quot;none&quot;。
            </span>
            <textarea
              id="oneshot-config-json"
              rows={14}
              className="code-textarea"
              value={configEditorText}
              onChange={(e) => setConfigEditorText(e.target.value)}
              aria-describedby="oneshot-config-hint"
            />
          </div>
        ) : (
          <div className="section-stack">
            <div className="meta-bar meta-bar--between">
              <div className="meta-bar">
                <span>配置版本：v{configData?.config_version ?? 0}</span>
                <span>上报时间：{formatClock(configData?.config_updated_at)}</span>
                {configData?.effective_profile_name ? (
                  <span className="status-badge status-badge--blue">
                    托管模板：{configData.effective_profile_name} (v{configData.effective_profile_version})
                  </span>
                ) : (
                  <span className="status-badge status-badge--muted">未绑定模板</span>
                )}
                {configData?.has_pending_sensitive_config ? (
                  <span className="status-badge status-badge--blue">有待下发的加密凭据</span>
                ) : null}
              </div>
              {configData?.config && configModalDevice ? (
                <button
                  type="button"
                  className="btn btn--secondary btn--sm"
                  onClick={() => setSaveProfileOpen((v) => !v)}
                >
                  <CopyPlus size={14} aria-hidden="true" />
                  {saveProfileOpen ? '收起保存表单' : '另存为配置模板'}
                </button>
              ) : null}
            </div>

            {saveProfileOpen && configModalDevice ? (
              <div className="telemetry-card">
                <h3>从当前设备配置反向生成模板</h3>
                <div className="stack-form">
                  <div className="field">
                    <label htmlFor="modal-save-prof-name">新模板名称</label>
                    <input
                      id="modal-save-prof-name"
                      type="text"
                      maxLength={120}
                      value={saveProfileName}
                      onChange={(e) => setSaveProfileName(e.target.value)}
                      placeholder="例如：实验室联想平板标准模板"
                    />
                  </div>
                  <div className="checkbox-grid">
                    <label className="checkbox-row">
                      <input
                        type="checkbox"
                        checked={saveProfileBind}
                        onChange={(e) => setSaveProfileBind(e.target.checked)}
                      />
                      <span>创建后立即绑定此设备并启用「云端托管 + 漂移保护」</span>
                    </label>
                    <label className="checkbox-row">
                      <input
                        type="checkbox"
                        checked={saveProfileIncludeSecrets}
                        onChange={(e) => setSaveProfileIncludeSecrets(e.target.checked)}
                      />
                      <span>同时复制加密敏感凭据（MQTT / REST Key）</span>
                    </label>
                  </div>
                  <div className="form-actions">
                    <button
                      type="button"
                      className="btn btn--primary btn--sm"
                      disabled={busyAction === 'fleet'}
                      onClick={() =>
                        void handleSaveDeviceAsProfile(configModalDevice.device_id, {
                          name: saveProfileName.trim(),
                          include_sensitive_config: saveProfileIncludeSecrets,
                          bind_to_device: saveProfileBind,
                        })
                      }
                    >
                      {busyAction === 'fleet' ? '正在生成...' : '确认另存为配置模板'}
                    </button>
                  </div>
                </div>
              </div>
            ) : null}

            {configData?.config_drifted && (configData.drift_items?.length ?? 0) > 0 ? (
              <div className="drift-banner" role="alert">
                <div className="drift-banner__head">
                  <div>
                    <strong>
                      <TriangleAlert size={15} aria-hidden="true" /> 检测到配置漂移（{configData.drift_count} 项差异）
                    </strong>
                    <p>
                      平板当前本地配置与托管模板「{configData.effective_profile_name}」不一致。云端托管模式会在心跳时自动纠偏，您也可手动立即强制恢复。
                    </p>
                  </div>
                  {configModalDevice && !configModalDevice.unenrolled_at ? (
                    <button
                      type="button"
                      className="btn btn--danger btn--sm"
                      disabled={busyAction === 'remediate-drift'}
                      onClick={() => void handleRemediateDrift(configModalDevice)}
                    >
                      <RotateCcw size={13} aria-hidden="true" />
                      {busyAction === 'remediate-drift' ? '正在排队...' : '立即强制纠偏'}
                    </button>
                  ) : null}
                </div>
                <div className="diff-table-wrap">
                  <table className="diff-table">
                    <thead>
                      <tr>
                        <th scope="col">漂移字段路径</th>
                        <th scope="col">模板期望值</th>
                        <th scope="col">设备当前值</th>
                      </tr>
                    </thead>
                    <tbody>
                      {configData.drift_items?.map((item) => (
                        <tr key={item.path}>
                          <td>
                            <code className="diff-path">{item.path}</code>
                          </td>
                          <td>
                            <code className="diff-val diff-val--expected">
                              {formatDiffVal(item.expected)}
                            </code>
                          </td>
                          <td>
                            <code className="diff-val diff-val--before">
                              {formatDiffVal(item.actual)}
                            </code>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            ) : null}

            <div className="telemetry-card">
              <div className="secret-head">
                <h3>已加密备份的敏感凭据 (AES-256-GCM)</h3>
                <button
                  type="button"
                  className="btn btn--ghost btn--sm"
                  onClick={() => void handleToggleRevealSecrets()}
                >
                  {revealSecrets ? <EyeOff size={14} aria-hidden="true" /> : <Eye size={14} aria-hidden="true" />}
                  {revealSecrets ? '隐藏明文' : '解密查看'}
                </button>
              </div>
              <dl className="kv-list kv-list--inline">
                <div>
                  <dt>MQTT 密码</dt>
                  <dd>
                    <code>
                      {revealSecrets
                        ? configData?.sensitive_config?.mqttPassword || '未设置'
                        : configData?.sensitive_config_summary?.mqtt_password_masked || '未设置'}
                    </code>
                  </dd>
                </div>
                <div>
                  <dt>REST API Key</dt>
                  <dd>
                    <code>
                      {revealSecrets
                        ? configData?.sensitive_config?.restApiKey || '未设置'
                        : configData?.sensitive_config_summary?.rest_api_key_masked || '未设置'}
                    </code>
                  </dd>
                </div>
                <div>
                  <dt>HTTP Basic Auth</dt>
                  <dd>
                    <code>
                      {revealSecrets
                        ? configData?.sensitive_config?.httpBasicAuthPassword || '未设置'
                        : configData?.sensitive_config_summary?.http_basic_auth_password_masked || '未设置'}
                    </code>
                  </dd>
                </div>
                <div>
                  <dt>管理 PIN</dt>
                  <dd className="cell-sub">设备永不上报（可在「加密凭据 / 改 PIN」中单向重置）</dd>
                </div>
              </dl>
            </div>

            <pre className="code-block code-block--tall">
              <code>
                {configData?.config
                  ? JSON.stringify(configData.config, null, 2)
                  : '设备尚未在心跳中上报配置内容。'}
              </code>
            </pre>
          </div>
        )}
      </ModalDialog>

      {/* Device Screenshot Preview Modal */}
      <ModalDialog
        open={Boolean(screenshotModalDevice)}
        wide
        title={
          screenshotModalDevice
            ? `远程截屏 · ${screenshotModalDevice.device_info?.model || screenshotModalDevice.device_id.slice(0, 8)}`
            : '远程截屏'
        }
        onClose={() => setScreenshotModalDevice(null)}
        footer={
          <div className="modal-footer-row">
            <button
              type="button"
              className="btn btn--secondary"
              disabled={!screenshotModalDevice || Boolean(screenshotModalDevice.unenrolled_at)}
              onClick={async () => {
                if (!screenshotModalDevice) return;
                const dev = screenshotModalDevice;
                setScreenshotModalDevice(null);
                await handleRequestScreenshot(dev);
              }}
            >
              重新请求截屏
            </button>
            <button
              type="button"
              className="btn btn--primary"
              onClick={() => setScreenshotModalDevice(null)}
            >
              关闭
            </button>
          </div>
        }
      >
        {screenshotLoading ? (
          <p className="cell-sub">正在加载最新屏幕截图...</p>
        ) : screenshotUrl ? (
          <div className="screenshot-frame">
            <img src={screenshotUrl} alt="设备当前画面截图" />
          </div>
        ) : (
          <p className="cell-sub">暂无可用截图。</p>
        )}
      </ModalDialog>

      {/* Confirmation Dialog */}
      <ModalDialog
        open={Boolean(confirmState)}
        title={confirmState?.title ?? '确认操作'}
        onClose={() => setConfirmState(null)}
        footer={
          <div className="modal-footer-right">
            <button
              type="button"
              className="btn btn--ghost"
              onClick={() => setConfirmState(null)}
            >
              取消
            </button>
            <button
              type="button"
              className={confirmState?.danger ? 'btn btn--danger' : 'btn btn--primary'}
              onClick={() => confirmState && void confirmState.onConfirm()}
            >
              {confirmState?.confirmLabel ?? '确认'}
            </button>
          </div>
        }
      >
        <p className="confirm-copy">{confirmState?.message}</p>
      </ModalDialog>

      <ToastRegion toasts={toasts} onDismiss={dismissToast} />
    </div>
  );
}
export default App;
