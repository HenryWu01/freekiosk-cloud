package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"freekiosk-cloud/app/models"
)

const (
	SyncModeInherit     = "inherit"
	SyncModeMonitorOnly = "monitor_only"
	SyncModeManaged     = "managed"

	TelemetrySampleInterval  = 60 * time.Second
	TelemetryRetention       = 7 * 24 * time.Hour
	MaxTelemetryPerDevice    = 2000
	MaxAuditLogExportRows    = 10_000
)

// GroupSummary enriches DeviceGroup with live member count and bound profile metadata.
type GroupSummary struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	ProfileID   *string `json:"profile_id"`
	ProfileName string  `json:"profile_name"`
	SyncMode    string  `json:"sync_mode"`
	DeviceCount int64   `json:"device_count"`
	OnlineCount int64   `json:"online_count"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

// ProfileSummary describes a reusable ConfigProfile for the Admin Console.
type ProfileSummary struct {
	ID                 string         `json:"id"`
	Name               string         `json:"name"`
	Description        string         `json:"description"`
	Version            int            `json:"version"`
	Config             map[string]any `json:"config"`
	HasSensitiveConfig bool           `json:"has_sensitive_config"`
	GroupCount         int64          `json:"group_count"`
	DeviceCount        int64          `json:"device_count"`
	CreatedAt          string         `json:"created_at"`
	UpdatedAt          string         `json:"updated_at"`
}

// EffectiveSyncResolution explains what sync policy and profile govern a device right now.
type EffectiveSyncResolution struct {
	EffectiveSyncMode string
	GroupName         string
	Profile           *models.ConfigProfile
	ProfileSource     string // "device" | "group" | ""
}

// ResolveDeviceSync determines effective SyncMode ("managed" | "monitor_only") and active ConfigProfile.
// Aligned with official FreeKiosk Cloud: binding a profile or managed group defaults to cloud-authoritative "managed"
// unless explicitly set to "monitor_only".
func (s *CloudService) ResolveDeviceSync(dev *models.Device) EffectiveSyncResolution {
	res := EffectiveSyncResolution{
		EffectiveSyncMode: SyncModeMonitorOnly,
	}

	var group *models.DeviceGroup
	if dev.GroupID != nil && *dev.GroupID != "" {
		var g models.DeviceGroup
		if err := s.DB.First(&g, "id = ?", *dev.GroupID).Error; err == nil {
			group = &g
			res.GroupName = g.Name
		}
	}

	var profileID string
	if dev.ProfileID != nil && *dev.ProfileID != "" {
		profileID = *dev.ProfileID
		res.ProfileSource = "device"
	} else if group != nil && group.ProfileID != nil && *group.ProfileID != "" {
		profileID = *group.ProfileID
		res.ProfileSource = "group"
	}

	if profileID != "" {
		var prof models.ConfigProfile
		if err := s.DB.First(&prof, "id = ?", profileID).Error; err == nil {
			res.Profile = &prof
		}
	}

	switch dev.SyncMode {
	case SyncModeManaged, SyncModeMonitorOnly:
		res.EffectiveSyncMode = dev.SyncMode
	default:
		if group != nil && (group.SyncMode == SyncModeManaged || group.SyncMode == SyncModeMonitorOnly) {
			res.EffectiveSyncMode = group.SyncMode
		} else if res.Profile != nil {
			res.EffectiveSyncMode = SyncModeManaged
		} else {
			res.EffectiveSyncMode = SyncModeMonitorOnly
		}
	}

	return res
}

// ListGroups returns all groups with device counts and bound profile names.
func (s *CloudService) ListGroups() []GroupSummary {
	var groups []models.DeviceGroup
	s.DB.Order("name ASC, created_at ASC").Find(&groups)

	profileNames := map[string]string{}
	var profiles []models.ConfigProfile
	s.DB.Select("id, name").Find(&profiles)
	for _, p := range profiles {
		profileNames[p.ID] = p.Name
	}

	cutoff := time.Now().UTC().Add(-OnlineThreshold)
	out := make([]GroupSummary, 0, len(groups))
	for _, g := range groups {
		var total, online int64
		s.DB.Model(&models.Device{}).Where("group_id = ? AND unenrolled_at IS NULL", g.ID).Count(&total)
		s.DB.Model(&models.Device{}).Where("group_id = ? AND unenrolled_at IS NULL AND last_seen_at > ?", g.ID, cutoff).Count(&online)

		pName := ""
		if g.ProfileID != nil {
			pName = profileNames[*g.ProfileID]
		}
		out = append(out, GroupSummary{
			ID:          g.ID,
			Name:        g.Name,
			Description: g.Description,
			ProfileID:   g.ProfileID,
			ProfileName: pName,
			SyncMode:    g.SyncMode,
			DeviceCount: total,
			OnlineCount: online,
			CreatedAt:   FormatTime(g.CreatedAt),
			UpdatedAt:   FormatTime(g.UpdatedAt),
		})
	}
	return out
}

// ListProfiles returns all config profiles with binding counts.
func (s *CloudService) ListProfiles() []ProfileSummary {
	var profiles []models.ConfigProfile
	s.DB.Order("updated_at DESC, name ASC").Find(&profiles)

	out := make([]ProfileSummary, 0, len(profiles))
	for _, p := range profiles {
		var gCount, dCount int64
		s.DB.Model(&models.DeviceGroup{}).Where("profile_id = ?", p.ID).Count(&gCount)
		s.DB.Model(&models.Device{}).Where("profile_id = ? AND unenrolled_at IS NULL", p.ID).Count(&dCount)
		out = append(out, ProfileSummary{
			ID:                 p.ID,
			Name:               p.Name,
			Description:        p.Description,
			Version:            p.Version,
			Config:             DecodeJSONMap(p.ConfigJSON),
			HasSensitiveConfig: p.SensitiveConfigEnc != "",
			GroupCount:         gCount,
			DeviceCount:        dCount,
			CreatedAt:          FormatTime(p.CreatedAt),
			UpdatedAt:          FormatTime(p.UpdatedAt),
		})
	}
	return out
}

// DeepMergeMap recursively merges overlay onto base without mutating either input.
func DeepMergeMap(base, overlay map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for k, ov := range overlay {
		if ovMap, ok := ov.(map[string]any); ok {
			if baseMap, ok := out[k].(map[string]any); ok {
				out[k] = DeepMergeMap(baseMap, ovMap)
				continue
			}
		}
		out[k] = ov
	}
	return out
}

// RecordAudit writes a structured audit event (best-effort, never blocks caller).
func (s *CloudService) RecordAudit(actor, category, action, deviceID, summary string, detail any) {
	detailStr := ""
	if detail != nil {
		if str, ok := detail.(string); ok {
			detailStr = str
		} else {
			detailStr = EncodeJSON(detail)
		}
	}
	rec := models.AuditLog{
		CreatedAt:  time.Now().UTC(),
		Actor:      actor,
		Category:   category,
		Action:     action,
		DeviceID:   deviceID,
		Summary:    truncateStr(summary, 250),
		DetailJSON: detailStr,
	}
	_ = s.DB.Create(&rec).Error
}

// RecordTelemetrySnapshot samples historical telemetry for a device (rate-limited per device unless key state changed).
func (s *CloudService) RecordTelemetrySnapshot(deviceID string, telemetry map[string]any, now time.Time) {
	if len(telemetry) == 0 {
		return
	}
	snap := extractTelemetrySnapshot(deviceID, telemetry, now)

	var last models.TelemetrySnapshot
	err := s.DB.Where("device_id = ?", deviceID).Order("recorded_at DESC").First(&last).Error
	if err == nil {
		stateChanged := last.Online != snap.Online ||
			last.NetworkType != snap.NetworkType ||
			!intPtrEqual(last.BatteryLevel, snap.BatteryLevel) ||
			!boolPtrEqual(last.BatteryCharging, snap.BatteryCharging) ||
			!boolPtrEqual(last.ScreenOn, snap.ScreenOn)
		if !stateChanged && now.Sub(last.RecordedAt) < TelemetrySampleInterval {
			return
		}
	}

	_ = s.DB.Create(&snap).Error

	// Periodic lightweight pruning of old snapshots (> 7 days)
	cutoff := now.Add(-TelemetryRetention)
	_ = s.DB.Where("device_id = ? AND recorded_at < ?", deviceID, cutoff).Delete(&models.TelemetrySnapshot{}).Error
}

func extractTelemetrySnapshot(deviceID string, telemetry map[string]any, now time.Time) models.TelemetrySnapshot {
	snap := models.TelemetrySnapshot{
		DeviceID:   deviceID,
		RecordedAt: now,
		Online:     true,
	}
	if bat, ok := telemetry["battery"].(map[string]any); ok {
		if lv, ok := toIntPtr(bat["level"]); ok {
			snap.BatteryLevel = lv
		}
		if ch, ok := bat["charging"].(bool); ok {
			snap.BatteryCharging = &ch
		}
	}
	if netMap, ok := telemetry["network"].(map[string]any); ok {
		if dbm, ok := toIntPtr(netMap["wifi_signal_dbm"]); ok {
			snap.WifiSignalDbm = dbm
		}
		if eth, _ := netMap["ethernet_connected"].(bool); eth {
			snap.NetworkType = "ethernet"
		} else if ssid, _ := netMap["wifi_ssid"].(string); ssid != "" {
			snap.NetworkType = "wifi"
		} else if cell, _ := netMap["cellular_connected"].(bool); cell {
			snap.NetworkType = "cellular"
		} else if ip, _ := netMap["ip_address"].(string); ip != "" {
			snap.NetworkType = "wifi"
		} else {
			snap.NetworkType = "offline"
		}
	}
	if disp, ok := telemetry["display"].(map[string]any); ok {
		if on, ok := disp["screen_on"].(bool); ok {
			snap.ScreenOn = &on
		}
	}
	if sys, ok := telemetry["system"].(map[string]any); ok {
		if st, ok := toIntPtr(sys["free_storage_mb"]); ok {
			snap.FreeStorageMB = st
		}
		if mem, ok := toIntPtr(sys["free_memory_mb"]); ok {
			snap.FreeMemoryMB = mem
		}
	}
	return snap
}

// SignAPKDownloadURL generates a time-limited HMAC-SHA256 signature for Android Setup Wizard QR provisioning downloads.
func (s *CloudService) SignAPKDownloadParams(filename string, expiresAt time.Time) (expStr string, sig string) {
	expStr = strconv.FormatInt(expiresAt.Unix(), 10)
	mac := hmac.New(sha256.New, s.encKey)
	mac.Write([]byte("apk-dl:" + filename + ":" + expStr))
	sig = hex.EncodeToString(mac.Sum(nil))
	return expStr, sig
}

// VerifyAPKDownloadSignature validates ?exp=<unix>&sig=<hmac> on GET /api/v1/apks/{filename}.
func (s *CloudService) VerifyAPKDownloadSignature(filename, expStr, sig string) bool {
	if filename == "" || expStr == "" || sig == "" {
		return false
	}
	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().UTC().Unix() > expUnix {
		return false
	}
	_, expected := s.SignAPKDownloadParams(filename, time.Unix(expUnix, 0).UTC())
	return SafeEqualHex(strings.ToLower(sig), expected)
}

// ComputeAPKPackageChecksumURLSafe computes the URL-safe Base64 (no padding) SHA-256 hash
// required by Android's EXTRA_PROVISIONING_DEVICE_ADMIN_PACKAGE_CHECKSUM.
func ComputeAPKPackageChecksumURLSafe(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil)), nil
}

// DeviceDisplayName returns the custom name or manufacturer/model or short device ID.
func DeviceDisplayName(dev *models.Device) string {
	if strings.TrimSpace(dev.Name) != "" {
		return strings.TrimSpace(dev.Name)
	}
	tel := DecodeJSONMap(dev.TelemetryJSON)
	info := DecodeJSONMap(dev.DeviceInfoJSON)
	sys, _ := tel["system"].(map[string]any)
	mfg := firstNonEmptyStr(sys["manufacturer"], info["manufacturer"])
	mdl := firstNonEmptyStr(sys["model"], info["model"])
	combined := strings.TrimSpace(strings.TrimSpace(mfg) + " " + strings.TrimSpace(mdl))
	if combined != "" {
		return combined
	}
	if len(dev.DeviceID) >= 8 {
		return dev.DeviceID[:8]
	}
	return dev.DeviceID
}

func firstNonEmptyStr(vals ...any) string {
	for _, v := range vals {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func toIntPtr(v any) (*int, bool) {
	switch n := v.(type) {
	case float64:
		i := int(n)
		return &i, true
	case int:
		i := n
		return &i, true
	case json.Number:
		if i64, err := n.Int64(); err == nil {
			i := int(i64)
			return &i, true
		}
	}
	return nil, false
}

func intPtrEqual(a, b *int) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func boolPtrEqual(a, b *bool) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func truncateStr(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen])
}

// ValidateSyncMode checks allowed sync_mode values.
func ValidateSyncMode(mode string, allowInherit bool) error {
	switch mode {
	case SyncModeMonitorOnly, SyncModeManaged:
		return nil
	case SyncModeInherit:
		if allowInherit {
			return nil
		}
	}
	return errors.New("sync_mode must be monitor_only, managed" + func() string {
		if allowInherit {
			return ", or inherit"
		}
		return ""
	}())
}

// FormatJSONPretty formats arbitrary map nicely when needed.
func FormatRuleLabel(ruleType string) string {
	switch ruleType {
	case "offline":
		return "设备离线"
	case "online_recovery":
		return "设备恢复上线"
	case "low_battery":
		return "低电量告警"
	case "low_storage":
		return "低存储空间告警"
	case "test":
		return "测试告警"
	default:
		return fmt.Sprintf("告警(%s)", ruleType)
	}
}
