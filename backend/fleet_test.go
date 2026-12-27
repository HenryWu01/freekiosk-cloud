package main_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"freekiosk-cloud/app"
	"freekiosk-cloud/app/models"
)

func TestGroupsProfilesSyncModesAndGroupTargeting(t *testing.T) {
	srv, err := app.New(app.Options{
		DataDir:       t.TempDir(),
		AdminToken:    "admin-fleet",
		PublicBaseURL: "https://cloud.example.com",
		QuietLogs:     true,
	})
	if err != nil {
		t.Fatalf("boot failed: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.App)
	defer ts.Close()
	client := ts.Client()
	admin := "admin-fleet"

	// Create reusable token and enroll 2 devices
	_, tokRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/tokens", admin, map[string]any{"reusable": true})
	tok := tokRes["token"].(string)
	_, e1, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/enroll/", "", map[string]any{"token": tok})
	_, e2, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/enroll/", "", map[string]any{"token": tok})
	dev1, key1 := e1["device_id"].(string), e1["api_key"].(string)
	dev2, key2 := e2["device_id"].(string), e2["api_key"].(string)

	// Create Config Profile
	code, profRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/profiles", admin, map[string]any{
		"name": "Lab Kiosk White",
		"config": map[string]any{
			"general": map[string]any{
				"displayMode": "external_app",
				"externalApp": map[string]any{
					"appearance": map[string]any{"backgroundColor": "#ffffff"},
				},
			},
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 201 profile, got %d %v", code, profRes)
	}
	profID := profRes["id"].(string)

	// Create Group bound to profile, initially monitor_only (ADB preserved!)
	code, grpRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/groups", admin, map[string]any{
		"name":       "Lab A",
		"profile_id": profID,
		"sync_mode":  "monitor_only",
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 201 group, got %d %v", code, grpRes)
	}
	grpID := grpRes["id"].(string)

	// Assign dev1 to group (inherit sync_mode -> monitor_only)
	code, _, _ = doJSON(t, client, http.MethodPut, ts.URL+"/admin/devices/"+dev1, admin, map[string]any{
		"name":      "Bench 01",
		"group_id":  grpID,
		"sync_mode": "inherit",
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 assign dev1, got %d", code)
	}

	// Heartbeat on monitor_only group MUST still return sync_action: "none"
	code, hb1, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+dev1+"/heartbeat/", key1, map[string]any{
		"config_version": 0,
		"config":         map[string]any{"display": map[string]any{"keepScreenOn": true}},
	})
	if code != http.StatusOK || hb1["sync_action"] != "none" {
		t.Fatalf("monitor_only group must preserve ADB (sync_action=none), got %v", hb1)
	}

	// Switch group to managed -> dev1 automatically receives merged config (sync_action: "apply")
	code, _, _ = doJSON(t, client, http.MethodPut, ts.URL+"/admin/groups/"+grpID, admin, map[string]any{
		"sync_mode": "managed",
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 update group to managed, got %d", code)
	}

	code, hbManaged, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+dev1+"/heartbeat/", key1, map[string]any{
		"config_version": 0,
	})
	if code != http.StatusOK || hbManaged["sync_action"] != "apply" || hbManaged["config_version"].(float64) != 1 {
		t.Fatalf("managed group should push profile v1, got %v", hbManaged)
	}
	merged := hbManaged["config"].(map[string]any)
	if merged["display"].(map[string]any)["keepScreenOn"] != true {
		t.Fatalf("expected deep-merge to preserve existing device display.keepScreenOn, got %v", merged)
	}

	// Confirming version 1 returns to sync_action: "none"
	code, hbSettled, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+dev1+"/heartbeat/", key1, map[string]any{
		"config_version": 1,
	})
	if code != http.StatusOK || hbSettled["sync_action"] != "none" {
		t.Fatalf("expected sync_action=none after confirming profile v1, got %v", hbSettled)
	}

	// Updating profile bumps to v2 -> dev1 gets v2 automatically, while dev2 (ungrouped) stays none
	code, updProf, _ := doJSON(t, client, http.MethodPut, ts.URL+"/admin/profiles/"+profID, admin, map[string]any{
		"config": map[string]any{"general": map[string]any{"displayMode": "webview", "url": "https://lab.local"}},
	})
	if code != http.StatusOK || updProf["version"].(float64) != 2 {
		t.Fatalf("expected profile v2, got %d %v", code, updProf)
	}
	code, hbV2, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+dev1+"/heartbeat/", key1, map[string]any{"config_version": 1})
	if code != http.StatusOK || hbV2["sync_action"] != "apply" || hbV2["config_version"].(float64) != 2 {
		t.Fatalf("expected auto push of profile v2, got %v", hbV2)
	}
	code, hbDev2, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+dev2+"/heartbeat/", key2, map[string]any{"config_version": 0})
	if code != http.StatusOK || hbDev2["sync_action"] != "none" {
		t.Fatalf("ungrouped dev2 should remain sync_action=none, got %v", hbDev2)
	}

	// Group-targeted command hits ONLY dev1 (member of group), not dev2
	code, cmdRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/commands", admin, map[string]any{
		"device_id": "group:" + grpID,
		"type":      "reload",
	})
	if code != http.StatusCreated || cmdRes["queued"].(float64) != 1 {
		t.Fatalf("expected 1 command queued for group, got %d %v", code, cmdRes)
	}
}

func TestProvisioningQRAndSignedAPKDownload(t *testing.T) {
	srv, err := app.New(app.Options{
		DataDir:       t.TempDir(),
		AdminToken:    "admin-qr",
		PublicBaseURL: "https://kiosk.example.com",
		OrgName:       "Factory Org",
		QuietLogs:     true,
	})
	if err != nil {
		t.Fatalf("boot failed: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.App)
	defer ts.Close()
	client := ts.Client()
	admin := "admin-qr"

	// Upload valid fake APK
	apkBytes := makeFakeAPK(64 * 1024)
	putReq, _ := http.NewRequest(http.MethodPut, ts.URL+"/admin/apks/freekiosk-2.2.1.apk", bytes.NewReader(apkBytes))
	putReq.Header.Set("Authorization", "Bearer "+admin)
	putResp, err := client.Do(putReq)
	if err != nil || putResp.StatusCode != http.StatusCreated {
		t.Fatalf("upload apk failed: err=%v status=%v", err, putResp)
	}
	putResp.Body.Close()

	// Generate zero-touch Provisioning QR with auto token + Wi-Fi
	code, qrRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/provisioning-qr", admin, map[string]any{
		"apk_filename":       "freekiosk-2.2.1.apk",
		"auto_create_token":  true,
		"token_reusable":     true,
		"token_ttl_hours":    12,
		"wifi_ssid":          "Plant-WiFi",
		"wifi_password":      "plant-pass",
		"wifi_security_type": "WPA",
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 provisioning-qr, got %d %v", code, qrRes)
	}
	payload := qrRes["qr_payload"].(map[string]any)
	if payload["android.app.extra.PROVISIONING_DEVICE_ADMIN_COMPONENT_NAME"] != "com.freekiosk/.DeviceAdminReceiver" {
		t.Fatalf("unexpected component name: %v", payload)
	}
	if payload["android.app.extra.PROVISIONING_DEVICE_ADMIN_PACKAGE_CHECKSUM"] == "" {
		t.Fatalf("missing auto-computed package checksum")
	}
	extras := payload["android.app.extra.PROVISIONING_ADMIN_EXTRAS_BUNDLE"].(map[string]any)
	if extras["cloud_url"] != "https://kiosk.example.com" || extras["org_id"] != "Factory Org" || extras["enroll_token"] == "" {
		t.Fatalf("unexpected admin extras: %v", extras)
	}

	// Verify signed APK download works WITHOUT Bearer header (as Android Setup Wizard downloads it)
	signedURL := qrRes["download_url"].(string)
	pathAndQuery := strings.TrimPrefix(signedURL, "https://kiosk.example.com")
	dlResp, err := client.Get(ts.URL + pathAndQuery)
	if err != nil {
		t.Fatalf("signed download failed: %v", err)
	}
	dlBytes, _ := io.ReadAll(dlResp.Body)
	dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK || len(dlBytes) != len(apkBytes) {
		t.Fatalf("expected 200 + %d bytes via signed URL, got %d + %d bytes", len(apkBytes), dlResp.StatusCode, len(dlBytes))
	}

	// Tampered signature must be rejected with 401
	badResp, _ := client.Get(ts.URL + pathAndQuery + "00")
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for tampered sig, got %d", badResp.StatusCode)
	}
}

func TestAlertsWebhookSigningAuditCSVAndTelemetryHistory(t *testing.T) {
	srv, err := app.New(app.Options{
		DataDir:    t.TempDir(),
		AdminToken: "admin-alert",
		QuietLogs:  true,
	})
	if err != nil {
		t.Fatalf("boot failed: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.App)
	defer ts.Close()
	client := ts.Client()
	admin := "admin-alert"

	// Mock webhook receiver verifying HMAC-SHA256 X-FreeKiosk-Signature
	var mu sync.Mutex
	var received []string
	var sigValidCount int
	webhookSecret := "wh-signing-secret"
	whSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte(webhookSecret))
		mac.Write(raw)
		expectedSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		mu.Lock()
		received = append(received, string(raw))
		if r.Header.Get("X-FreeKiosk-Signature") == expectedSig {
			sigValidCount++
		}
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer whSrv.Close()

	// Create signed webhook channel & configure thresholds
	code, chRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/alerts/channels", admin, map[string]any{
		"name": "Ops Webhook",
		"type": "webhook",
		"config": map[string]any{
			"url":    whSrv.URL,
			"secret": webhookSecret,
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 201 alert channel, got %d %v", code, chRes)
	}
	chID := chRes["id"].(string)

	// Send test alert
	code, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/admin/alerts/channels/"+chID+"/test", admin, nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 test alert, got %d", code)
	}

	// Enroll device and send low-battery + low-storage heartbeat
	_, tokRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/tokens", admin, map[string]any{})
	_, eRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/enroll/", "", map[string]any{"token": tokRes["token"].(string)})
	devID, apiKey := eRes["device_id"].(string), eRes["api_key"].(string)

	_, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat/", apiKey, map[string]any{
		"battery": map[string]any{"level": 9, "charging": false},
		"network": map[string]any{"wifi_ssid": "Lab", "wifi_signal_dbm": -55},
		"system":  map[string]any{"free_storage_mb": 200, "free_memory_mb": 1024},
	})

	// Evaluate alerts -> low_battery & low_storage fire
	events := srv.Service.EvaluateAlerts(time.Now().UTC())
	if len(events) != 2 {
		t.Fatalf("expected 2 threshold alerts (low_battery + low_storage), got %d", len(events))
	}

	// Re-evaluating immediately respects cooldown (0 new alerts, still within 120s offline window)
	events2 := srv.Service.EvaluateAlerts(time.Now().UTC().Add(30 * time.Second))
	if len(events2) != 0 {
		t.Fatalf("expected 0 alerts during cooldown, got %d", len(events2))
	}

	// Simulate offline -> offline alert fires, then heartbeat triggers online recovery alert
	past := time.Now().UTC().Add(-10 * time.Minute)
	srv.Service.DB.Model(&models.Device{}).Where("device_id = ?", devID).Update("last_seen_at", past)
	offEvents := srv.Service.EvaluateAlerts(time.Now().UTC())
	if len(offEvents) != 1 || offEvents[0].RuleType != "offline" {
		t.Fatalf("expected offline alert, got %v", offEvents)
	}

	// Next heartbeat triggers online_recovery
	_, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat/", apiKey, map[string]any{
		"battery": map[string]any{"level": 50, "charging": true},
		"system":  map[string]any{"free_storage_mb": 4000},
	})

	mu.Lock()
	gotCount, validCount := len(received), sigValidCount
	mu.Unlock()
	if gotCount != 5 || validCount != 5 {
		t.Fatalf("expected 5 signed webhook deliveries (test + low_battery + low_storage + offline + recovery), got %d (valid sigs=%d)", gotCount, validCount)
	}

	// Verify telemetry history snapshots recorded
	code, telRes, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/devices/"+devID+"/telemetry?hours=24", admin, nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 telemetry history, got %d", code)
	}
	if len(telRes["samples"].([]any)) < 2 {
		t.Fatalf("expected >= 2 telemetry samples, got %v", telRes["samples"])
	}

	// Verify Audit Logs search & CSV export
	code, auditRes, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/audit-logs?category=alert", admin, nil)
	if code != http.StatusOK || len(auditRes["logs"].([]any)) < 3 {
		t.Fatalf("expected >= 3 alert audit logs, got %d %v", code, auditRes)
	}

	csvReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/admin/audit-logs/export.csv", nil)
	csvReq.Header.Set("Authorization", "Bearer "+admin)
	csvResp, err := client.Do(csvReq)
	if err != nil {
		t.Fatalf("csv export failed: %v", err)
	}
	csvRaw, _ := io.ReadAll(csvResp.Body)
	csvResp.Body.Close()
	if csvResp.StatusCode != http.StatusOK || !strings.Contains(string(csvRaw), "id,created_at,actor,category,action") {
		t.Fatalf("unexpected CSV export response: status=%d body=%s", csvResp.StatusCode, string(csvRaw))
	}
}

func TestFlatBackupConfigNormalizationAndConfigPushHistory(t *testing.T) {
	srv, err := app.New(app.Options{
		DataDir:    t.TempDir(),
		AdminToken: "admin-flat",
		QuietLogs:  true,
	})
	if err != nil {
		t.Fatalf("boot failed: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.App)
	defer ts.Close()
	client := ts.Client()
	admin := "admin-flat"

	_, tokRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/tokens", admin, map[string]any{})
	_, eRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/enroll/", "", map[string]any{
		"token": tokRes["token"].(string),
		"device_info": map[string]any{
			"model":         "Lenovo TB376FC",
			"serial_number": "HA2B9C01",
		},
	})
	devID, apiKey := eRes["device_id"].(string), eRes["api_key"].(string)

	// Push flat/backup JSON matching real user payload + v2.2.1-beta.4 keys
	code, pushRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/devices/"+devID+"/config", admin, map[string]any{
		"config": map[string]any{
			"display_mode":                   "external_app",
			"external_app_mode":              "multi",
			"multi_app_home_button":          "true",
			"multi_app_home_button_position": "bottom-left",
			"media_player_blur_fill":         "true",
			"app_theme":                      "dark",
			"kiosk_enabled":                  "true",
			"auto_launch":                    "true",
			"block_factory_reset":            "true",
			"allow_power_button":             "false",
			"allow_overview":                 "true",
			"allow_intent_links":             "true",
			"return_mode":                    "button",
			"return_button_position":         "top-left",
			"webview_zoom_level":             "100",
			"scheduled_reboot_enabled":       "true",
			"scheduled_reboot_time":          "03:30",
			"scheduled_reboot_days":          "1,3,5",
			"managed_apps": []map[string]any{
				{
					"packageName":      "com.example.kioskapp",
					"displayName":      "示例业务应用",
					"customLabel":      "示例应用",
					"customIcon":       "https://cdn.example.com/app-icon.png",
					"showOnHomeScreen": true,
				},
			},
			"multi_app_appearance": map[string]any{
				"title":           "Example Kiosk Organization",
				"backgroundColor": "#ffffff",
				"showLogo":        true,
				"showTitle":       true,
			},
		},
	})
	if code != http.StatusOK || pushRes["converted_flat_keys"].(float64) < 18 {
		t.Fatalf("expected >=18 flat keys converted, got %d %v", code, pushRes)
	}

	// Verify pending ConfigPush appears immediately in /admin/overview history
	_, ov1, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/overview", admin, nil)
	hist1 := ov1["history"].([]any)
	if len(hist1) != 1 || hist1[0].(map[string]any)["kind"] != "config_push" || hist1[0].(map[string]any)["status"] != "pending" {
		t.Fatalf("expected 1 pending config_push in overview history, got %v", hist1)
	}

	// Heartbeat reports Device Owner serial_number + imei and receives nested v2.2.1-beta.4 config
	code, hbApply, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat/", apiKey, map[string]any{
		"config_version": 0,
		"system": map[string]any{
			"serial_number": "HA2B9C01",
			"imei":          "867530912345678",
		},
	})
	if code != http.StatusOK || hbApply["sync_action"] != "apply" {
		t.Fatalf("expected sync_action=apply, got %d %v", code, hbApply)
	}
	cfg := hbApply["config"].(map[string]any)
	if _, leakedFlat := cfg["display_mode"]; leakedFlat {
		t.Fatalf("flat key display_mode should have been normalized & stripped, got %v", cfg)
	}
	gen := cfg["general"].(map[string]any)
	ext := gen["externalApp"].(map[string]any)
	mp := gen["mediaPlayer"].(map[string]any)
	appObj := ext["appearance"].(map[string]any)
	disp := cfg["display"].(map[string]any)
	sec := cfg["security"].(map[string]any)
	adv := cfg["advanced"].(map[string]any)
	sr := adv["scheduledReboot"].(map[string]any)
	if gen["displayMode"] != "external_app" ||
		ext["mode"] != "multi" ||
		ext["homeButton"] != true ||
		ext["homeButtonPosition"] != "bottom-left" ||
		mp["blurFill"] != true ||
		appObj["backgroundColor"] != "#ffffff" ||
		disp["appTheme"] != "dark" ||
		sec["kioskEnabled"] != true ||
		sec["allowPowerButton"] != false ||
		sec["allowOverview"] != true ||
		sec["allowIntentLinks"] != true ||
		sec["returnMode"] != "button" ||
		sr["enabled"] != true ||
		sr["time"] != "03:30" ||
		len(sr["days"].([]any)) != 3 {
		t.Fatalf("normalized nested config mismatch: general=%v display=%v security=%v advanced=%v", gen, disp, sec, adv)
	}
	if len(gen["managedApps"].([]any)) != 1 {
		t.Fatalf("expected 1 managedApp in general.managedApps, got %v", gen["managedApps"])
	}

	// Verify serial_number & imei surfaced on DeviceSummary
	_, ovAfterHb, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/overview", admin, nil)
	dev0 := ovAfterHb["devices"].([]any)[0].(map[string]any)
	if dev0["serial_number"] != "HA2B9C01" || dev0["imei"] != "867530912345678" {
		t.Fatalf("expected serial_number and imei on DeviceSummary, got %v", dev0)
	}

	// History item should now be "sent"
	_, ov2, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/overview", admin, nil)
	if ov2["history"].([]any)[0].(map[string]any)["status"] != "sent" {
		t.Fatalf("expected config_push status=sent after delivery, got %v", ov2["history"])
	}

	// Device confirms config_version=1 -> history transitions to "success"
	_, hbConfirm, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat/", apiKey, map[string]any{
		"config_version": 1,
	})
	if hbConfirm["sync_action"] != "none" {
		t.Fatalf("expected sync_action=none after confirm, got %v", hbConfirm)
	}
	_, ov3, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/overview", admin, nil)
	if ov3["history"].([]any)[0].(map[string]any)["status"] != "success" {
		t.Fatalf("expected config_push status=success after confirm, got %v", ov3["history"])
	}

	// Push sensitive_config (remote PIN) -> appears in history without leaking plaintext PIN!
	code, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/admin/devices/"+devID+"/config", admin, map[string]any{
		"sensitive_config": map[string]any{"pin": "246810"},
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 sensitive_push, got %d", code)
	}
	_, ov4, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/overview", admin, nil)
	top := ov4["history"].([]any)[0].(map[string]any)
	if top["kind"] != "sensitive_push" || strings.Contains(top["summary"].(string), "246810") || strings.Contains(top["detail"].(string), "246810") {
		t.Fatalf("unexpected sensitive_push history entry: %v", top)
	}

	// Verify audit logs contain config.pushed, config.delivered, and config.applied
	_, alRes, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/audit-logs?category=config", admin, nil)
	actions := map[string]bool{}
	for _, raw := range alRes["logs"].([]any) {
		actions[raw.(map[string]any)["action"].(string)] = true
	}
	if !actions["config.pushed"] || !actions["config.delivered"] || !actions["config.applied"] {
		t.Fatalf("expected full audit lifecycle (pushed/delivered/applied), got %v", actions)
	}
}

func TestDriftAutoRemediationSaveAsProfileAndRollback(t *testing.T) {
	srv, err := app.New(app.Options{
		DataDir:    t.TempDir(),
		AdminToken: "admin-drift",
		QuietLogs:  true,
	})
	if err != nil {
		t.Fatalf("boot failed: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.App)
	defer ts.Close()
	client := ts.Client()
	admin := "admin-drift"

	// Enroll tablet and send initial heartbeat config
	_, tokRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/tokens", admin, map[string]any{})
	_, eRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/enroll/", "", map[string]any{"token": tokRes["token"].(string)})
	devID, apiKey := eRes["device_id"].(string), eRes["api_key"].(string)

	initialCfg := map[string]any{
		"general": map[string]any{
			"displayMode": "external_app",
			"externalApp": map[string]any{
				"mode":       "multi",
				"appearance": map[string]any{"backgroundColor": "#ffffff", "title": "Lab Tab"},
			},
		},
		"security": map[string]any{
			"kioskEnabled": true,
		},
	}
	_, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat/", apiKey, map[string]any{
		"config_version": 1,
		"config":         initialCfg,
	})

	// 1. Reverse-save device's live config as a ConfigProfile and bind it as managed
	code, profRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/devices/"+devID+"/save-as-profile", admin, map[string]any{
		"name":           "Golden Lab Template",
		"bind_to_device": true,
	})
	if code != http.StatusCreated || profRes["bound_to_device"] != true {
		t.Fatalf("expected 201 save-as-profile, got %d %v", code, profRes)
	}

	// Heartbeat with matching config -> no drift, sync_action: "none"
	code, hbClean, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat/", apiKey, map[string]any{
		"config_version": 1,
		"config":         initialCfg,
	})
	if code != http.StatusOK || hbClean["sync_action"] != "none" {
		t.Fatalf("expected clean sync_action=none, got %d %v", code, hbClean)
	}

	// 2. Simulate someone locally tampering on the tablet (kioskEnabled=false, backgroundColor=#000000)
	tamperedCfg := map[string]any{
		"general": map[string]any{
			"displayMode": "external_app",
			"externalApp": map[string]any{
				"mode":       "multi",
				"appearance": map[string]any{"backgroundColor": "#000000", "title": "Lab Tab"},
			},
		},
		"security": map[string]any{
			"kioskEnabled": false,
		},
	}
	code, hbDrift, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat/", apiKey, map[string]any{
		"config_version": 1,
		"config":         tamperedCfg,
	})
	if code != http.StatusOK || hbDrift["sync_action"] != "apply" || hbDrift["config_version"].(float64) != 2 {
		t.Fatalf("expected automatic drift remediation sync_action=apply v2, got %d %v", code, hbDrift)
	}
	remediated := hbDrift["config"].(map[string]any)
	if remediated["security"].(map[string]any)["kioskEnabled"] != true {
		t.Fatalf("expected drift remediation to restore security.kioskEnabled=true, got %v", remediated)
	}

	// Device confirms applying remediation -> drift clears back to false
	code, hbRecovered, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat/", apiKey, map[string]any{
		"config_version": 2,
		"config":         initialCfg,
	})
	if code != http.StatusOK || hbRecovered["sync_action"] != "none" {
		t.Fatalf("expected sync_action=none after drift recovered, got %d %v", code, hbRecovered)
	}

	// 3. Inspect config revision history -> should have 3 revisions (initial -> tampered with 2-field diff -> restored)
	code, revRes, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/devices/"+devID+"/config/revisions", admin, nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 config revisions, got %d", code)
	}
	revs := revRes["revisions"].([]any)
	if len(revs) != 3 {
		t.Fatalf("expected 3 deduplicated config revisions, got %d: %v", len(revs), revs)
	}
	tamperedRev := revs[1].(map[string]any)
	if len(tamperedRev["diff"].([]any)) != 2 {
		t.Fatalf("expected 2 field diffs on tampered revision, got %v", tamperedRev["diff"])
	}

	// 4. Rollback to the middle revision -> queues one-shot rollback push
	tamperedRevID := int(tamperedRev["id"].(float64))
	code, rbRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/devices/"+devID+"/config/revisions/"+strconv.Itoa(tamperedRevID)+"/rollback", admin, nil)
	if code != http.StatusOK || rbRes["config_version"].(float64) != 3 {
		t.Fatalf("expected 200 rollback v3, got %d %v", code, rbRes)
	}
	code, hbRb, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat/", apiKey, map[string]any{
		"config_version": 2,
		"config":         initialCfg,
	})
	if code != http.StatusOK || hbRb["sync_action"] != "apply" || hbRb["config_version"].(float64) != 3 {
		t.Fatalf("expected rollback delivered as v3, got %d %v", code, hbRb)
	}
	if hbRb["config"].(map[string]any)["security"].(map[string]any)["kioskEnabled"] != false {
		t.Fatalf("expected rolled-back snapshot security.kioskEnabled=false, got %v", hbRb["config"])
	}
}
