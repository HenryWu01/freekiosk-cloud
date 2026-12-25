package controllers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/web"
	"gorm.io/gorm"

	"freekiosk-cloud/app/models"
	"freekiosk-cloud/app/services"
)

// Overview handles GET /admin/overview
func Overview(r *web.Request) *web.Response {
	svc := services.From(r)
	baseURL := svc.ResolveBaseURL(r)

	var devices []models.Device
	svc.DB.Order("last_seen_at DESC, created_at DESC").Find(&devices)
	deviceSummaries := make([]services.DeviceSummary, 0, len(devices))
	for i := range devices {
		deviceSummaries = append(deviceSummaries, svc.SanitizeDeviceForAdmin(&devices[i]))
	}

	var tokens []models.EnrollmentToken
	svc.DB.Order("created_at DESC").Find(&tokens)
	if tokens == nil {
		tokens = make([]models.EnrollmentToken, 0)
	}

	apks, err := svc.ListAPKs()
	if err != nil || apks == nil {
		apks = make([]services.APKInfo, 0)
	}

	var updates []models.ApkUpdate
	svc.DB.Order("created_at DESC").Limit(60).Find(&updates)

	var commands []models.DeviceCommand
	svc.DB.Order("created_at DESC").Limit(60).Find(&commands)

	var configPushes []models.ConfigPush
	svc.DB.Order("created_at DESC").Limit(60).Find(&configPushes)

	type historyItem struct {
		ID           string  `json:"id"`
		Kind         string  `json:"kind"`
		DeviceID     string  `json:"device_id"`
		Summary      string  `json:"summary"`
		Detail       string  `json:"detail"`
		Status       string  `json:"status"`
		CreatedAt    string  `json:"created_at"`
		CompletedAt  *string `json:"completed_at"`
		ErrorMessage string  `json:"error_message"`
		Result       any     `json:"result"`
	}

	history := make([]historyItem, 0, len(updates)+len(commands)+len(configPushes))
	for _, u := range updates {
		summary := u.PackageName
		if u.VersionName != nil && *u.VersionName != "" {
			summary = fmt.Sprintf("%s (%s)", u.PackageName, *u.VersionName)
		}
		detail := ""
		if u.ApkFilename != nil && *u.ApkFilename != "" {
			detail = *u.ApkFilename
		} else if u.DownloadURL != nil {
			detail = *u.DownloadURL
		}
		history = append(history, historyItem{
			ID:           u.CommandID,
			Kind:         "install_apk",
			DeviceID:     u.DeviceID,
			Summary:      summary,
			Detail:       detail,
			Status:       u.Status,
			CreatedAt:    services.FormatTime(u.CreatedAt),
			CompletedAt:  services.FormatTimePtr(u.CompletedAt),
			ErrorMessage: u.ErrorMessage,
			Result:       services.DecodeJSONAny(u.ResultJSON),
		})
	}
	for _, c := range commands {
		detail := maskSensitiveParamsJSON(c.Type, c.ParamsJSON)
		history = append(history, historyItem{
			ID:           c.ID,
			Kind:         c.Type,
			DeviceID:     c.DeviceID,
			Summary:      c.Type,
			Detail:       detail,
			Status:       c.Status,
			CreatedAt:    services.FormatTime(c.CreatedAt),
			CompletedAt:  services.FormatTimePtr(c.CompletedAt),
			ErrorMessage: c.ErrorMessage,
			Result:       services.DecodeJSONAny(c.ResultJSON),
		})
	}
	for _, cp := range configPushes {
		history = append(history, historyItem{
			ID:           cp.ID,
			Kind:         cp.Kind,
			DeviceID:     cp.DeviceID,
			Summary:      cp.Summary,
			Detail:       cp.Detail,
			Status:       cp.Status,
			CreatedAt:    services.FormatTime(cp.CreatedAt),
			CompletedAt:  services.FormatTimePtr(cp.CompletedAt),
			ErrorMessage: "",
			Result:       map[string]any{"config_version": cp.ConfigVersion},
		})
	}
	sort.Slice(history, func(i, j int) bool {
		return history[i].CreatedAt > history[j].CreatedAt
	})
	if len(history) > 60 {
		history = history[:60]
	}

	return jsonRes(http.StatusOK, map[string]any{
		"organization_name":    svc.OrgName,
		"public_base_url":      baseURL,
		"https_ready":          strings.HasPrefix(strings.ToLower(baseURL), "https://"),
		"server_time":          services.FormatTime(time.Now().UTC()),
		"ws_enabled":           true,
		"ws_connected_devices": svc.WSHub.ConnectedDeviceCount(),
		"ws_connected_admins":  svc.WSHub.ConnectedAdminCount(),
		"devices":              deviceSummaries,
		"groups":            svc.ListGroups(),
		"profiles":          svc.ListProfiles(),
		"tokens":            tokens,
		"apks":              apks,
		"history":           history,
	})
}

// CreateToken handles POST /admin/tokens
func CreateToken(r *web.Request) *web.Response {
	svc := services.From(r)

	var body struct {
		Reusable     bool    `json:"reusable"`
		TTLHours     float64 `json:"ttl_hours"`
		NeverExpires bool    `json:"never_expires"`
		Note         string  `json:"note"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		var webErr *web.Error
		if errors.As(err, &webErr) {
			return jsonErr(webErr.Status, webErr.Message)
		}
		return jsonErr(http.StatusBadRequest, "Invalid JSON body")
	}

	ttlHours := body.TTLHours
	if ttlHours <= 0 {
		ttlHours = 24
	}
	note := strings.TrimSpace(body.Note)
	if len(note) > 120 {
		note = note[:120]
	}

	now := time.Now().UTC()
	var expiresAt *time.Time
	if !body.NeverExpires {
		t := now.Add(time.Duration(ttlHours * float64(time.Hour)))
		expiresAt = &t
	}

	rec := models.EnrollmentToken{
		Token:     services.RandomHex(12),
		Reusable:  body.Reusable,
		Note:      note,
		UsedCount: 0,
		ExpiresAt: expiresAt,
		CreatedAt: now,
	}
	if err := svc.DB.Create(&rec).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to create enrollment token")
	}
	svc.RecordAudit("admin", "token", "token.created", "", fmt.Sprintf("生成注册令牌（%s）", rec.Note), map[string]any{"reusable": rec.Reusable})
	return jsonRes(http.StatusCreated, rec)
}

// DeleteToken handles DELETE /admin/tokens/{token}
func DeleteToken(r *web.Request) *web.Response {
	svc := services.From(r)
	token := r.PathValue("token")
	svc.DB.Delete(&models.EnrollmentToken{}, "token = ?", token)
	svc.RecordAudit("admin", "token", "token.deleted", "", "撤销设备注册令牌", nil)
	return jsonRes(http.StatusOK, map[string]any{"status": "deleted"})
}

// ListDevices handles GET /admin/devices
func ListDevices(r *web.Request) *web.Response {
	svc := services.From(r)
	var devices []models.Device
	svc.DB.Order("last_seen_at DESC, created_at DESC").Find(&devices)
	list := make([]services.DeviceSummary, 0, len(devices))
	for i := range devices {
		list = append(list, svc.SanitizeDeviceForAdmin(&devices[i]))
	}
	return jsonRes(http.StatusOK, map[string]any{"devices": list})
}

// GetDeviceConfig handles GET /admin/devices/{deviceId}/config
func GetDeviceConfig(r *web.Request) *web.Response {
	svc := services.From(r)
	deviceID := r.PathValue("deviceId")

	var dev models.Device
	if err := svc.DB.First(&dev, "device_id = ?", deviceID).Error; err != nil {
		return jsonErr(http.StatusNotFound, "Device not found")
	}

	reveal := r.URL.Query().Get("reveal_secrets") == "1" || strings.EqualFold(r.URL.Query().Get("reveal_secrets"), "true")

	var decrypted map[string]any
	if dev.SensitiveConfigEnc != "" {
		if dec, err := svc.DecryptJSONMap(dev.SensitiveConfigEnc); err == nil {
			decrypted = dec
		}
	}

	summary := map[string]any{
		"has_mqtt_password":             hasNonEmptyKey(decrypted, "mqttPassword"),
		"has_rest_api_key":              hasNonEmptyKey(decrypted, "restApiKey"),
		"has_http_basic_auth_password":  hasNonEmptyKey(decrypted, "httpBasicAuthPassword"),
		"mqtt_password_masked":          maskSecretValue(decrypted, "mqttPassword"),
		"rest_api_key_masked":           maskSecretValue(decrypted, "restApiKey"),
		"http_basic_auth_password_masked": maskSecretValue(decrypted, "httpBasicAuthPassword"),
	}

	var revealed any
	if reveal && len(decrypted) > 0 {
		revealed = decrypted
	}

	resolved := svc.ResolveDeviceSync(&dev)
	effProfName := ""
	effProfVer := 0
	if resolved.Profile != nil {
		effProfName = resolved.Profile.Name
		effProfVer = resolved.Profile.Version
	}
	driftItems := make([]services.ConfigDiffEntry, 0)
	if strings.TrimSpace(dev.DriftSummaryJSON) != "" {
		_ = json.Unmarshal([]byte(dev.DriftSummaryJSON), &driftItems)
	}

	return jsonRes(http.StatusOK, map[string]any{
		"device_id":                    dev.DeviceID,
		"config_version":               dev.ConfigVersion,
		"config_updated_at":            dev.ConfigUpdatedAt,
		"config":                       services.DecodeJSONAny(dev.ConfigJSON),
		"has_pending_config":           dev.PendingConfigJSON != "",
		"has_pending_sensitive_config": dev.PendingSensitiveConfigEnc != "",
		"effective_sync_mode":          resolved.EffectiveSyncMode,
		"effective_profile_name":       effProfName,
		"effective_profile_version":    effProfVer,
		"config_drifted":               dev.ConfigDrifted,
		"drift_count":                  dev.DriftCount,
		"drift_items":                  driftItems,
		"sensitive_config_summary":     summary,
		"sensitive_config":             revealed,
	})
}

// PushDeviceConfig handles POST /admin/devices/{deviceId}/config
// Optional one-shot remote config / sensitive_config push; normal heartbeats remain sync_action: "none".
func PushDeviceConfig(r *web.Request) *web.Response {
	svc := services.From(r)
	deviceID := r.PathValue("deviceId")

	var dev models.Device
	if err := svc.DB.First(&dev, "device_id = ?", deviceID).Error; err != nil || dev.UnenrolledAt != nil {
		return jsonErr(http.StatusNotFound, "Device not found")
	}

	var body struct {
		Config          map[string]any `json:"config"`
		SensitiveConfig map[string]any `json:"sensitive_config"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		var webErr *web.Error
		if errors.As(err, &webErr) {
			return jsonErr(webErr.Status, webErr.Message)
		}
		return jsonErr(http.StatusBadRequest, "Invalid JSON body")
	}

	cleanSens := sanitizeSensitiveConfig(body.SensitiveConfig, true)
	if body.Config == nil && len(cleanSens) == 0 {
		return jsonErr(http.StatusBadRequest, "Provide config and/or sensitive_config object")
	}

	convertedCount := 0
	if body.Config != nil {
		normalized, count := services.NormalizeFreeKioskConfig(body.Config)
		convertedCount = count
		dev.PendingConfigJSON = services.EncodeJSON(normalized)
	}
	if len(cleanSens) > 0 {
		enc, err := svc.EncryptJSON(cleanSens)
		if err != nil {
			return jsonErr(http.StatusInternalServerError, "Failed to encrypt sensitive_config")
		}
		dev.PendingSensitiveConfigEnc = enc
	}

	nextVer := dev.ConfigVersion + 1
	if dev.PendingConfigVersion >= nextVer {
		nextVer = dev.PendingConfigVersion + 1
	}
	dev.PendingConfigVersion = nextVer
	now := time.Now().UTC()
	dev.UpdatedAt = now
	if err := svc.DB.Save(&dev).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to queue config")
	}

	// Record ConfigPush so it appears immediately in Recent History (pending -> sent -> success)
	pushKind := "config_push"
	if body.Config == nil && len(cleanSens) > 0 {
		pushKind = "sensitive_push"
	}
	sensKeys := make([]string, 0, len(cleanSens))
	for k := range cleanSens {
		sensKeys = append(sensKeys, k)
	}
	sort.Strings(sensKeys)

	var summary string
	var detailParts []string
	if pushKind == "sensitive_push" {
		summary = fmt.Sprintf("下发加密凭据 (%s) · v%d", strings.Join(sensKeys, ", "), nextVer)
		detailParts = append(detailParts, "fields="+strings.Join(sensKeys, ","))
	} else {
		summary = fmt.Sprintf("单次配置推送 · v%d", nextVer)
		if convertedCount > 0 {
			summary = fmt.Sprintf("单次配置推送 · v%d（自动转换 %d 项扁平配置）", nextVer, convertedCount)
		}
		if len(sensKeys) > 0 {
			detailParts = append(detailParts, "sensitive="+strings.Join(sensKeys, ","))
		}
		if convertedCount > 0 {
			detailParts = append(detailParts, fmt.Sprintf("converted_flat_keys=%d", convertedCount))
		}
	}
	pushRec := models.ConfigPush{
		ID:            uuid.NewString(),
		DeviceID:      dev.DeviceID,
		Kind:          pushKind,
		ConfigVersion: nextVer,
		Summary:       summary,
		Detail:        strings.Join(detailParts, " · "),
		Status:        "pending",
		CreatedAt:     now,
	}
	_ = svc.DB.Create(&pushRec).Error

	svc.RecordAudit("admin", "config", "config.pushed", dev.DeviceID, fmt.Sprintf("向设备 %s %s", services.DeviceDisplayName(&dev), summary), map[string]any{
		"config_version":       nextVer,
		"has_config":           body.Config != nil,
		"has_sensitive_config": len(cleanSens) > 0,
		"sensitive_fields":     sensKeys,
		"converted_flat_keys":  convertedCount,
	})
	wsNotified := svc.WSHub.NotifyDevice(dev.DeviceID, "sync_now", map[string]any{
		"reason":         pushKind,
		"config_version": dev.PendingConfigVersion,
	})
	svc.WSHub.BroadcastAdmin("config.queued", dev.DeviceID, map[string]any{
		"config_version": dev.PendingConfigVersion,
		"ws_notified":    wsNotified,
	})

	return jsonRes(http.StatusOK, map[string]any{
		"status":              "queued",
		"config_version":      dev.PendingConfigVersion,
		"converted_flat_keys": convertedCount,
		"ws_notified":         wsNotified,
	})
}

// ForceUnenrollDevice handles POST /admin/devices/{deviceId}/force-unenroll
func ForceUnenrollDevice(r *web.Request) *web.Response {
	svc := services.From(r)
	deviceID := r.PathValue("deviceId")

	var dev models.Device
	if err := svc.DB.First(&dev, "device_id = ?", deviceID).Error; err != nil {
		return jsonErr(http.StatusNotFound, "Device not found")
	}

	dev.ForceUnenroll = true
	dev.UpdatedAt = time.Now().UTC()
	if err := svc.DB.Save(&dev).Error; err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to queue force unenroll")
	}
	svc.RecordAudit("admin", "device", "device.force_unenroll", dev.DeviceID, fmt.Sprintf("排队强制解绑设备 %s", services.DeviceDisplayName(&dev)), nil)
	svc.WSHub.NotifyDevice(dev.DeviceID, "sync_now", map[string]any{"reason": "force_unenroll"})
	svc.WSHub.BroadcastAdmin("device.force_unenroll", dev.DeviceID, nil)
	return jsonRes(http.StatusOK, map[string]any{"status": "queued"})
}

// DeleteDevice handles DELETE /admin/devices/{deviceId}
func DeleteDevice(r *web.Request) *web.Response {
	svc := services.From(r)
	deviceID := r.PathValue("deviceId")

	_ = svc.DB.Transaction(func(tx *gorm.DB) error {
		tx.Delete(&models.ApkUpdate{}, "device_id = ?", deviceID)
		tx.Delete(&models.DeviceCommand{}, "device_id = ?", deviceID)
		tx.Delete(&models.ConfigPush{}, "device_id = ?", deviceID)
		tx.Delete(&models.ConfigRevision{}, "device_id = ?", deviceID)
		tx.Delete(&models.TelemetrySnapshot{}, "device_id = ?", deviceID)
		tx.Delete(&models.Device{}, "device_id = ?", deviceID)
		return nil
	})
	_ = os.Remove(svc.ScreenshotPath(deviceID))
	svc.WSHub.DisconnectDevice(deviceID, "device deleted")
	svc.RecordAudit("admin", "device", "device.deleted", deviceID, fmt.Sprintf("删除设备记录 %s", deviceID), nil)
	svc.WSHub.BroadcastAdmin("device.deleted", deviceID, nil)
	return jsonRes(http.StatusOK, map[string]any{"status": "deleted"})
}

// GetDeviceScreenshot handles GET /admin/devices/{deviceId}/screenshot
func GetDeviceScreenshot(r *web.Request) *web.Response {
	svc := services.From(r)
	deviceID := r.PathValue("deviceId")
	filePath := svc.ScreenshotPath(deviceID)
	if _, err := os.Stat(filePath); err != nil {
		return jsonErr(http.StatusNotFound, "No screenshot captured yet")
	}
	return web.File(filePath).
		WithHeader("Content-Type", "image/png").
		WithHeader("Cache-Control", "no-store")
}

// ListAPKs handles GET /admin/apks
func ListAPKs(r *web.Request) *web.Response {
	svc := services.From(r)
	apks, err := svc.ListAPKs()
	if err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to list APKs")
	}
	return jsonRes(http.StatusOK, map[string]any{"apks": apks})
}

// UploadAPK handles PUT /admin/apks/{filename} (raw binary or multipart upload).
func UploadAPK(r *web.Request) *web.Response {
	svc := services.From(r)
	filename := filepath.Base(strings.TrimSpace(r.PathValue("filename")))
	if !services.IsValidAPKFilename(filename) {
		return jsonErr(http.StatusBadRequest, "Filename must match [a-zA-Z0-9._-]+.apk")
	}

	var data []byte
	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(contentType, "multipart/form-data") {
		var form struct {
			File *web.Upload `json:"file"`
		}
		if err := r.BindInto(&form); err != nil || form.File == nil {
			return jsonErr(http.StatusBadRequest, "Invalid multipart APK upload")
		}
		f, err := form.File.Open()
		if err != nil {
			return jsonErr(http.StatusInternalServerError, "Failed to read uploaded APK")
		}
		defer f.Close()
		buf, err := io.ReadAll(io.LimitReader(f, services.MaxUploadBytes+1))
		if err != nil {
			return jsonErr(http.StatusInternalServerError, "Failed to read uploaded APK")
		}
		data = buf
	} else {
		buf, err := io.ReadAll(io.LimitReader(r.Body, services.MaxUploadBytes+1))
		if err != nil {
			return jsonErr(http.StatusBadRequest, "Failed to read APK body")
		}
		data = buf
	}

	if len(data) > services.MaxUploadBytes {
		return jsonErr(http.StatusRequestEntityTooLarge, "APK exceeds 250 MiB limit")
	}

	info, err := svc.SaveAPK(filename, data)
	if err != nil {
		return jsonErr(http.StatusBadRequest, err.Error())
	}

	svc.RecordAudit("admin", "apk", "apk.uploaded", "", fmt.Sprintf("上传安装包 %s (%d bytes)", info.Filename, info.SizeBytes), map[string]any{"sha256": info.SHA256})
	return jsonRes(http.StatusCreated, map[string]any{
		"filename":   info.Filename,
		"size_bytes": info.SizeBytes,
		"sha256":     info.SHA256,
	})
}

// DeleteAPK handles DELETE /admin/apks/{filename}
func DeleteAPK(r *web.Request) *web.Response {
	svc := services.From(r)
	filePath, err := svc.APKPath(r.PathValue("filename"))
	if err != nil {
		return jsonErr(http.StatusBadRequest, "Invalid APK filename")
	}
	_ = os.Remove(filePath)
	svc.RecordAudit("admin", "apk", "apk.deleted", "", fmt.Sprintf("删除安装包 %s", filepath.Base(filePath)), nil)
	return jsonRes(http.StatusOK, map[string]any{"status": "deleted"})
}

// QueueUpdates handles POST /admin/updates
func QueueUpdates(r *web.Request) *web.Response {
	svc := services.From(r)

	var body struct {
		DeviceID    string `json:"device_id"`
		PackageName string `json:"package_name"`
		VersionName string `json:"version_name"`
		ApkFilename string `json:"apk_filename"`
		DownloadURL string `json:"download_url"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		var webErr *web.Error
		if errors.As(err, &webErr) {
			return jsonErr(webErr.Status, webErr.Message)
		}
		return jsonErr(http.StatusBadRequest, "Invalid JSON body")
	}

	pkg := strings.TrimSpace(body.PackageName)
	if !services.IsValidPackageName(pkg) {
		return jsonErr(http.StatusBadRequest, "Valid package_name is required (e.g. com.freekiosk)")
	}

	apkFilename := ""
	if trimmed := strings.TrimSpace(body.ApkFilename); trimmed != "" {
		apkFilename = filepath.Base(trimmed)
	}
	externalURL := strings.TrimSpace(body.DownloadURL)

	if apkFilename == "" && externalURL == "" {
		return jsonErr(http.StatusBadRequest, "Provide either apk_filename or download_url")
	}
	if apkFilename != "" {
		apkPath, err := svc.APKPath(apkFilename)
		if err != nil {
			return jsonErr(http.StatusNotFound, fmt.Sprintf("APK not found in data/apks: %s", apkFilename))
		}
		if _, err := os.Stat(apkPath); err != nil {
			return jsonErr(http.StatusNotFound, fmt.Sprintf("APK not found in data/apks: %s", apkFilename))
		}
	}
	if externalURL != "" && !strings.HasPrefix(strings.ToLower(externalURL), "https://") {
		return jsonErr(http.StatusBadRequest, "download_url must use https:// (enforced by FreeKiosk ManagedAppInstaller)")
	}

	target := body.DeviceID
	if target == "" {
		target = "all"
	}
	targetIDs := svc.ResolveTargetDeviceIDs(target)
	if len(targetIDs) == 0 {
		return jsonErr(http.StatusNotFound, "No active matching device(s) found")
	}

	baseURL := svc.ResolveBaseURL(r)
	previewURL := externalURL
	if previewURL == "" {
		previewURL = fmt.Sprintf("%s/api/v1/apks/%s", baseURL, url.PathEscape(apkFilename))
	}

	now := time.Now().UTC()
	var versionPtr *string
	if v := strings.TrimSpace(body.VersionName); v != "" {
		versionPtr = &v
	}
	var apkPtr *string
	if apkFilename != "" {
		apkPtr = &apkFilename
	}
	var urlPtr *string
	if externalURL != "" {
		urlPtr = &externalURL
	}

	created := make([]models.ApkUpdate, 0, len(targetIDs))
	err := svc.DB.Transaction(func(tx *gorm.DB) error {
		for _, devID := range targetIDs {
			rec := models.ApkUpdate{
				CommandID:   uuid.NewString(),
				DeviceID:    devID,
				PackageName: pkg,
				VersionName: versionPtr,
				ApkFilename: apkPtr,
				DownloadURL: urlPtr,
				Status:      "pending",
				CreatedAt:   now,
			}
			if err := tx.Create(&rec).Error; err != nil {
				return err
			}
			created = append(created, rec)
		}
		return nil
	})
	if err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to queue OTA updates")
	}

	var warning any
	if !strings.HasPrefix(strings.ToLower(previewURL), "https://") {
		warning = "Resolved download_url is HTTP; FreeKiosk ManagedAppInstaller requires HTTPS. Set PUBLIC_BASE_URL=https://... or put this server behind Caddy/Nginx/Cloudflare Tunnel."
	}

	svc.RecordAudit("admin", "ota", "ota.queued", target, fmt.Sprintf("向 %d 台设备推送静默更新 %s (%s)", len(created), pkg, apkFilename), map[string]any{
		"target":       target,
		"package_name": pkg,
		"queued":       len(created),
	})
	wsNotified := svc.WSHub.NotifyDevices(targetIDs, "poll_updates", map[string]any{
		"package_name": pkg,
	})
	svc.WSHub.BroadcastAdmin("ota.queued", target, map[string]any{
		"package_name": pkg,
		"queued":       len(created),
		"ws_notified":  wsNotified,
	})

	return jsonRes(http.StatusCreated, map[string]any{
		"queued":               len(created),
		"ws_notified":          wsNotified,
		"download_url_preview": previewURL,
		"warning":              warning,
		"updates":              created,
	})
}

// QueueCommands handles POST /admin/commands
func QueueCommands(r *web.Request) *web.Response {
	svc := services.From(r)

	var body struct {
		DeviceID   string         `json:"device_id"`
		Type       string         `json:"type"`
		Params     map[string]any `json:"params"`
		TTLSeconds int            `json:"ttl_seconds"`
	}
	if err := decodeOptionalJSONBody(r, &body); err != nil {
		var webErr *web.Error
		if errors.As(err, &webErr) {
			return jsonErr(webErr.Status, webErr.Message)
		}
		return jsonErr(http.StatusBadRequest, "Invalid JSON body")
	}

	cmdType := strings.TrimSpace(body.Type)
	if !services.AllowedCommands[cmdType] {
		return jsonErr(http.StatusBadRequest, fmt.Sprintf("Unsupported command type: %s", cmdType))
	}

	target := body.DeviceID
	if target == "" {
		target = "all"
	}
	targetIDs := svc.ResolveTargetDeviceIDs(target)
	if len(targetIDs) == 0 {
		return jsonErr(http.StatusNotFound, "No active matching device(s) found")
	}

	ttlSeconds := body.TTLSeconds
	if ttlSeconds <= 0 {
		ttlSeconds = 3600
	}
	now := time.Now().UTC()
	expiresAt := now.Add(time.Duration(ttlSeconds) * time.Second)
	params := body.Params
	if params == nil {
		params = map[string]any{}
	}

	// Protocol alignment & parameter validation matching CloudCommandService.ts
	switch cmdType {
	case "launch_app":
		// CloudCommandService reads params.package_name; normalize legacy "package" alias too.
		pkg, _ := params["package_name"].(string)
		if strings.TrimSpace(pkg) == "" {
			if legacy, ok := params["package"].(string); ok && strings.TrimSpace(legacy) != "" {
				pkg = strings.TrimSpace(legacy)
				params["package_name"] = pkg
				delete(params, "package")
			}
		}
		if !services.IsValidPackageName(strings.TrimSpace(pkg)) {
			return jsonErr(http.StatusBadRequest, "launch_app requires a valid params.package_name")
		}
		params["package_name"] = strings.TrimSpace(pkg)
	case "add_wifi_network":
		ssid, _ := params["ssid"].(string)
		if strings.TrimSpace(ssid) == "" {
			return jsonErr(http.StatusBadRequest, "add_wifi_network requires params.ssid")
		}
		params["ssid"] = strings.TrimSpace(ssid)
	case "play_sound":
		soundURL, _ := params["url"].(string)
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(soundURL)), "http://") &&
			!strings.HasPrefix(strings.ToLower(strings.TrimSpace(soundURL)), "https://") {
			return jsonErr(http.StatusBadRequest, "play_sound requires a valid http(s) params.url")
		}
		params["url"] = strings.TrimSpace(soundURL)
	case "toast":
		msg, _ := params["message"].(string)
		if strings.TrimSpace(msg) == "" {
			return jsonErr(http.StatusBadRequest, "toast requires params.message")
		}
	case "speak":
		txt, _ := params["text"].(string)
		if strings.TrimSpace(txt) == "" {
			return jsonErr(http.StatusBadRequest, "speak requires params.text")
		}
	case "execute_js":
		code, _ := params["code"].(string)
		if strings.TrimSpace(code) == "" {
			return jsonErr(http.StatusBadRequest, "execute_js requires params.code")
		}
	}

	paramsJSON := services.EncodeJSON(params)

	created := make([]models.DeviceCommand, 0, len(targetIDs))
	err := svc.DB.Transaction(func(tx *gorm.DB) error {
		for _, devID := range targetIDs {
			rec := models.DeviceCommand{
				ID:         uuid.NewString(),
				DeviceID:   devID,
				Type:       cmdType,
				ParamsJSON: paramsJSON,
				Status:     "pending",
				CreatedAt:  now,
				ExpiresAt:  &expiresAt,
			}
			if err := tx.Create(&rec).Error; err != nil {
				return err
			}
			created = append(created, rec)
		}
		return nil
	})
	if err != nil {
		return jsonErr(http.StatusInternalServerError, "Failed to queue commands")
	}

	svc.RecordAudit("admin", "command", "command.queued", target, fmt.Sprintf("向 %d 台设备下发指令 %s", len(created), cmdType), map[string]any{
		"target": target,
		"type":   cmdType,
		"params": maskSensitiveParamsJSON(cmdType, paramsJSON),
	})
	wsNotified := svc.WSHub.NotifyDevices(targetIDs, "poll_commands", map[string]any{
		"command_type": cmdType,
	})
	svc.WSHub.BroadcastAdmin("command.queued", target, map[string]any{
		"type":        cmdType,
		"queued":      len(created),
		"ws_notified": wsNotified,
	})

	return jsonRes(http.StatusCreated, map[string]any{
		"queued":      len(created),
		"ws_notified": wsNotified,
		"commands":    created,
	})
}

func hasNonEmptyKey(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	s, ok := m[key].(string)
	return ok && s != ""
}

func maskSecretValue(m map[string]any, key string) string {
	if !hasNonEmptyKey(m, key) {
		return ""
	}
	s := m[key].(string)
	if len(s) <= 4 {
		return "••••"
	}
	return s[:2] + "••••" + s[len(s)-2:]
}

func maskSensitiveParamsJSON(cmdType, raw string) string {
	if strings.TrimSpace(raw) == "" {
		return "{}"
	}
	if cmdType != "add_wifi_network" {
		return raw
	}
	m := services.DecodeJSONMap(raw)
	if pw, ok := m["password"].(string); ok && pw != "" {
		m["password"] = "••••••"
	}
	return services.EncodeJSON(m)
}
