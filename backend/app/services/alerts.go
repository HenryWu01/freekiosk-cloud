package services

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"freekiosk-cloud/app/models"
)

const alertRulesSettingKey = "alert_rules"

// AlertRules defines threshold and cooldown policies for fleet alerting.
type AlertRules struct {
	Enabled                 bool `json:"enabled"`
	OfflineThresholdSeconds int  `json:"offline_threshold_seconds"`
	BatteryLowPercent       int  `json:"battery_low_percent"`
	StorageLowMB            int  `json:"storage_low_mb"`
	NotifyOnOnlineRecovery  bool `json:"notify_on_online_recovery"`
	CooldownMinutes         int  `json:"cooldown_minutes"`
}

// DefaultAlertRules returns sensible fleet monitoring defaults.
func DefaultAlertRules() AlertRules {
	return AlertRules{
		Enabled:                 true,
		OfflineThresholdSeconds: 120,
		BatteryLowPercent:       15,
		StorageLowMB:            512,
		NotifyOnOnlineRecovery:  true,
		CooldownMinutes:         15,
	}
}

// AlertChannelConfig holds channel-specific parameters (stored encrypted at rest).
type AlertChannelConfig struct {
	// Webhook / Feishu / WeCom / Slack / Discord / ntfy
	URL      string `json:"url,omitempty"`
	Secret   string `json:"secret,omitempty"`
	Token    string `json:"token,omitempty"`
	Priority string `json:"priority,omitempty"`

	// Email (SMTP)
	SMTPHost     string `json:"smtp_host,omitempty"`
	SMTPPort     int    `json:"smtp_port,omitempty"`
	SMTPUsername string `json:"smtp_username,omitempty"`
	SMTPPassword string `json:"smtp_password,omitempty"`
	From         string `json:"from,omitempty"`
	To           string `json:"to,omitempty"` // comma-separated recipients
	UseTLS       bool   `json:"use_tls,omitempty"`
}

// AlertChannelSummary is the sanitized admin-facing representation of an alert channel.
type AlertChannelSummary struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Type       string         `json:"type"`
	Enabled    bool           `json:"enabled"`
	Config     map[string]any `json:"config"`
	HasSecret  bool           `json:"has_secret"`
	CreatedAt  string         `json:"created_at"`
	UpdatedAt  string         `json:"updated_at"`
}

var AllowedAlertChannelTypes = map[string]bool{
	"webhook": true,
	"feishu":  true,
	"wecom":   true,
	"slack":   true,
	"discord": true,
	"ntfy":    true,
	"email":   true,
}

// GetAlertRules loads the persisted alert rule settings or returns defaults.
func (s *CloudService) GetAlertRules() AlertRules {
	rules := DefaultAlertRules()
	var rec models.Setting
	if err := s.DB.First(&rec, "key = ?", alertRulesSettingKey).Error; err == nil && rec.Value != "" {
		_ = json.Unmarshal([]byte(rec.Value), &rules)
	}
	if rules.OfflineThresholdSeconds < 30 {
		rules.OfflineThresholdSeconds = 120
	}
	if rules.CooldownMinutes < 1 {
		rules.CooldownMinutes = 15
	}
	return rules
}

// SaveAlertRules validates and persists alert rules.
func (s *CloudService) SaveAlertRules(rules AlertRules) error {
	if rules.OfflineThresholdSeconds < 30 {
		rules.OfflineThresholdSeconds = 30
	}
	if rules.BatteryLowPercent < 0 {
		rules.BatteryLowPercent = 0
	}
	if rules.BatteryLowPercent > 99 {
		rules.BatteryLowPercent = 99
	}
	if rules.StorageLowMB < 0 {
		rules.StorageLowMB = 0
	}
	if rules.CooldownMinutes < 1 {
		rules.CooldownMinutes = 1
	}
	rec := models.Setting{
		Key:       alertRulesSettingKey,
		Value:     EncodeJSON(rules),
		UpdatedAt: time.Now().UTC(),
	}
	return s.DB.Save(&rec).Error
}

// ListAlertChannels returns all alert channels with secrets masked.
func (s *CloudService) ListAlertChannels() []AlertChannelSummary {
	var rows []models.AlertChannel
	s.DB.Order("created_at DESC").Find(&rows)

	out := make([]AlertChannelSummary, 0, len(rows))
	for _, ch := range rows {
		cfg, _ := s.decryptAlertConfig(ch.ConfigEnc)
		safe := map[string]any{}
		if cfg.URL != "" {
			safe["url"] = cfg.URL
		}
		if cfg.Priority != "" {
			safe["priority"] = cfg.Priority
		}
		if cfg.SMTPHost != "" {
			safe["smtp_host"] = cfg.SMTPHost
			safe["smtp_port"] = cfg.SMTPPort
			safe["smtp_username"] = cfg.SMTPUsername
			safe["from"] = cfg.From
			safe["to"] = cfg.To
			safe["use_tls"] = cfg.UseTLS
		}
		hasSecret := cfg.Secret != "" || cfg.Token != "" || cfg.SMTPPassword != ""
		out = append(out, AlertChannelSummary{
			ID:        ch.ID,
			Name:      ch.Name,
			Type:      ch.Type,
			Enabled:   ch.Enabled,
			Config:    safe,
			HasSecret: hasSecret,
			CreatedAt: FormatTime(ch.CreatedAt),
			UpdatedAt: FormatTime(ch.UpdatedAt),
		})
	}
	return out
}

func (s *CloudService) decryptAlertConfig(enc string) (AlertChannelConfig, error) {
	var cfg AlertChannelConfig
	if strings.TrimSpace(enc) == "" {
		return cfg, nil
	}
	m, err := s.DecryptJSONMap(enc)
	if err != nil {
		return cfg, err
	}
	raw, _ := json.Marshal(m)
	_ = json.Unmarshal(raw, &cfg)
	return cfg, nil
}

// StartAlertMonitor launches the periodic background evaluator until ctx is cancelled.
func (s *CloudService) StartAlertMonitor(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				s.EvaluateAlerts(now.UTC())
			}
		}
	}()
}

// EvaluateAlerts checks all active devices for offline transitions, low battery, and low storage.
func (s *CloudService) EvaluateAlerts(now time.Time) []models.AlertEvent {
	rules := s.GetAlertRules()
	if !rules.Enabled {
		return nil
	}

	var devices []models.Device
	s.DB.Where("unenrolled_at IS NULL").Find(&devices)

	offlineCutoff := time.Duration(rules.OfflineThresholdSeconds) * time.Second
	var emitted []models.AlertEvent

	for i := range devices {
		dev := &devices[i]
		name := DeviceDisplayName(dev)
		if dev.LastSeenAt == nil {
			continue
		}

		// 1. Offline detection (state transition online -> offline)
		// A live device WebSocket counts as online even between HTTP telemetry heartbeats.
		if !s.WSHub.IsDeviceConnected(dev.DeviceID) && now.Sub(*dev.LastSeenAt) >= offlineCutoff {
			if dev.LastOnlineState != "offline" {
				dev.LastOnlineState = "offline"
				_ = s.DB.Model(dev).Update("last_online_state", "offline").Error
				msg := fmt.Sprintf("设备 %s 已离线超过 %d 秒（上次心跳 %s）", name, rules.OfflineThresholdSeconds, FormatTime(*dev.LastSeenAt))
				evt := s.DispatchAlert(dev.DeviceID, name, "offline", "critical", msg)
				emitted = append(emitted, evt)
			}
			continue
		}

		// Device is online; check threshold alerts with cooldown
		tel := DecodeJSONMap(dev.TelemetryJSON)

		// 2. Low battery (only on devices that report battery and are not charging)
		if rules.BatteryLowPercent > 0 {
			if bat, ok := tel["battery"].(map[string]any); ok {
				charging, _ := bat["charging"].(bool)
				if levelPtr, ok := toIntPtr(bat["level"]); ok && !charging && *levelPtr <= rules.BatteryLowPercent {
					if !s.isAlertInCooldown(dev.DeviceID, "low_battery", rules.CooldownMinutes, now) {
						msg := fmt.Sprintf("设备 %s 电量偏低：当前 %d%%（阈值 ≤ %d%%，未充电）", name, *levelPtr, rules.BatteryLowPercent)
						evt := s.DispatchAlert(dev.DeviceID, name, "low_battery", "warning", msg)
						emitted = append(emitted, evt)
					}
				}
			}
		}

		// 3. Low free storage
		if rules.StorageLowMB > 0 {
			if sys, ok := tel["system"].(map[string]any); ok {
				if freePtr, ok := toIntPtr(sys["free_storage_mb"]); ok && *freePtr <= rules.StorageLowMB {
					if !s.isAlertInCooldown(dev.DeviceID, "low_storage", rules.CooldownMinutes, now) {
						msg := fmt.Sprintf("设备 %s 剩余存储空间不足：当前 %d MB（阈值 ≤ %d MB）", name, *freePtr, rules.StorageLowMB)
						evt := s.DispatchAlert(dev.DeviceID, name, "low_storage", "warning", msg)
						emitted = append(emitted, evt)
					}
				}
			}
		}
	}

	return emitted
}

// NotifyOnlineRecovery fires a recovery alert if the device was previously marked offline.
func (s *CloudService) NotifyOnlineRecovery(dev *models.Device) {
	if dev.LastOnlineState != "offline" {
		return
	}
	dev.LastOnlineState = "online"
	rules := s.GetAlertRules()
	name := DeviceDisplayName(dev)
	s.RecordAudit("device:"+dev.DeviceID, "device", "device.online", dev.DeviceID, fmt.Sprintf("设备 %s 恢复上线", name), nil)
	if rules.Enabled && rules.NotifyOnOnlineRecovery {
		msg := fmt.Sprintf("设备 %s 已重新连接并恢复心跳", name)
		s.DispatchAlert(dev.DeviceID, name, "online_recovery", "info", msg)
	}
}

func (s *CloudService) isAlertInCooldown(deviceID, ruleType string, cooldownMinutes int, now time.Time) bool {
	cutoff := now.Add(-time.Duration(cooldownMinutes) * time.Minute)
	var count int64
	s.DB.Model(&models.AlertEvent{}).
		Where("device_id = ? AND rule_type = ? AND created_at > ?", deviceID, ruleType, cutoff).
		Count(&count)
	return count > 0
}

// DispatchAlert records an AlertEvent + AuditLog and delivers to all enabled channels.
func (s *CloudService) DispatchAlert(deviceID, deviceName, ruleType, severity, message string) models.AlertEvent {
	var channels []models.AlertChannel
	s.DB.Where("enabled = ?", true).Find(&channels)

	delivered := 0
	failed := 0
	var errs []string
	for _, ch := range channels {
		if err := s.deliverToChannel(&ch, deviceID, deviceName, ruleType, severity, message); err != nil {
			failed++
			errs = append(errs, fmt.Sprintf("%s: %v", ch.Name, err))
		} else {
			delivered++
		}
	}

	evt := models.AlertEvent{
		CreatedAt:      time.Now().UTC(),
		DeviceID:       deviceID,
		DeviceName:     deviceName,
		RuleType:       ruleType,
		Severity:       severity,
		Message:        message,
		DeliveredCount: delivered,
		FailedCount:    failed,
		DeliveryError:  strings.Join(errs, "; "),
	}
	_ = s.DB.Create(&evt).Error
	s.RecordAudit("system", "alert", "alert."+ruleType, deviceID, message, map[string]any{
		"severity":  severity,
		"delivered": delivered,
		"failed":    failed,
	})
	s.WSHub.BroadcastAdmin("alert.triggered", deviceID, map[string]any{
		"rule_type": ruleType,
		"severity":  severity,
		"message":   message,
	})
	return evt
}

// TestAlertChannel sends a synchronous test notification to a single channel.
func (s *CloudService) TestAlertChannel(channelID string) error {
	var ch models.AlertChannel
	if err := s.DB.First(&ch, "id = ?", channelID).Error; err != nil {
		return errors.New("alert channel not found")
	}
	msg := fmt.Sprintf("[%s] 这是一条来自 FreeKiosk Local Cloud 的测试告警通知（%s）", s.OrgName, FormatTime(time.Now().UTC()))
	err := s.deliverToChannel(&ch, "test-device", "测试设备", "test", "info", msg)
	evt := models.AlertEvent{
		CreatedAt:  time.Now().UTC(),
		DeviceID:   "test-device",
		DeviceName: "测试设备",
		RuleType:   "test",
		Severity:   "info",
		Message:    msg,
	}
	if err != nil {
		evt.FailedCount = 1
		evt.DeliveryError = fmt.Sprintf("%s: %v", ch.Name, err)
	} else {
		evt.DeliveredCount = 1
	}
	_ = s.DB.Create(&evt).Error
	return err
}

func (s *CloudService) deliverToChannel(ch *models.AlertChannel, deviceID, deviceName, ruleType, severity, message string) error {
	cfg, err := s.decryptAlertConfig(ch.ConfigEnc)
	if err != nil {
		return fmt.Errorf("decrypt channel config: %w", err)
	}

	httpClient := &http.Client{Timeout: 8 * time.Second}
	title := fmt.Sprintf("[%s] %s · %s", s.OrgName, FormatRuleLabel(ruleType), deviceName)
	now := time.Now().UTC()

	switch ch.Type {
	case "email":
		return sendSMTPMail(cfg, title, message)
	case "ntfy":
		if strings.TrimSpace(cfg.URL) == "" {
			return errors.New("missing ntfy topic url")
		}
		req, err := http.NewRequest(http.MethodPost, cfg.URL, strings.NewReader(message))
		if err != nil {
			return err
		}
		req.Header.Set("Title", title)
		if cfg.Priority != "" {
			req.Header.Set("Priority", cfg.Priority)
		} else if severity == "critical" {
			req.Header.Set("Priority", "high")
		}
		if cfg.Token != "" {
			req.Header.Set("Authorization", "Bearer "+cfg.Token)
		}
		return executeWebhookRequest(httpClient, req)
	default:
		if strings.TrimSpace(cfg.URL) == "" {
			return errors.New("missing webhook url")
		}
		var payload any
		switch ch.Type {
		case "feishu":
			bodyMap := map[string]any{
				"msg_type": "text",
				"content":  map[string]any{"text": title + "\n" + message},
			}
			if cfg.Secret != "" {
				ts := strconv.FormatInt(now.Unix(), 10)
				mac := hmac.New(sha256.New, []byte(ts+"\n"+cfg.Secret))
				bodyMap["timestamp"] = ts
				bodyMap["sign"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
			}
			payload = bodyMap
		case "wecom":
			payload = map[string]any{
				"msg_type": "markdown",
				"markdown": map[string]any{
					"content": fmt.Sprintf("### %s\n> %s", title, message),
				},
			}
		case "slack":
			payload = map[string]any{
				"text": fmt.Sprintf("*%s*\n%s", title, message),
			}
		case "discord":
			payload = map[string]any{
				"content": fmt.Sprintf("**%s**\n%s", title, message),
			}
		default: // generic webhook
			payload = map[string]any{
				"event":        ruleType,
				"severity":     severity,
				"organization": s.OrgName,
				"device_id":    deviceID,
				"device_name":  deviceName,
				"title":        title,
				"message":      message,
				"timestamp":    FormatTime(now),
			}
		}

		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		req, err := http.NewRequest(http.MethodPost, cfg.URL, bytes.NewReader(raw))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		req.Header.Set("User-Agent", "FreeKiosk-Local-Cloud/1.0")
		if cfg.Secret != "" {
			mac := hmac.New(sha256.New, []byte(cfg.Secret))
			mac.Write(raw)
			req.Header.Set("X-FreeKiosk-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		}
		return executeWebhookRequest(httpClient, req)
	}
}

func executeWebhookRequest(client *http.Client, req *http.Request) error {
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func sendSMTPMail(cfg AlertChannelConfig, subject, body string) error {
	if cfg.SMTPHost == "" || cfg.From == "" || cfg.To == "" {
		return errors.New("incomplete SMTP configuration (require smtp_host, from, to)")
	}
	port := cfg.SMTPPort
	if port <= 0 {
		port = 587
	}
	addr := net.JoinHostPort(cfg.SMTPHost, strconv.Itoa(port))
	recipients := []string{}
	for _, r := range strings.Split(cfg.To, ",") {
		if trimmed := strings.TrimSpace(r); trimmed != "" {
			recipients = append(recipients, trimmed)
		}
	}
	if len(recipients) == 0 {
		return errors.New("no valid email recipients")
	}

	msg := strings.Join([]string{
		"From: " + cfg.From,
		"To: " + strings.Join(recipients, ", "),
		"Subject: =?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(subject)) + "?=",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		body,
	}, "\r\n")

	var auth smtp.Auth
	if cfg.SMTPUsername != "" {
		auth = smtp.PlainAuth("", cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPHost)
	}

	// Implicit TLS for SMTPS (port 465 or UseTLS explicitly requested on 465)
	if cfg.UseTLS && port == 465 {
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 8 * time.Second}, "tcp", addr, &tls.Config{
			ServerName: cfg.SMTPHost,
			MinVersion: tls.VersionTLS12,
		})
		if err != nil {
			return err
		}
		c, err := smtp.NewClient(conn, cfg.SMTPHost)
		if err != nil {
			return err
		}
		defer c.Quit()
		if auth != nil {
			if err := c.Auth(auth); err != nil {
				return err
			}
		}
		if err := c.Mail(cfg.From); err != nil {
			return err
		}
		for _, rcpt := range recipients {
			if err := c.Rcpt(rcpt); err != nil {
				return err
			}
		}
		w, err := c.Data()
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(msg)); err != nil {
			return err
		}
		return w.Close()
	}

	return smtp.SendMail(addr, auth, cfg.From, recipients, []byte(msg))
}
