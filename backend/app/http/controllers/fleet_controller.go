package controllers

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/web"
	"gorm.io/gorm"

	"freekiosk-cloud/app/models"
	"freekiosk-cloud/app/services"
)

// ============================================================================
// Device Groups (/admin/groups)
// ============================================================================

// ListGroups handles GET /admin/groups
func ListGroups(r *web.Request) *web.Response {
	svc := services.From(r)
	return jsonRes(http.StatusOK, map[string]any{"groups": svc.ListGroups()})
}

// CreateGroup handles POST /admin/groups
func CreateGroup(r *web.Request) *web.Response {
	svc := services.From(r)
	var body struct {
		Name        string  `json:"name"`
		Description string  `json:"description"`
		ProfileID   *string `json:"profile_id"`
		SyncMode    string  `json:"sync_mode"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		return handleDecodeErr(err)
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		return jsonErr(http.StatusBadRequest, "Group name is required")
	}
	syncMode := strings.TrimSpace(body.SyncMode)
	if syncMode == "" {
		syncMode = services.SyncModeManaged
	}
	if err := services.ValidateSyncMode(syncMode, false); err != nil {
		return jsonErr(http.StatusBadRequest, err.Error())
	}

	var profID *string
	if body.ProfileID != nil && strings.TrimSpace(*body.ProfileID) != "" {
		id := strings.TrimSpace(*body.ProfileID)
		var count int64
		svc.DB.Model(&models.ConfigProfile{}).Where("id = ?", id).Count(&count)
		if count == 0 {
			return jsonErr(http.StatusNotFound, "Config profile not found")
		}
		profID = &id
	}

	now := time.Now().UTC()
	rec := models.DeviceGroup{
		ID:          uuid.NewString(),
		Name:        name,
		Description: strings.TrimSpace(body.Description),
		ProfileID:   profID,
		SyncMode:    syncMode,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := svc.DB.Create(&rec).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to create group")
	}
	svc.RecordAudit("admin", "group", "group.created", "", fmt.Sprintf("创建设备分组 %s（策略：%s）", rec.Name, rec.SyncMode), map[string]any{
		"group_id":   rec.ID,
		"sync_mode":  rec.SyncMode,
		"profile_id": rec.ProfileID,
	})
	return jsonRes(http.StatusCreated, rec)
}

// UpdateGroup handles PUT /admin/groups/{groupId}
func UpdateGroup(r *web.Request) *web.Response {
	svc := services.From(r)
	groupID := r.PathValue("groupId")

	var group models.DeviceGroup
	if err := svc.DB.First(&group, "id = ?", groupID).Error; err != nil {
		return jsonErr(http.StatusNotFound, "Group not found")
	}

	var body struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		ProfileID   *string `json:"profile_id"`
		SyncMode    *string `json:"sync_mode"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		return handleDecodeErr(err)
	}
	if body.Name != nil {
		trimmed := strings.TrimSpace(*body.Name)
		if trimmed == "" {
			return jsonErr(http.StatusBadRequest, "Group name cannot be empty")
		}
		group.Name = trimmed
	}
	if body.Description != nil {
		group.Description = strings.TrimSpace(*body.Description)
	}
	if body.SyncMode != nil {
		sm := strings.TrimSpace(*body.SyncMode)
		if err := services.ValidateSyncMode(sm, false); err != nil {
			return jsonErr(http.StatusBadRequest, err.Error())
		}
		group.SyncMode = sm
	}
	if body.ProfileID != nil {
		trimmed := strings.TrimSpace(*body.ProfileID)
		if trimmed == "" {
			group.ProfileID = nil
		} else {
			var count int64
			svc.DB.Model(&models.ConfigProfile{}).Where("id = ?", trimmed).Count(&count)
			if count == 0 {
				return jsonErr(http.StatusNotFound, "Config profile not found")
			}
			group.ProfileID = &trimmed
		}
	}

	group.UpdatedAt = time.Now().UTC()
	if err := svc.DB.Save(&group).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to update group")
	}
	svc.RecordAudit("admin", "group", "group.updated", "", fmt.Sprintf("更新设备分组 %s（策略：%s）", group.Name, group.SyncMode), map[string]any{
		"group_id":   group.ID,
		"sync_mode":  group.SyncMode,
		"profile_id": group.ProfileID,
	})
	return jsonRes(http.StatusOK, group)
}

// DeleteGroup handles DELETE /admin/groups/{groupId}
func DeleteGroup(r *web.Request) *web.Response {
	svc := services.From(r)
	groupID := r.PathValue("groupId")

	var group models.DeviceGroup
	if err := svc.DB.First(&group, "id = ?", groupID).Error; err != nil {
		return jsonErr(http.StatusNotFound, "Group not found")
	}

	_ = svc.DB.Transaction(func(tx *gorm.DB) error {
		tx.Model(&models.Device{}).Where("group_id = ?", groupID).Update("group_id", nil)
		tx.Delete(&models.DeviceGroup{}, "id = ?", groupID)
		return nil
	})
	svc.RecordAudit("admin", "group", "group.deleted", "", fmt.Sprintf("删除设备分组 %s", group.Name), map[string]any{"group_id": groupID})
	return jsonRes(http.StatusOK, map[string]any{"status": "deleted"})
}

// ============================================================================
// Config Profiles (/admin/profiles)
// ============================================================================

// ListProfiles handles GET /admin/profiles
func ListProfiles(r *web.Request) *web.Response {
	svc := services.From(r)
	return jsonRes(http.StatusOK, map[string]any{"profiles": svc.ListProfiles()})
}

// CreateProfile handles POST /admin/profiles
func CreateProfile(r *web.Request) *web.Response {
	svc := services.From(r)
	var body struct {
		Name            string         `json:"name"`
		Description     string         `json:"description"`
		Config          map[string]any `json:"config"`
		SensitiveConfig map[string]any `json:"sensitive_config"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		return handleDecodeErr(err)
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		return jsonErr(http.StatusBadRequest, "Profile name is required")
	}
	cfg := body.Config
	if cfg == nil {
		cfg = map[string]any{}
	} else {
		cfg, _ = services.NormalizeFreeKioskConfig(cfg)
	}
	sensEnc := ""
	cleanSens := sanitizeSensitiveConfig(body.SensitiveConfig, true)
	if len(cleanSens) > 0 {
		enc, err := svc.EncryptJSON(cleanSens)
		if err != nil {
			return jsonErr(http.StatusInternalServerError, "Failed to encrypt profile sensitive_config")
		}
		sensEnc = enc
	}

	now := time.Now().UTC()
	rec := models.ConfigProfile{
		ID:                 uuid.NewString(),
		Name:               name,
		Description:        strings.TrimSpace(body.Description),
		ConfigJSON:         services.EncodeJSON(cfg),
		SensitiveConfigEnc: sensEnc,
		Version:            1,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := svc.DB.Create(&rec).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to create config profile")
	}
	svc.RecordAudit("admin", "profile", "profile.created", "", fmt.Sprintf("创建配置模板 %s (v1)", rec.Name), map[string]any{
		"profile_id": rec.ID,
	})
	return jsonRes(http.StatusCreated, map[string]any{
		"id":                   rec.ID,
		"name":                 rec.Name,
		"description":          rec.Description,
		"version":              rec.Version,
		"config":               cfg,
		"has_sensitive_config": rec.SensitiveConfigEnc != "",
	})
}

// UpdateProfile handles PUT /admin/profiles/{profileId}
func UpdateProfile(r *web.Request) *web.Response {
	svc := services.From(r)
	profileID := r.PathValue("profileId")

	var prof models.ConfigProfile
	if err := svc.DB.First(&prof, "id = ?", profileID).Error; err != nil {
		return jsonErr(http.StatusNotFound, "Config profile not found")
	}

	var body struct {
		Name                 *string        `json:"name"`
		Description          *string        `json:"description"`
		Config               map[string]any `json:"config"`
		SensitiveConfig      map[string]any `json:"sensitive_config"`
		ClearSensitiveConfig bool           `json:"clear_sensitive_config"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		return handleDecodeErr(err)
	}

	if body.Name != nil {
		trimmed := strings.TrimSpace(*body.Name)
		if trimmed == "" {
			return jsonErr(http.StatusBadRequest, "Profile name cannot be empty")
		}
		prof.Name = trimmed
	}
	if body.Description != nil {
		prof.Description = strings.TrimSpace(*body.Description)
	}

	bumped := false
	if body.Config != nil {
		normalized, _ := services.NormalizeFreeKioskConfig(body.Config)
		prof.ConfigJSON = services.EncodeJSON(normalized)
		bumped = true
	}
	if body.ClearSensitiveConfig {
		prof.SensitiveConfigEnc = ""
		bumped = true
	} else if body.SensitiveConfig != nil {
		cleanSens := sanitizeSensitiveConfig(body.SensitiveConfig, true)
		if len(cleanSens) > 0 {
			enc, err := svc.EncryptJSON(cleanSens)
			if err != nil {
				return jsonErr(http.StatusInternalServerError, "Failed to encrypt profile sensitive_config")
			}
			prof.SensitiveConfigEnc = enc
			bumped = true
		}
	}
	if bumped {
		prof.Version++
	}
	prof.UpdatedAt = time.Now().UTC()

	if err := svc.DB.Save(&prof).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to update config profile")
	}
	if bumped {
		// Reset drift remediation retry limits so devices immediately pick up the new profile version
		_ = svc.DB.Model(&models.Device{}).Update("drift_remediation_attempts", 0).Error
		// Wake every connected managed device referencing this profile
		var allDevs []models.Device
		svc.DB.Where("unenrolled_at IS NULL").Find(&allDevs)
		for i := range allDevs {
			res := svc.ResolveDeviceSync(&allDevs[i])
			if res.EffectiveSyncMode == services.SyncModeManaged && res.Profile != nil && res.Profile.ID == prof.ID {
				svc.WSHub.NotifyDevice(allDevs[i].DeviceID, "sync_now", map[string]any{
					"reason":          "profile_update",
					"profile_id":      prof.ID,
					"profile_version": prof.Version,
				})
			}
		}
	}
	svc.RecordAudit("admin", "profile", "profile.updated", "", fmt.Sprintf("更新配置模板 %s (v%d)", prof.Name, prof.Version), map[string]any{
		"profile_id": prof.ID,
		"version":    prof.Version,
	})
	svc.WSHub.BroadcastAdmin("profile.updated", "", map[string]any{
		"profile_id": prof.ID,
		"version":    prof.Version,
	})
	return jsonRes(http.StatusOK, map[string]any{
		"id":                   prof.ID,
		"name":                 prof.Name,
		"description":          prof.Description,
		"version":              prof.Version,
		"config":               services.DecodeJSONMap(prof.ConfigJSON),
		"has_sensitive_config": prof.SensitiveConfigEnc != "",
	})
}

// DeleteProfile handles DELETE /admin/profiles/{profileId}
func DeleteProfile(r *web.Request) *web.Response {
	svc := services.From(r)
	profileID := r.PathValue("profileId")

	var prof models.ConfigProfile
	if err := svc.DB.First(&prof, "id = ?", profileID).Error; err != nil {
		return jsonErr(http.StatusNotFound, "Config profile not found")
	}

	_ = svc.DB.Transaction(func(tx *gorm.DB) error {
		tx.Model(&models.DeviceGroup{}).Where("profile_id = ?", profileID).Update("profile_id", nil)
		tx.Model(&models.Device{}).Where("profile_id = ?", profileID).Update("profile_id", nil)
		tx.Delete(&models.ConfigProfile{}, "id = ?", profileID)
		return nil
	})
	svc.RecordAudit("admin", "profile", "profile.deleted", "", fmt.Sprintf("删除配置模板 %s", prof.Name), map[string]any{"profile_id": profileID})
	return jsonRes(http.StatusOK, map[string]any{"status": "deleted"})
}

// ============================================================================
// Device Fleet Assignment & Telemetry History
// ============================================================================

// UpdateDeviceSettings handles PUT /admin/devices/{deviceId}
func UpdateDeviceSettings(r *web.Request) *web.Response {
	svc := services.From(r)
	deviceID := r.PathValue("deviceId")

	var dev models.Device
	if err := svc.DB.First(&dev, "device_id = ?", deviceID).Error; err != nil {
		return jsonErr(http.StatusNotFound, "Device not found")
	}

	var body struct {
		Name      *string `json:"name"`
		GroupID   *string `json:"group_id"`
		ProfileID *string `json:"profile_id"`
		SyncMode  *string `json:"sync_mode"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		return handleDecodeErr(err)
	}

	if body.Name != nil {
		dev.Name = strings.TrimSpace(*body.Name)
	}
	if body.GroupID != nil {
		trimmed := strings.TrimSpace(*body.GroupID)
		if trimmed == "" {
			dev.GroupID = nil
		} else {
			var count int64
			svc.DB.Model(&models.DeviceGroup{}).Where("id = ?", trimmed).Count(&count)
			if count == 0 {
				return jsonErr(http.StatusNotFound, "Group not found")
			}
			dev.GroupID = &trimmed
		}
	}
	if body.ProfileID != nil {
		trimmed := strings.TrimSpace(*body.ProfileID)
		if trimmed == "" {
			dev.ProfileID = nil
		} else {
			var count int64
			svc.DB.Model(&models.ConfigProfile{}).Where("id = ?", trimmed).Count(&count)
			if count == 0 {
				return jsonErr(http.StatusNotFound, "Config profile not found")
			}
			dev.ProfileID = &trimmed
		}
	}
	if body.SyncMode != nil {
		sm := strings.TrimSpace(*body.SyncMode)
		if err := services.ValidateSyncMode(sm, true); err != nil {
			return jsonErr(http.StatusBadRequest, err.Error())
		}
		dev.SyncMode = sm
	}

	dev.UpdatedAt = time.Now().UTC()
	if err := svc.DB.Save(&dev).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to update device")
	}
	svc.RecordAudit("admin", "device", "device.updated", dev.DeviceID, fmt.Sprintf("更新设备 %s 分组与同步策略（%s）", services.DeviceDisplayName(&dev), dev.SyncMode), map[string]any{
		"name":       dev.Name,
		"group_id":   dev.GroupID,
		"profile_id": dev.ProfileID,
		"sync_mode":  dev.SyncMode,
	})
	if res := svc.ResolveDeviceSync(&dev); res.EffectiveSyncMode == services.SyncModeManaged && res.Profile != nil {
		svc.WSHub.NotifyDevice(dev.DeviceID, "sync_now", map[string]any{
			"reason":     "device_assignment",
			"profile_id": res.Profile.ID,
		})
	}
	svc.WSHub.BroadcastAdmin("device.updated", dev.DeviceID, nil)
	return jsonRes(http.StatusOK, svc.SanitizeDeviceForAdmin(&dev))
}

// GetDeviceTelemetryHistory handles GET /admin/devices/{deviceId}/telemetry?hours=24
func GetDeviceTelemetryHistory(r *web.Request) *web.Response {
	svc := services.From(r)
	deviceID := r.PathValue("deviceId")

	hours := 24
	if raw := r.URL.Query().Get("hours"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 168 {
			hours = parsed
		}
	}
	cutoff := time.Now().UTC().Add(-time.Duration(hours) * time.Hour)

	var rows []models.TelemetrySnapshot
	svc.DB.Where("device_id = ? AND recorded_at >= ?", deviceID, cutoff).
		Order("recorded_at ASC").
		Limit(services.MaxTelemetryPerDevice).
		Find(&rows)

	type sampleDTO struct {
		RecordedAt      string `json:"recorded_at"`
		Online          bool   `json:"online"`
		BatteryLevel    *int   `json:"battery_level"`
		BatteryCharging *bool  `json:"battery_charging"`
		WifiSignalDbm   *int   `json:"wifi_signal_dbm"`
		FreeStorageMB   *int   `json:"free_storage_mb"`
		FreeMemoryMB    *int   `json:"free_memory_mb"`
		ScreenOn        *bool  `json:"screen_on"`
		NetworkType     string `json:"network_type"`
	}
	samples := make([]sampleDTO, 0, len(rows))
	for _, s := range rows {
		samples = append(samples, sampleDTO{
			RecordedAt:      services.FormatTime(s.RecordedAt),
			Online:          s.Online,
			BatteryLevel:    s.BatteryLevel,
			BatteryCharging: s.BatteryCharging,
			WifiSignalDbm:   s.WifiSignalDbm,
			FreeStorageMB:   s.FreeStorageMB,
			FreeMemoryMB:    s.FreeMemoryMB,
			ScreenOn:        s.ScreenOn,
			NetworkType:     s.NetworkType,
		})
	}
	return jsonRes(http.StatusOK, map[string]any{
		"device_id": deviceID,
		"hours":     hours,
		"samples":   samples,
	})
}

// ============================================================================
// Config Drift Remediation, Save Device as Profile, Revision Diff & Rollback
// ============================================================================

// ListDeviceConfigRevisions handles GET /admin/devices/{deviceId}/config/revisions
func ListDeviceConfigRevisions(r *web.Request) *web.Response {
	svc := services.From(r)
	deviceID := r.PathValue("deviceId")

	var rows []models.ConfigRevision
	svc.DB.Where("device_id = ?", deviceID).Order("id DESC").Limit(services.MaxConfigRevisionsPerDevice).Find(&rows)

	type revDTO struct {
		ID            uint                       `json:"id"`
		CreatedAt     string                     `json:"created_at"`
		Source        string                     `json:"source"`
		ConfigVersion int                        `json:"config_version"`
		ConfigHash    string                     `json:"config_hash"`
		Summary       string                     `json:"summary"`
		Diff          []services.ConfigDiffEntry `json:"diff"`
	}
	out := make([]revDTO, 0, len(rows))
	for _, row := range rows {
		diffs := make([]services.ConfigDiffEntry, 0)
		if strings.TrimSpace(row.DiffJSON) != "" {
			_ = json.Unmarshal([]byte(row.DiffJSON), &diffs)
		}
		out = append(out, revDTO{
			ID:            row.ID,
			CreatedAt:     services.FormatTime(row.CreatedAt),
			Source:        row.Source,
			ConfigVersion: row.ConfigVersion,
			ConfigHash:    row.ConfigHash,
			Summary:       row.Summary,
			Diff:          diffs,
		})
	}
	return jsonRes(http.StatusOK, map[string]any{
		"device_id": deviceID,
		"revisions": out,
	})
}

// RollbackDeviceConfigRevision handles POST /admin/devices/{deviceId}/config/revisions/{revisionId}/rollback
func RollbackDeviceConfigRevision(r *web.Request) *web.Response {
	svc := services.From(r)
	deviceID := r.PathValue("deviceId")
	revIDStr := r.PathValue("revisionId")
	revID, err := strconv.ParseUint(revIDStr, 10, 64)
	if err != nil {
		return jsonErr(http.StatusBadRequest, "Invalid revisionId")
	}

	var dev models.Device
	if err := svc.DB.First(&dev, "device_id = ?", deviceID).Error; err != nil || dev.UnenrolledAt != nil {
		return jsonErr(http.StatusNotFound, "Device not found")
	}

	var rev models.ConfigRevision
	if err := svc.DB.Where("id = ? AND device_id = ?", revID, deviceID).First(&rev).Error; err != nil {
		return jsonErr(http.StatusNotFound, "Config revision not found")
	}

	nextVer := dev.ConfigVersion + 1
	if dev.PendingConfigVersion >= nextVer {
		nextVer = dev.PendingConfigVersion + 1
	}
	now := time.Now().UTC()
	dev.PendingConfigJSON = rev.ConfigJSON
	dev.PendingConfigVersion = nextVer
	dev.DriftRemediationAttempts = 0
	dev.UpdatedAt = now
	if err := svc.DB.Save(&dev).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to queue rollback")
	}

	summary := fmt.Sprintf("配置回滚至快照 #%d (v%d → v%d)", rev.ID, rev.ConfigVersion, nextVer)
	_ = svc.DB.Create(&models.ConfigPush{
		ID:            uuid.NewString(),
		DeviceID:      dev.DeviceID,
		Kind:          "rollback",
		ConfigVersion: nextVer,
		Summary:       summary,
		Detail:        fmt.Sprintf("revision_id=%d · hash=%s", rev.ID, rev.ConfigHash[:12]),
		Status:        "pending",
		CreatedAt:     now,
	}).Error
	svc.RecordAudit("admin", "config", "config.rollback", dev.DeviceID, fmt.Sprintf("设备 %s %s", services.DeviceDisplayName(&dev), summary), map[string]any{
		"revision_id":    rev.ID,
		"config_version": nextVer,
	})
	wsNotified := svc.WSHub.NotifyDevice(dev.DeviceID, "sync_now", map[string]any{
		"reason":         "rollback",
		"config_version": nextVer,
		"revision_id":    rev.ID,
	})
	svc.WSHub.BroadcastAdmin("config.rollback", dev.DeviceID, map[string]any{
		"config_version": nextVer,
		"ws_notified":    wsNotified,
	})

	return jsonRes(http.StatusOK, map[string]any{
		"status":         "queued",
		"config_version": nextVer,
		"revision_id":    rev.ID,
		"ws_notified":    wsNotified,
	})
}

// RemediateDeviceDrift handles POST /admin/devices/{deviceId}/remediate-drift
func RemediateDeviceDrift(r *web.Request) *web.Response {
	svc := services.From(r)
	deviceID := r.PathValue("deviceId")

	var dev models.Device
	if err := svc.DB.First(&dev, "device_id = ?", deviceID).Error; err != nil || dev.UnenrolledAt != nil {
		return jsonErr(http.StatusNotFound, "Device not found")
	}

	resolved := svc.ResolveDeviceSync(&dev)
	if resolved.Profile == nil {
		return jsonErr(http.StatusBadRequest, "Device has no bound config profile to remediate against")
	}

	prof := resolved.Profile
	baseCfg, _ := services.NormalizeFreeKioskConfig(services.DecodeJSONMap(dev.ConfigJSON))
	profCfg, _ := services.NormalizeFreeKioskConfig(services.DecodeJSONMap(prof.ConfigJSON))
	mergedCfg := services.DeepMergeMap(baseCfg, profCfg)

	nextVer := dev.ConfigVersion + 1
	if dev.PendingConfigVersion >= nextVer {
		nextVer = dev.PendingConfigVersion + 1
	}
	now := time.Now().UTC()
	dev.PendingConfigJSON = services.EncodeJSON(mergedCfg)
	if prof.SensitiveConfigEnc != "" {
		dev.PendingSensitiveConfigEnc = prof.SensitiveConfigEnc
	}
	dev.PendingConfigVersion = nextVer
	dev.DriftRemediationAttempts = 0
	dev.UpdatedAt = now
	if err := svc.DB.Save(&dev).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to queue drift remediation")
	}

	summary := fmt.Sprintf("手动强制纠偏：模板 %s (v%d → 设备 v%d)", prof.Name, prof.Version, nextVer)
	_ = svc.DB.Create(&models.ConfigPush{
		ID:            uuid.NewString(),
		DeviceID:      dev.DeviceID,
		Kind:          "drift_remediation",
		ConfigVersion: nextVer,
		Summary:       summary,
		Detail:        fmt.Sprintf("profile_id=%s", prof.ID),
		Status:        "pending",
		CreatedAt:     now,
	}).Error
	svc.RecordAudit("admin", "config", "config.drift_remediated", dev.DeviceID, fmt.Sprintf("管理员对设备 %s 发起%s", services.DeviceDisplayName(&dev), summary), map[string]any{
		"profile_id":     prof.ID,
		"config_version": nextVer,
	})
	wsNotified := svc.WSHub.NotifyDevice(dev.DeviceID, "sync_now", map[string]any{
		"reason":         "drift_remediation",
		"config_version": nextVer,
	})
	svc.WSHub.BroadcastAdmin("config.drift_remediated", dev.DeviceID, map[string]any{
		"config_version": nextVer,
		"ws_notified":    wsNotified,
	})

	return jsonRes(http.StatusOK, map[string]any{
		"status":         "queued",
		"config_version": nextVer,
		"ws_notified":    wsNotified,
	})
}

// SaveDeviceAsProfile handles POST /admin/devices/{deviceId}/save-as-profile
// Clones a device's current normalized configuration (and optional encrypted secrets) into a new reusable ConfigProfile.
func SaveDeviceAsProfile(r *web.Request) *web.Response {
	svc := services.From(r)
	deviceID := r.PathValue("deviceId")

	var dev models.Device
	if err := svc.DB.First(&dev, "device_id = ?", deviceID).Error; err != nil {
		return jsonErr(http.StatusNotFound, "Device not found")
	}
	if strings.TrimSpace(dev.ConfigJSON) == "" {
		return jsonErr(http.StatusBadRequest, "Device has not reported a configuration snapshot yet")
	}

	var body struct {
		Name                   string `json:"name"`
		Description            string `json:"description"`
		IncludeSensitiveConfig bool   `json:"include_sensitive_config"`
		BindToDevice           bool   `json:"bind_to_device"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		return handleDecodeErr(err)
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = fmt.Sprintf("%s 克隆模板", services.DeviceDisplayName(&dev))
	}
	desc := strings.TrimSpace(body.Description)
	if desc == "" {
		desc = fmt.Sprintf("从设备 %s 当前配置 (v%d) 反向生成", services.DeviceDisplayName(&dev), dev.ConfigVersion)
	}

	normCfg, _ := services.NormalizeFreeKioskConfig(services.DecodeJSONMap(dev.ConfigJSON))
	sensEnc := ""
	if body.IncludeSensitiveConfig && dev.SensitiveConfigEnc != "" {
		sensEnc = dev.SensitiveConfigEnc
	}

	now := time.Now().UTC()
	prof := models.ConfigProfile{
		ID:                 uuid.NewString(),
		Name:               name,
		Description:        desc,
		ConfigJSON:         services.EncodeJSON(normCfg),
		SensitiveConfigEnc: sensEnc,
		Version:            1,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	err := svc.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&prof).Error; err != nil {
			return err
		}
		if body.BindToDevice {
			pid := prof.ID
			dev.ProfileID = &pid
			dev.SyncMode = services.SyncModeManaged
			dev.AppliedProfileID = prof.ID
			dev.AppliedProfileVersion = prof.Version
			dev.ConfigDrifted = false
			dev.DriftCount = 0
			dev.DriftSummaryJSON = "[]"
			dev.DriftRemediationAttempts = 0
			dev.UpdatedAt = now
			if err := tx.Save(&dev).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to save device config as profile")
	}

	svc.RecordAudit("admin", "profile", "profile.cloned_from_device", dev.DeviceID, fmt.Sprintf("从设备 %s 反向生成配置模板「%s」", services.DeviceDisplayName(&dev), prof.Name), map[string]any{
		"profile_id":     prof.ID,
		"bind_to_device": body.BindToDevice,
	})
	svc.WSHub.BroadcastAdmin("profile.created", dev.DeviceID, map[string]any{
		"profile_id": prof.ID,
	})

	return jsonRes(http.StatusCreated, map[string]any{
		"id":                   prof.ID,
		"name":                 prof.Name,
		"description":          prof.Description,
		"version":              prof.Version,
		"config":               normCfg,
		"has_sensitive_config": prof.SensitiveConfigEnc != "",
		"bound_to_device":      body.BindToDevice,
	})
}

// ============================================================================
// Android Device Owner Zero-Touch Provisioning QR (/admin/provisioning-qr)
// ============================================================================

// GenerateProvisioningQR handles POST /admin/provisioning-qr
func GenerateProvisioningQR(r *web.Request) *web.Response {
	svc := services.From(r)

	var body struct {
		ApkFilename       string         `json:"apk_filename"`
		ApkURL            string         `json:"apk_url"`
		SignatureChecksum string         `json:"signature_checksum"`
		PackageChecksum   string         `json:"package_checksum"`
		Token             string         `json:"token"`
		AutoCreateToken   bool           `json:"auto_create_token"`
		TokenReusable     bool           `json:"token_reusable"`
		TokenTTLHours     float64        `json:"token_ttl_hours"`
		TokenNote         string         `json:"token_note"`
		WifiSSID          string         `json:"wifi_ssid"`
		WifiPassword      string         `json:"wifi_password"`
		WifiSecurityType  string         `json:"wifi_security_type"` // WPA | WEP | NONE
		WifiHidden        bool           `json:"wifi_hidden"`
		SkipEncryption    *bool          `json:"skip_encryption"`
		LeaveSystemApps   *bool          `json:"leave_system_apps"`
		Locale            string         `json:"locale"`
		TimeZone          string         `json:"time_zone"`
		ExtraBundle       map[string]any `json:"extra_bundle"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		return handleDecodeErr(err)
	}

	baseURL := svc.ResolveBaseURL(r)
	ttlHours := body.TokenTTLHours
	if ttlHours <= 0 {
		ttlHours = 24
	}
	expiresAt := time.Now().UTC().Add(time.Duration(ttlHours * float64(time.Hour)))

	// 1. Resolve or auto-create enrollment token
	enrollToken := strings.TrimSpace(body.Token)
	if enrollToken == "" && body.AutoCreateToken {
		note := strings.TrimSpace(body.TokenNote)
		if note == "" {
			note = "Provisioning QR"
		}
		tok := models.EnrollmentToken{
			Token:     services.RandomHex(12),
			Reusable:  body.TokenReusable,
			Note:      note,
			UsedCount: 0,
			ExpiresAt: &expiresAt,
			CreatedAt: time.Now().UTC(),
		}
		if err := svc.DB.Create(&tok).Error; err != nil {
			return jsonErr(http.StatusInternalServerError, "Failed to auto-create enrollment token")
		}
		enrollToken = tok.Token
		svc.RecordAudit("admin", "token", "token.created", "", fmt.Sprintf("生成 Provisioning QR 注册令牌（%s）", note), map[string]any{"reusable": tok.Reusable})
	}
	if enrollToken == "" {
		return jsonErr(http.StatusBadRequest, "Provide an enrollment token or set auto_create_token=true")
	}

	// 2. Resolve APK download URL + checksum (package checksum auto-computed for stored APK!)
	var downloadURL string
	var checksumType string
	var checksum string
	warnings := make([]string, 0)

	if apkName := strings.TrimSpace(body.ApkFilename); apkName != "" {
		cleanName := filepath.Base(apkName)
		apkPath, err := svc.APKPath(cleanName)
		if err != nil {
			return jsonErr(http.StatusBadRequest, "Invalid apk_filename")
		}
		if _, err := os.Stat(apkPath); err != nil {
			return jsonErr(http.StatusNotFound, fmt.Sprintf("APK not found: %s", cleanName))
		}
		expStr, sig := svc.SignAPKDownloadParams(cleanName, expiresAt)
		downloadURL = fmt.Sprintf("%s/api/v1/apks/%s?exp=%s&sig=%s", baseURL, url.PathEscape(cleanName), expStr, sig)

		if sigHash := strings.TrimSpace(body.SignatureChecksum); sigHash != "" {
			checksumType = "signature"
			checksum = sigHash
		} else {
			pkgHash, err := services.ComputeAPKPackageChecksumURLSafe(apkPath)
			if err != nil {
				return jsonErr(http.StatusInternalServerError, "Failed to compute APK checksum")
			}
			checksumType = "package"
			checksum = pkgHash
		}
	} else if extURL := strings.TrimSpace(body.ApkURL); extURL != "" {
		if !strings.HasPrefix(strings.ToLower(extURL), "http://") && !strings.HasPrefix(strings.ToLower(extURL), "https://") {
			return jsonErr(http.StatusBadRequest, "apk_url must start with https:// or http://")
		}
		downloadURL = extURL
		if sigHash := strings.TrimSpace(body.SignatureChecksum); sigHash != "" {
			checksumType = "signature"
			checksum = sigHash
		} else if pkgHash := strings.TrimSpace(body.PackageChecksum); pkgHash != "" {
			checksumType = "package"
			checksum = pkgHash
		} else {
			return jsonErr(http.StatusBadRequest, "External apk_url requires either signature_checksum or package_checksum")
		}
	} else {
		return jsonErr(http.StatusBadRequest, "Provide either apk_filename or apk_url")
	}

	if !strings.HasPrefix(strings.ToLower(downloadURL), "https://") {
		warnings = append(warnings, "APK 下载链接当前为 HTTP；Android 9+ 零接触开机向导强烈建议使用 HTTPS，请配置 PUBLIC_BASE_URL=https://...")
	}
	if !strings.HasPrefix(strings.ToLower(baseURL), "https://") {
		warnings = append(warnings, "cloud_url 当前为 HTTP；设备注册后若要静默 OTA 更新仍需 HTTPS 地址。")
	}

	skipEnc := true
	if body.SkipEncryption != nil {
		skipEnc = *body.SkipEncryption
	}
	leaveSysApps := true
	if body.LeaveSystemApps != nil {
		leaveSysApps = *body.LeaveSystemApps
	}

	// Build Android Enterprise Device Owner QR payload
	adminExtras := map[string]any{
		"enroll_token": enrollToken,
		"cloud_url":    baseURL,
		"org_id":       svc.OrgName,
	}
	for k, v := range body.ExtraBundle {
		if k != "enroll_token" && k != "cloud_url" && k != "org_id" {
			adminExtras[k] = v
		}
	}

	qrPayload := map[string]any{
		"android.app.extra.PROVISIONING_DEVICE_ADMIN_COMPONENT_NAME":             "com.freekiosk/.DeviceAdminReceiver",
		"android.app.extra.PROVISIONING_DEVICE_ADMIN_PACKAGE_DOWNLOAD_LOCATION": downloadURL,
		"android.app.extra.PROVISIONING_LEAVE_ALL_SYSTEM_APPS_ENABLED":           leaveSysApps,
		"android.app.extra.PROVISIONING_SKIP_ENCRYPTION":                         skipEnc,
		"android.app.extra.PROVISIONING_ADMIN_EXTRAS_BUNDLE":                     adminExtras,
	}
	if checksumType == "signature" {
		qrPayload["android.app.extra.PROVISIONING_DEVICE_ADMIN_SIGNATURE_CHECKSUM"] = checksum
	} else {
		qrPayload["android.app.extra.PROVISIONING_DEVICE_ADMIN_PACKAGE_CHECKSUM"] = checksum
	}

	if ssid := strings.TrimSpace(body.WifiSSID); ssid != "" {
		qrPayload["android.app.extra.PROVISIONING_WIFI_SSID"] = ssid
		secType := strings.ToUpper(strings.TrimSpace(body.WifiSecurityType))
		if secType == "" {
			if body.WifiPassword != "" {
				secType = "WPA"
			} else {
				secType = "NONE"
			}
		}
		qrPayload["android.app.extra.PROVISIONING_WIFI_SECURITY_TYPE"] = secType
		if body.WifiPassword != "" && secType != "NONE" {
			qrPayload["android.app.extra.PROVISIONING_WIFI_PASSWORD"] = body.WifiPassword
		}
		if body.WifiHidden {
			qrPayload["android.app.extra.PROVISIONING_WIFI_HIDDEN"] = true
		}
	}
	if locale := strings.TrimSpace(body.Locale); locale != "" {
		qrPayload["android.app.extra.PROVISIONING_LOCALE"] = locale
	}
	if tz := strings.TrimSpace(body.TimeZone); tz != "" {
		qrPayload["android.app.extra.PROVISIONING_TIME_ZONE"] = tz
	}

	qrJSONBytes, _ := json.Marshal(qrPayload)
	svc.RecordAudit("admin", "token", "provisioning_qr.generated", "", "生成零接触 Device Owner Provisioning QR", map[string]any{
		"checksum_type": checksumType,
		"has_wifi":      strings.TrimSpace(body.WifiSSID) != "",
	})

	return jsonRes(http.StatusOK, map[string]any{
		"qr_payload":    qrPayload,
		"qr_json":       string(qrJSONBytes),
		"download_url":  downloadURL,
		"checksum_type": checksumType,
		"checksum":      checksum,
		"token":         enrollToken,
		"expires_at":    services.FormatTime(expiresAt),
		"https_ready":   strings.HasPrefix(strings.ToLower(downloadURL), "https://"),
		"warnings":      warnings,
	})
}

// ============================================================================
// Alerts & Notification Channels (/admin/alerts/...)
// ============================================================================

// GetAlertsOverview handles GET /admin/alerts
func GetAlertsOverview(r *web.Request) *web.Response {
	svc := services.From(r)
	var events []models.AlertEvent
	svc.DB.Order("created_at DESC").Limit(100).Find(&events)
	if events == nil {
		events = make([]models.AlertEvent, 0)
	}
	return jsonRes(http.StatusOK, map[string]any{
		"rules":    svc.GetAlertRules(),
		"channels": svc.ListAlertChannels(),
		"events":   events,
	})
}

// UpdateAlertRules handles PUT /admin/alerts/rules
func UpdateAlertRules(r *web.Request) *web.Response {
	svc := services.From(r)
	var body services.AlertRules
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		return handleDecodeErr(err)
	}
	if err := svc.SaveAlertRules(body); err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to save alert rules")
	}
	saved := svc.GetAlertRules()
	svc.RecordAudit("admin", "alert", "alert.rules_updated", "", "更新告警规则阈值与冷却配置", saved)
	return jsonRes(http.StatusOK, saved)
}

// CreateAlertChannel handles POST /admin/alerts/channels
func CreateAlertChannel(r *web.Request) *web.Response {
	svc := services.From(r)
	var body struct {
		Name    string                      `json:"name"`
		Type    string                      `json:"type"`
		Enabled *bool                       `json:"enabled"`
		Config  services.AlertChannelConfig `json:"config"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		return handleDecodeErr(err)
	}
	name := strings.TrimSpace(body.Name)
	chType := strings.ToLower(strings.TrimSpace(body.Type))
	if name == "" {
		return jsonErr(http.StatusBadRequest, "Channel name is required")
	}
	if !services.AllowedAlertChannelTypes[chType] {
		return jsonErr(http.StatusBadRequest, fmt.Sprintf("Unsupported channel type: %s", chType))
	}
	if err := validateAlertChannelConfig(chType, body.Config); err != nil {
		return jsonErr(http.StatusBadRequest, err.Error())
	}

	enc, err := svc.EncryptJSON(body.Config)
	if err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to encrypt channel config")
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	now := time.Now().UTC()
	rec := models.AlertChannel{
		ID:        uuid.NewString(),
		Name:      name,
		Type:      chType,
		Enabled:   enabled,
		ConfigEnc: enc,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := svc.DB.Create(&rec).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to create alert channel")
	}
	svc.RecordAudit("admin", "alert", "alert.channel_created", "", fmt.Sprintf("创建告警通知通道 %s (%s)", rec.Name, rec.Type), map[string]any{"channel_id": rec.ID})
	return jsonRes(http.StatusCreated, rec)
}

// UpdateAlertChannel handles PUT /admin/alerts/channels/{channelId}
func UpdateAlertChannel(r *web.Request) *web.Response {
	svc := services.From(r)
	channelID := r.PathValue("channelId")

	var rec models.AlertChannel
	if err := svc.DB.First(&rec, "id = ?", channelID).Error; err != nil {
		return jsonErr(http.StatusNotFound, "Alert channel not found")
	}

	var body struct {
		Name    *string                      `json:"name"`
		Enabled *bool                        `json:"enabled"`
		Config  *services.AlertChannelConfig `json:"config"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		return handleDecodeErr(err)
	}
	if body.Name != nil && strings.TrimSpace(*body.Name) != "" {
		rec.Name = strings.TrimSpace(*body.Name)
	}
	if body.Enabled != nil {
		rec.Enabled = *body.Enabled
	}
	if body.Config != nil {
		// Preserve existing secret/token/smtp_password if omitted in edit payload
		prevMap, _ := svc.DecryptJSONMap(rec.ConfigEnc)
		merged := *body.Config
		if merged.Secret == "" {
			merged.Secret, _ = prevMap["secret"].(string)
		}
		if merged.Token == "" {
			merged.Token, _ = prevMap["token"].(string)
		}
		if merged.SMTPPassword == "" {
			merged.SMTPPassword, _ = prevMap["smtp_password"].(string)
		}
		if err := validateAlertChannelConfig(rec.Type, merged); err != nil {
			return jsonErr(http.StatusBadRequest, err.Error())
		}
		enc, err := svc.EncryptJSON(merged)
		if err != nil {
			return jsonErr(http.StatusInternalServerError, "Failed to encrypt channel config")
		}
		rec.ConfigEnc = enc
	}

	rec.UpdatedAt = time.Now().UTC()
	if err := svc.DB.Save(&rec).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to update alert channel")
	}
	return jsonRes(http.StatusOK, rec)
}

// DeleteAlertChannel handles DELETE /admin/alerts/channels/{channelId}
func DeleteAlertChannel(r *web.Request) *web.Response {
	svc := services.From(r)
	channelID := r.PathValue("channelId")
	svc.DB.Delete(&models.AlertChannel{}, "id = ?", channelID)
	svc.RecordAudit("admin", "alert", "alert.channel_deleted", "", "删除告警通知通道", map[string]any{"channel_id": channelID})
	return jsonRes(http.StatusOK, map[string]any{"status": "deleted"})
}

// TestAlertChannel handles POST /admin/alerts/channels/{channelId}/test
func TestAlertChannel(r *web.Request) *web.Response {
	svc := services.From(r)
	channelID := r.PathValue("channelId")
	if err := svc.TestAlertChannel(channelID); err != nil {
		return jsonErr(http.StatusBadGateway, fmt.Sprintf("测试发送失败: %v", err))
	}
	return jsonRes(http.StatusOK, map[string]any{"status": "sent"})
}

// EvaluateAlertsNow handles POST /admin/alerts/evaluate
func EvaluateAlertsNow(r *web.Request) *web.Response {
	svc := services.From(r)
	emitted := svc.EvaluateAlerts(time.Now().UTC())
	return jsonRes(http.StatusOK, map[string]any{
		"evaluated_at": services.FormatTime(time.Now().UTC()),
		"triggered":    len(emitted),
		"events":       emitted,
	})
}

func validateAlertChannelConfig(chType string, cfg services.AlertChannelConfig) error {
	if chType == "email" {
		if strings.TrimSpace(cfg.SMTPHost) == "" || strings.TrimSpace(cfg.From) == "" || strings.TrimSpace(cfg.To) == "" {
			return errors.New("Email channel requires smtp_host, from, and to")
		}
		return nil
	}
	u := strings.TrimSpace(cfg.URL)
	if !strings.HasPrefix(strings.ToLower(u), "http://") && !strings.HasPrefix(strings.ToLower(u), "https://") {
		return errors.New("Notification URL must start with http:// or https://")
	}
	return nil
}

// ============================================================================
// Audit Logs & CSV Export (/admin/audit-logs)
// ============================================================================

func buildAuditQuery(svc *services.CloudService, r *web.Request) *gorm.DB {
	q := svc.DB.Model(&models.AuditLog{})
	if cat := strings.TrimSpace(r.URL.Query().Get("category")); cat != "" && cat != "all" {
		q = q.Where("category = ?", cat)
	}
	if devID := strings.TrimSpace(r.URL.Query().Get("device_id")); devID != "" {
		q = q.Where("device_id = ?", devID)
	}
	if search := strings.TrimSpace(r.URL.Query().Get("q")); search != "" {
		like := "%" + search + "%"
		q = q.Where("summary LIKE ? OR action LIKE ? OR actor LIKE ? OR device_id LIKE ? OR detail_json LIKE ?", like, like, like, like, like)
	}
	if fromStr := strings.TrimSpace(r.URL.Query().Get("from")); fromStr != "" {
		if t, err := time.Parse(time.RFC3339, fromStr); err == nil {
			q = q.Where("created_at >= ?", t.UTC())
		}
	}
	if toStr := strings.TrimSpace(r.URL.Query().Get("to")); toStr != "" {
		if t, err := time.Parse(time.RFC3339, toStr); err == nil {
			q = q.Where("created_at <= ?", t.UTC())
		}
	}
	return q
}

// ListAuditLogs handles GET /admin/audit-logs
func ListAuditLogs(r *web.Request) *web.Response {
	svc := services.From(r)
	limit := 200
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 1000 {
			limit = n
		}
	}
	var rows []models.AuditLog
	buildAuditQuery(svc, r).Order("created_at DESC, id DESC").Limit(limit).Find(&rows)
	if rows == nil {
		rows = make([]models.AuditLog, 0)
	}
	return jsonRes(http.StatusOK, map[string]any{"logs": rows})
}

// ExportAuditLogsCSV handles GET /admin/audit-logs/export.csv
func ExportAuditLogsCSV(r *web.Request) *web.Response {
	svc := services.From(r)
	var rows []models.AuditLog
	buildAuditQuery(svc, r).Order("created_at DESC, id DESC").Limit(services.MaxAuditLogExportRows).Find(&rows)

	var buf bytes.Buffer
	// UTF-8 BOM so Excel opens Chinese characters cleanly
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"id", "created_at", "actor", "category", "action", "device_id", "summary", "detail"})
	for _, row := range rows {
		_ = w.Write([]string{
			strconv.FormatUint(uint64(row.ID), 10),
			services.FormatTime(row.CreatedAt),
			row.Actor,
			row.Category,
			row.Action,
			row.DeviceID,
			row.Summary,
			row.DetailJSON,
		})
	}
	w.Flush()

	filename := fmt.Sprintf("freekiosk-audit-logs-%s.csv", time.Now().UTC().Format("20060102-150405"))
	res := web.Text(buf.String()).
		WithStatus(http.StatusOK).
		WithHeader("Content-Type", "text/csv; charset=utf-8").
		WithHeader("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename)).
		WithHeader("Cache-Control", "no-store")
	return res
}

func handleDecodeErr(err error) *web.Response {
	var webErr *web.Error
	if errors.As(err, &webErr) {
		return jsonErr(webErr.Status, webErr.Message)
	}
	return jsonErr(http.StatusBadRequest, "Invalid JSON body")
}
