package controllers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/web"
	"gorm.io/gorm"

	appmw "freekiosk-cloud/app/middleware"
	"freekiosk-cloud/app/models"
	"freekiosk-cloud/app/services"
)

func jsonRes(status int, payload any) *web.Response {
	return web.JSON(payload).WithStatus(status).WithHeader("Cache-Control", "no-store")
}

func jsonErr(status int, msg string) *web.Response {
	return jsonRes(status, map[string]any{"error": msg})
}

func decodeOptionalJSONBody(r *web.Request, dst any) error {
	if r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, services.MaxJSONBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > services.MaxJSONBytes {
		return &web.Error{Status: http.StatusRequestEntityTooLarge, Message: "Payload exceeds limit"}
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return &web.Error{Status: http.StatusBadRequest, Message: "Invalid JSON body"}
	}
	return nil
}

// Enroll handles POST /api/v1/devices/enroll/
func Enroll(r *web.Request) *web.Response {
	svc := services.From(r)

	var body struct {
		Token      string         `json:"token"`
		DeviceInfo map[string]any `json:"device_info"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		var webErr *web.Error
		if errors.As(err, &webErr) {
			return jsonErr(webErr.Status, webErr.Message)
		}
		return jsonErr(http.StatusBadRequest, "Invalid JSON body")
	}

	tokenVal := strings.TrimSpace(body.Token)
	if tokenVal == "" {
		return jsonErr(http.StatusUnauthorized, "Invalid enrollment token")
	}

	var tokenRec models.EnrollmentToken
	if err := svc.DB.First(&tokenRec, "token = ?", tokenVal).Error; err != nil {
		return jsonErr(http.StatusUnauthorized, "Invalid enrollment token")
	}

	now := time.Now().UTC()
	if tokenRec.ExpiresAt != nil && tokenRec.ExpiresAt.Before(now) {
		return jsonErr(http.StatusUnauthorized, "Enrollment token expired")
	}
	if !tokenRec.Reusable && tokenRec.UsedCount > 0 {
		return jsonErr(http.StatusUnauthorized, "Enrollment token already used")
	}

	deviceID := uuid.NewString()
	apiKey := services.RandomHex(32)
	infoMap := body.DeviceInfo
	if infoMap == nil {
		infoMap = map[string]any{}
	}

	err := svc.DB.Transaction(func(tx *gorm.DB) error {
		tokenRec.UsedCount++
		tokenRec.LastUsedAt = &now
		if err := tx.Save(&tokenRec).Error; err != nil {
			return err
		}

		dev := models.Device{
			DeviceID:       deviceID,
			APIKeyHash:     services.SHA256Hex(apiKey),
			DeviceInfoJSON: services.EncodeJSON(infoMap),
			TelemetryJSON:  "{}",
			LastSeenAt:     &now,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		return tx.Create(&dev).Error
	})
	if err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to enroll device")
	}

	svc.RecordAudit("device:"+deviceID, "device", "device.enrolled", deviceID, "新设备完成云端注册", infoMap)
	svc.WSHub.BroadcastAdmin("device.enrolled", deviceID, nil)

	return jsonRes(http.StatusOK, map[string]any{
		"device_id":         deviceID,
		"api_key":           apiKey,
		"organization_name": svc.OrgName,
	})
}

// Heartbeat handles POST /api/v1/devices/{deviceId}/heartbeat/
// Defaults to sync_action: "none" so local / ADB configuration is never overwritten.
func Heartbeat(r *web.Request) *web.Response {
	svc := services.From(r)
	dev := appmw.DeviceFrom(r)

	body := map[string]any{}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		var webErr *web.Error
		if errors.As(err, &webErr) {
			return jsonErr(webErr.Status, webErr.Message)
		}
		return jsonErr(http.StatusBadRequest, "Invalid JSON body")
	}

	now := time.Now().UTC()
	svc.NotifyOnlineRecovery(dev)
	dev.LastSeenAt = &now
	dev.LastOnlineState = "online"

	// Separate config metadata from telemetry fields
	telemetry := map[string]any{}
	for k, v := range body {
		switch k {
		case "config", "config_version", "config_updated_at", "sensitive_config":
			continue
		default:
			telemetry[k] = v
		}
	}
	if len(telemetry) > 0 {
		dev.TelemetryJSON = services.EncodeJSON(telemetry)
		svc.RecordTelemetrySnapshot(dev.DeviceID, telemetry, now)
	}
	var reportedNormCfg map[string]any
	hasFreshReportedCfg := false
	if cfgVal, ok := body["config"]; ok {
		if cfgMap, ok := cfgVal.(map[string]any); ok {
			dev.ConfigJSON = services.EncodeJSON(cfgMap)
			reportedNormCfg, _ = services.NormalizeFreeKioskConfig(cfgMap)
			hasFreshReportedCfg = len(reportedNormCfg) > 0
		}
	}
	baseStoredCfg := reportedNormCfg
	if !hasFreshReportedCfg && dev.ConfigJSON != "" {
		baseStoredCfg, _ = services.NormalizeFreeKioskConfig(services.DecodeJSONMap(dev.ConfigJSON))
	}

	if sensVal, ok := body["sensitive_config"]; ok {
		if sensMap, ok := sensVal.(map[string]any); ok {
			// Device never exports PIN; persist reported secrets encrypted at rest with AES-256-GCM.
			clean := sanitizeSensitiveConfig(sensMap, false)
			if len(clean) > 0 {
				if enc, err := svc.EncryptJSON(clean); err == nil {
					dev.SensitiveConfigEnc = enc
				}
			} else {
				dev.SensitiveConfigEnc = ""
			}
		}
	}
	if updatedStr, ok := body["config_updated_at"].(string); ok && updatedStr != "" {
		dev.ConfigUpdatedAt = &updatedStr
	}

	reportedVersion := 0
	if v, ok := body["config_version"].(float64); ok {
		reportedVersion = int(v)
	}
	dev.ConfigVersion = reportedVersion

	// Confirm any in-flight ConfigPush records whose target version has been reported back by the device
	justConfirmedPush := false
	confirmSource := "device_heartbeat"
	if reportedVersion > 0 {
		var confirmed []models.ConfigPush
		svc.DB.Where("device_id = ? AND status IN ? AND config_version <= ?", dev.DeviceID, []string{"pending", "sent"}, reportedVersion).Find(&confirmed)
		if len(confirmed) > 0 {
			justConfirmedPush = true
			confirmSource = confirmed[len(confirmed)-1].Kind
			_ = svc.DB.Model(&models.ConfigPush{}).
				Where("device_id = ? AND status IN ? AND config_version <= ?", dev.DeviceID, []string{"pending", "sent"}, reportedVersion).
				Updates(map[string]any{"status": "success", "completed_at": &now}).Error
			svc.RecordAudit("device:"+dev.DeviceID, "config", "config.applied", dev.DeviceID, fmt.Sprintf("设备 %s 已确认应用配置 v%d", services.DeviceDisplayName(dev), reportedVersion), map[string]any{
				"config_version": reportedVersion,
			})
		}
	}

	// Track deduplicated ConfigRevision snapshots and reset drift retry counter on fresh local config changes
	if hasFreshReportedCfg {
		newHash := services.CanonicalConfigHash(reportedNormCfg)
		if dev.LastConfigHash != "" && newHash != dev.LastConfigHash && !justConfirmedPush {
			// Local edit detected on the tablet: reset drift remediation attempt counter so we immediately re-enforce
			dev.DriftRemediationAttempts = 0
		}
		dev.LastConfigHash = newHash
		revSummary := ""
		if justConfirmedPush {
			revSummary = fmt.Sprintf("设备已应用下发配置 (v%d)", reportedVersion)
		}
		svc.RecordConfigRevision(dev.DeviceID, confirmSource, reportedVersion, reportedNormCfg, revSummary)
	}

	// Clear optional one-shot pending config/sensitive_config once device confirms applying it
	if dev.PendingConfigJSON != "" || dev.PendingSensitiveConfigEnc != "" {
		targetVer := dev.PendingConfigVersion
		if targetVer < 1 {
			targetVer = 1
		}
		if reportedVersion >= targetVer {
			dev.PendingConfigJSON = ""
			dev.PendingSensitiveConfigEnc = ""
		}
	}

	// Confirm managed profile delivery if device reported the version we pushed
	justConfirmedProfile := false
	if dev.PendingProfileID != "" && dev.PendingConfigVersion > 0 && reportedVersion >= dev.PendingConfigVersion {
		dev.AppliedProfileID = dev.PendingProfileID
		dev.AppliedProfileVersion = dev.PendingProfileVersion
		dev.PendingProfileID = ""
		dev.PendingProfileVersion = 0
		justConfirmedProfile = true
	}

	hasOneShot := dev.PendingConfigJSON != "" || dev.PendingSensitiveConfigEnc != ""
	var pendingConfig any
	var pendingSensitive any
	syncAction := "none"
	respConfigVersion := reportedVersion
	deliveredProfileName := ""
	deliveredProfileVer := 0
	deliveredIsDriftRemediation := false
	deliveredDriftCount := 0

	if hasOneShot {
		syncAction = "apply"
		if dev.PendingConfigJSON != "" {
			normalized, _ := services.NormalizeFreeKioskConfig(services.DecodeJSONMap(dev.PendingConfigJSON))
			pendingConfig = normalized
		} else if len(baseStoredCfg) > 0 {
			// CloudSyncService.ts requires `data.config` to be truthy to apply `sensitive_config`.
			pendingConfig = baseStoredCfg
		} else {
			pendingConfig = map[string]any{}
		}
		if dev.PendingSensitiveConfigEnc != "" {
			if dec, err := svc.DecryptJSONMap(dev.PendingSensitiveConfigEnc); err == nil && len(dec) > 0 {
				pendingSensitive = dec
			}
		}
		respConfigVersion = dev.PendingConfigVersion
	} else {
		// Official Cloud-Authoritative Managed Profile sync + continuous Drift Detection & Auto-Remediation
		resolved := svc.ResolveDeviceSync(dev)
		if resolved.EffectiveSyncMode == services.SyncModeManaged && resolved.Profile != nil {
			prof := resolved.Profile
			profCfg, _ := services.NormalizeFreeKioskConfig(services.DecodeJSONMap(prof.ConfigJSON))
			baseCfg := baseStoredCfg
			if baseCfg == nil {
				baseCfg = map[string]any{}
			}

			var drifts []services.ConfigDiffEntry
			if hasFreshReportedCfg && len(profCfg) > 0 {
				drifts = services.ComputeConfigDrift(profCfg, reportedNormCfg)
				dev.ConfigDrifted = len(drifts) > 0
				dev.DriftCount = len(drifts)
				dev.DriftSummaryJSON = services.EncodeJSON(drifts)
				if len(drifts) == 0 {
					dev.DriftRemediationAttempts = 0
				}
			} else if justConfirmedProfile {
				dev.ConfigDrifted = false
				dev.DriftCount = 0
				dev.DriftSummaryJSON = "[]"
				dev.DriftRemediationAttempts = 0
			}

			needsInitialOrUpdate := dev.AppliedProfileID != prof.ID || dev.AppliedProfileVersion < prof.Version
			needsDriftRemediation := hasFreshReportedCfg && !needsInitialOrUpdate && len(drifts) > 0 && dev.DriftRemediationAttempts < 2

			if needsInitialOrUpdate || needsDriftRemediation {
				targetVer := reportedVersion + 1
				if dev.PendingConfigVersion >= targetVer {
					targetVer = dev.PendingConfigVersion + 1
				}
				if needsInitialOrUpdate && prof.Version > targetVer {
					targetVer = prof.Version
				}
				mergedCfg := services.DeepMergeMap(baseCfg, profCfg)

				syncAction = "apply"
				pendingConfig = mergedCfg
				if prof.SensitiveConfigEnc != "" {
					if dec, err := svc.DecryptJSONMap(prof.SensitiveConfigEnc); err == nil && len(dec) > 0 {
						pendingSensitive = dec
					}
				}
				respConfigVersion = targetVer
				dev.PendingProfileID = prof.ID
				dev.PendingProfileVersion = prof.Version
				dev.PendingConfigVersion = targetVer
				deliveredProfileName = prof.Name
				deliveredProfileVer = prof.Version
				if needsDriftRemediation {
					dev.DriftRemediationAttempts++
					deliveredIsDriftRemediation = true
					deliveredDriftCount = len(drifts)
				}
			}
		} else {
			dev.ConfigDrifted = false
			dev.DriftCount = 0
			dev.DriftSummaryJSON = "[]"
			dev.DriftRemediationAttempts = 0
		}
	}

	if syncAction == "apply" {
		if deliveredProfileName != "" {
			kind := "profile_sync"
			summary := fmt.Sprintf("模板同步：%s (v%d → 设备 v%d)", deliveredProfileName, deliveredProfileVer, respConfigVersion)
			detail := "sync_mode=managed"
			auditAction := "config.delivered"
			auditMsg := fmt.Sprintf("设备 %s 通过心跳拉取托管模板 %s (v%d)", services.DeviceDisplayName(dev), deliveredProfileName, deliveredProfileVer)

			if deliveredIsDriftRemediation {
				kind = "drift_remediation"
				summary = fmt.Sprintf("配置漂移自动纠偏：%s（恢复 %d 项差异 · v%d）", deliveredProfileName, deliveredDriftCount, respConfigVersion)
				detail = fmt.Sprintf("drift_count=%d · attempt=%d", deliveredDriftCount, dev.DriftRemediationAttempts)
				auditAction = "config.drift_remediated"
				auditMsg = fmt.Sprintf("检测到设备 %s 本地配置漂移 %d 项，已自动推送模板 %s 纠偏 (v%d)", services.DeviceDisplayName(dev), deliveredDriftCount, deliveredProfileName, respConfigVersion)
			}

			var existingCount int64
			svc.DB.Model(&models.ConfigPush{}).
				Where("device_id = ? AND kind = ? AND config_version = ? AND status IN ?", dev.DeviceID, kind, respConfigVersion, []string{"pending", "sent"}).
				Count(&existingCount)
			if existingCount == 0 {
				_ = svc.DB.Create(&models.ConfigPush{
					ID:            uuid.NewString(),
					DeviceID:      dev.DeviceID,
					Kind:          kind,
					ConfigVersion: respConfigVersion,
					Summary:       summary,
					Detail:        detail,
					Status:        "sent",
					CreatedAt:     now,
					SentAt:        &now,
				}).Error
				svc.RecordAudit("system", "config", auditAction, dev.DeviceID, auditMsg, map[string]any{
					"config_version": respConfigVersion,
					"drift_count":    deliveredDriftCount,
				})
			}
		} else {
			res := svc.DB.Model(&models.ConfigPush{}).
				Where("device_id = ? AND status = ? AND config_version <= ?", dev.DeviceID, "pending", respConfigVersion).
				Updates(map[string]any{"status": "sent", "sent_at": &now})
			if res.RowsAffected > 0 {
				svc.RecordAudit("device:"+dev.DeviceID, "config", "config.delivered", dev.DeviceID, fmt.Sprintf("设备 %s 已通过心跳拉取待应用配置 v%d", services.DeviceDisplayName(dev), respConfigVersion), map[string]any{
					"config_version": respConfigVersion,
				})
			}
		}
	}

	forceUnenroll := dev.ForceUnenroll
	if forceUnenroll {
		dev.UnenrolledAt = &now
	}
	dev.UpdatedAt = now

	if err := svc.DB.Save(dev).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to save heartbeat")
	}

	svc.WSHub.BroadcastAdmin("device.heartbeat", dev.DeviceID, map[string]any{
		"config_version": dev.ConfigVersion,
		"config_drifted": dev.ConfigDrifted,
		"drift_count":    dev.DriftCount,
		"sync_action":    syncAction,
	})

	// Intentionally omit playlist_version so Digital Signage remains untouched.
	return jsonRes(http.StatusOK, map[string]any{
		"status":           "ok",
		"pending_commands": svc.PendingCountFor(dev.DeviceID),
		"server_time":      services.FormatTime(now),
		"sync_action":      syncAction,
		"config":           pendingConfig,
		"sensitive_config": pendingSensitive,
		"config_version":   respConfigVersion,
		"force_unenroll":   forceUnenroll,
	})
}

func sanitizeSensitiveConfig(in map[string]any, allowPin bool) map[string]any {
	out := map[string]any{}
	if in == nil {
		return out
	}
	allowed := []string{"mqttPassword", "restApiKey", "httpBasicAuthPassword"}
	if allowPin {
		allowed = append([]string{"pin"}, allowed...)
	}
	for _, key := range allowed {
		val, exists := in[key]
		if !exists || val == nil {
			continue
		}
		str, ok := val.(string)
		if !ok {
			continue
		}
		if key == "pin" && strings.TrimSpace(str) == "" {
			continue
		}
		if !allowPin && str == "" {
			continue
		}
		out[key] = str
	}
	return out
}

// Updates handles GET /api/v1/devices/{deviceId}/updates/
// Returns a JSON array (never null) of pending silent OTA APK installs and marks them "sent".
func Updates(r *web.Request) *web.Response {
	svc := services.From(r)
	dev := appmw.DeviceFrom(r)

	var pending []models.ApkUpdate
	if err := svc.DB.Where("device_id = ? AND status = ?", dev.DeviceID, "pending").
		Order("created_at ASC").
		Find(&pending).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to query updates")
	}

	baseURL := svc.ResolveBaseURL(r)
	sentAt := time.Now().UTC()

	type updateItem struct {
		CommandID   string  `json:"command_id"`
		PackageName string  `json:"package_name"`
		VersionName *string `json:"version_name"`
		DownloadURL string  `json:"download_url"`
	}
	payload := make([]updateItem, 0, len(pending))

	if len(pending) > 0 {
		_ = svc.DB.Transaction(func(tx *gorm.DB) error {
			for i := range pending {
				u := &pending[i]
				resolvedURL := ""
				if u.DownloadURL != nil && *u.DownloadURL != "" {
					resolvedURL = *u.DownloadURL
				} else if u.ApkFilename != nil && *u.ApkFilename != "" {
					resolvedURL = fmt.Sprintf("%s/api/v1/apks/%s", baseURL, url.PathEscape(*u.ApkFilename))
				}

				u.Status = "sent"
				u.SentAt = &sentAt
				u.ResolvedDownloadURL = resolvedURL
				if err := tx.Save(u).Error; err != nil {
					return err
				}

				payload = append(payload, updateItem{
					CommandID:   u.CommandID,
					PackageName: u.PackageName,
					VersionName: u.VersionName,
					DownloadURL: resolvedURL,
				})
			}
			return nil
		})
	}

	return jsonRes(http.StatusOK, payload)
}

// Commands handles GET /api/v1/devices/{deviceId}/commands/
func Commands(r *web.Request) *web.Response {
	svc := services.From(r)
	dev := appmw.DeviceFrom(r)

	now := time.Now().UTC()
	var pending []models.DeviceCommand
	if err := svc.DB.Where("device_id = ? AND status = ? AND (expires_at IS NULL OR expires_at > ?)", dev.DeviceID, "pending", now).
		Order("created_at ASC").
		Find(&pending).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to query commands")
	}

	type cmdItem struct {
		ID        string         `json:"id"`
		Type      string         `json:"type"`
		Params    map[string]any `json:"params"`
		CreatedAt string         `json:"created_at"`
		ExpiresAt *string        `json:"expires_at"`
	}
	commands := make([]cmdItem, 0, len(pending))

	if len(pending) > 0 {
		_ = svc.DB.Transaction(func(tx *gorm.DB) error {
			for i := range pending {
				c := &pending[i]
				c.Status = "sent"
				c.SentAt = &now
				if err := tx.Save(c).Error; err != nil {
					return err
				}
				commands = append(commands, cmdItem{
					ID:        c.ID,
					Type:      c.Type,
					Params:    services.DecodeJSONMap(c.ParamsJSON),
					CreatedAt: services.FormatTime(c.CreatedAt),
					ExpiresAt: services.FormatTimePtr(c.ExpiresAt),
				})
			}
			return nil
		})
	}

	return jsonRes(http.StatusOK, map[string]any{"commands": commands})
}

// CommandResult handles POST /api/v1/commands/{commandId}/result/
func CommandResult(r *web.Request) *web.Response {
	svc := services.From(r)
	dev := appmw.DeviceFrom(r)
	commandID := r.PathValue("commandId")

	var body struct {
		Status       string `json:"status"`
		Result       any    `json:"result"`
		ErrorMessage string `json:"error_message"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		var webErr *web.Error
		if errors.As(err, &webErr) {
			return jsonErr(webErr.Status, webErr.Message)
		}
		return jsonErr(http.StatusBadRequest, "Invalid JSON body")
	}

	status := "error"
	if body.Status == "success" {
		status = "success"
	}
	now := time.Now().UTC()
	resultJSON := services.EncodeJSON(body.Result)

	// Check APK updates first
	var updateRec models.ApkUpdate
	if err := svc.DB.Where("command_id = ? AND device_id = ?", commandID, dev.DeviceID).First(&updateRec).Error; err == nil {
		updateRec.Status = status
		updateRec.ResultJSON = resultJSON
		updateRec.ErrorMessage = body.ErrorMessage
		updateRec.CompletedAt = &now
		if err := svc.DB.Save(&updateRec).Error; err != nil {
			return jsonErr(http.StatusInternalServerError, "Failed to record update result")
		}
		svc.RecordAudit("device:"+dev.DeviceID, "ota", "ota."+status, dev.DeviceID, fmt.Sprintf("静默安装 %s 结果：%s", updateRec.PackageName, status), map[string]any{
			"command_id":    commandID,
			"error_message": body.ErrorMessage,
		})
		svc.WSHub.BroadcastAdmin("ota.result", dev.DeviceID, map[string]any{
			"command_id":   commandID,
			"package_name": updateRec.PackageName,
			"status":       status,
		})
		return jsonRes(http.StatusOK, map[string]any{"status": "ok"})
	}

	// Otherwise check generic device commands
	var cmdRec models.DeviceCommand
	if err := svc.DB.Where("id = ? AND device_id = ?", commandID, dev.DeviceID).First(&cmdRec).Error; err == nil {
		cmdRec.Status = status
		cmdRec.ResultJSON = resultJSON
		cmdRec.ErrorMessage = body.ErrorMessage
		cmdRec.CompletedAt = &now
		if err := svc.DB.Save(&cmdRec).Error; err != nil {
			return jsonErr(http.StatusInternalServerError, "Failed to record command result")
		}
		svc.RecordAudit("device:"+dev.DeviceID, "command", "command."+status, dev.DeviceID, fmt.Sprintf("指令 %s 执行结果：%s", cmdRec.Type, status), map[string]any{
			"command_id":    commandID,
			"error_message": body.ErrorMessage,
		})
		svc.WSHub.BroadcastAdmin("command.result", dev.DeviceID, map[string]any{
			"command_id": commandID,
			"type":       cmdRec.Type,
			"status":     status,
		})
		return jsonRes(http.StatusOK, map[string]any{"status": "ok"})
	}

	return jsonErr(http.StatusNotFound, "Unknown command_id")
}

// UploadScreenshot handles POST /api/v1/devices/{deviceId}/screenshot/
func UploadScreenshot(r *web.Request) *web.Response {
	svc := services.From(r)
	dev := appmw.DeviceFrom(r)

	var imageBytes []byte
	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(contentType, "multipart/form-data") {
		var form struct {
			Image *web.Upload `json:"image"`
		}
		if err := r.BindInto(&form); err != nil {
			return jsonErr(http.StatusBadRequest, "Invalid multipart screenshot upload")
		}
		if form.Image == nil {
			return jsonErr(http.StatusBadRequest, "Missing 'image' file field")
		}
		f, err := form.Image.Open()
		if err != nil {
			return jsonErr(http.StatusInternalServerError, "Failed to read uploaded screenshot")
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, services.MaxScreenshotBytes+1))
		if err != nil {
			return jsonErr(http.StatusInternalServerError, "Failed to read uploaded screenshot")
		}
		if len(data) > services.MaxScreenshotBytes {
			return jsonErr(http.StatusRequestEntityTooLarge, "Screenshot exceeds limit")
		}
		imageBytes = data
	} else {
		data, err := io.ReadAll(io.LimitReader(r.Body, services.MaxScreenshotBytes+1))
		if err != nil {
			return jsonErr(http.StatusBadRequest, "Failed to read screenshot body")
		}
		if len(data) > services.MaxScreenshotBytes {
			return jsonErr(http.StatusRequestEntityTooLarge, "Screenshot exceeds limit")
		}
		imageBytes = data
	}

	if len(imageBytes) == 0 {
		return jsonErr(http.StatusBadRequest, "Empty screenshot")
	}

	dest := svc.ScreenshotPath(dev.DeviceID)
	if err := os.WriteFile(dest, imageBytes, 0o644); err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to save screenshot")
	}

	now := time.Now().UTC()
	dev.LastScreenshotAt = &now
	dev.UpdatedAt = now
	_ = svc.DB.Save(dev).Error
	svc.WSHub.BroadcastAdmin("device.screenshot", dev.DeviceID, map[string]any{
		"bytes": len(imageBytes),
	})

	return jsonRes(http.StatusOK, map[string]any{
		"status": "ok",
		"bytes":  len(imageBytes),
	})
}

// Unenroll handles POST /api/v1/devices/{deviceId}/unenroll/
func Unenroll(r *web.Request) *web.Response {
	svc := services.From(r)
	dev := appmw.DeviceFrom(r)

	now := time.Now().UTC()
	dev.UnenrolledAt = &now
	dev.UpdatedAt = now
	if err := svc.DB.Save(dev).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to unenroll device")
	}
	svc.RecordAudit("device:"+dev.DeviceID, "device", "device.unenrolled", dev.DeviceID, fmt.Sprintf("设备 %s 主动解除云端绑定", services.DeviceDisplayName(dev)), nil)
	svc.WSHub.DisconnectDevice(dev.DeviceID, "device unenrolled")
	svc.WSHub.BroadcastAdmin("device.unenrolled", dev.DeviceID, nil)
	return jsonRes(http.StatusOK, map[string]any{"status": "ok"})
}

// DownloadAPK handles GET /api/v1/apks/{filename}
func DownloadAPK(r *web.Request) *web.Response {
	svc := services.From(r)
	rawName := r.PathValue("filename")
	filePath, err := svc.APKPath(rawName)
	if err != nil {
		return jsonErr(http.StatusBadRequest, "Invalid APK filename")
	}
	if _, err := os.Stat(filePath); err != nil {
		return jsonErr(http.StatusNotFound, "APK not found")
	}
	return web.Download(filePath, rawName).
		WithHeader("Content-Type", "application/vnd.android.package-archive").
		WithHeader("Cache-Control", "no-store")
}
