package main_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"freekiosk-cloud/app"
	"freekiosk-cloud/app/models"
)

func doJSON(t *testing.T, client *http.Client, method, url, bearer string, body any) (int, map[string]any, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, url, err)
	}
	defer res.Body.Close()
	rawResp, _ := io.ReadAll(res.Body)
	var parsed map[string]any
	_ = json.Unmarshal(rawResp, &parsed)
	return res.StatusCode, parsed, rawResp
}

func makeFakeAPK(size int) []byte {
	buf := make([]byte, size)
	buf[0], buf[1], buf[2], buf[3] = 0x50, 0x4b, 0x03, 0x04 // ZIP PK\x03\x04
	copy(buf[4:], []byte("AndroidManifest.xml"))
	return buf
}

func TestFullDeviceProtocolAndSilentOTA(t *testing.T) {
	dataDir := t.TempDir()
	srv, err := app.New(app.Options{
		DataDir:       dataDir,
		AdminToken:    "test-admin-secret",
		PublicBaseURL: "https://kiosk-ota.example.local",
		OrgName:       "Lab Fleet",
		QuietLogs:     true,
	})
	if err != nil {
		t.Fatalf("boot server: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv.App)
	defer ts.Close()
	client := ts.Client()
	admin := "test-admin-secret"

	// 1. Admin auth enforcement
	code, _, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/overview", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without admin token, got %d", code)
	}

	// 2. Create one-time enrollment token
	code, tokRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/tokens", admin, map[string]any{
		"reusable":  false,
		"ttl_hours": 1,
		"note":      "Lenovo Tab 01",
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 201 creating token, got %d: %v", code, tokRes)
	}
	enrollToken, _ := tokRes["token"].(string)
	if enrollToken == "" {
		t.Fatalf("missing token in response: %v", tokRes)
	}

	// 3. Enroll device (using FreeKiosk's exact trailing-slash URL!)
	code, enrollRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/enroll/", "", map[string]any{
		"token": enrollToken,
		"device_info": map[string]any{
			"model":           "TB321FU",
			"manufacturer":    "Lenovo",
			"android_version": "15",
			"app_version":     "2.2.1-beta.3",
			"capabilities":    []string{"device_owner", "kiosk_mode"},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 enroll, got %d: %v", code, enrollRes)
	}
	deviceID, _ := enrollRes["device_id"].(string)
	apiKey, _ := enrollRes["api_key"].(string)
	if deviceID == "" || apiKey == "" || enrollRes["organization_name"] != "Lab Fleet" {
		t.Fatalf("unexpected enroll payload: %v", enrollRes)
	}

	// One-time token reuse must be rejected
	code, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/enroll/", "", map[string]any{
		"token": enrollToken,
	})
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 reusing one-time token, got %d", code)
	}

	// 4. Heartbeat preserves local/ADB config (sync_action: "none", no playlist_version)
	code, hbRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+deviceID+"/heartbeat/", apiKey, map[string]any{
		"battery":        map[string]any{"level": 92, "charging": true},
		"config_version": 0,
		"config": map[string]any{
			"display_mode":         "external_app",
			"multi_app_appearance": map[string]any{"backgroundColor": "#ffffff"},
			"empty_preserved":      "",
		},
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 heartbeat, got %d: %v", code, hbRes)
	}
	if hbRes["sync_action"] != "none" {
		t.Fatalf("expected sync_action=none, got %v", hbRes["sync_action"])
	}
	if _, hasPlaylist := hbRes["playlist_version"]; hasPlaylist {
		t.Fatalf("playlist_version must be omitted so Digital Signage is untouched")
	}
	if hbRes["pending_commands"].(float64) != 0 {
		t.Fatalf("expected 0 pending_commands, got %v", hbRes["pending_commands"])
	}

	// Verify reported ADB config kept empty string losslessly
	code, cfgRes, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/devices/"+deviceID+"/config", admin, nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 reading config, got %d", code)
	}
	reportedCfg := cfgRes["config"].(map[string]any)
	if reportedCfg["empty_preserved"] != "" {
		t.Fatalf("expected empty string preserved in config, got %#v", reportedCfg["empty_preserved"])
	}

	// 5. APK upload validation + valid raw binary upload
	smallReq, _ := http.NewRequest(http.MethodPut, ts.URL+"/admin/apks/too-small.apk", bytes.NewReader([]byte("PK\x03\x04tiny")))
	smallReq.Header.Set("Authorization", "Bearer "+admin)
	smallResp, err := client.Do(smallReq)
	if err != nil {
		t.Fatalf("small apk put failed: %v", err)
	}
	smallResp.Body.Close()
	if smallResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for <50KB APK, got %d", smallResp.StatusCode)
	}

	apkBytes := makeFakeAPK(64 * 1024)
	putReq, _ := http.NewRequest(http.MethodPut, ts.URL+"/admin/apks/freekiosk-2.2.2.apk", bytes.NewReader(apkBytes))
	putReq.Header.Set("Authorization", "Bearer "+admin)
	putReq.Header.Set("Content-Type", "application/vnd.android.package-archive")
	putResp, err := client.Do(putReq)
	if err != nil {
		t.Fatalf("upload apk failed: %v", err)
	}
	putResp.Body.Close()
	if putResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 uploading APK, got %d", putResp.StatusCode)
	}

	// 6. Queue silent OTA APK update
	code, updRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/updates", admin, map[string]any{
		"device_id":    deviceID,
		"package_name": "com.freekiosk",
		"version_name": "2.2.2",
		"apk_filename": "freekiosk-2.2.2.apk",
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 201 queuing update, got %d: %v", code, updRes)
	}
	if updRes["warning"] != nil {
		t.Fatalf("expected no HTTPS warning when PUBLIC_BASE_URL is https://, got %v", updRes["warning"])
	}

	// Heartbeat reports pending_commands == 1
	code, hbRes, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+deviceID+"/heartbeat/", apiKey, map[string]any{})
	if code != http.StatusOK || hbRes["pending_commands"].(float64) != 1 {
		t.Fatalf("expected pending_commands=1, got status=%d body=%v", code, hbRes)
	}

	// Device polls GET /api/v1/devices/{deviceId}/updates/ -> receives JSON array
	code, _, rawUpdates := doJSON(t, client, http.MethodGet, ts.URL+"/api/v1/devices/"+deviceID+"/updates/", apiKey, nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 updates poll, got %d: %s", code, string(rawUpdates))
	}
	var updates []map[string]any
	if err := json.Unmarshal(rawUpdates, &updates); err != nil || len(updates) != 1 {
		t.Fatalf("expected 1 queued update array item, got err=%v raw=%s", err, string(rawUpdates))
	}
	updateCmdID := updates[0]["command_id"].(string)
	dlURL := updates[0]["download_url"].(string)
	if !strings.HasPrefix(dlURL, "https://kiosk-ota.example.local/api/v1/apks/freekiosk-2.2.2.apk") {
		t.Fatalf("unexpected download_url: %s", dlURL)
	}

	// Second poll returns empty JSON array [] (not null!)
	code, _, rawUpdates2 := doJSON(t, client, http.MethodGet, ts.URL+"/api/v1/devices/"+deviceID+"/updates/", apiKey, nil)
	if code != http.StatusOK || strings.TrimSpace(string(rawUpdates2)) != "[]" {
		t.Fatalf("expected empty JSON array [], got %d %s", code, string(rawUpdates2))
	}

	// Authenticated APK download works with device API key and rejects unauthenticated requests
	unauthReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/apks/freekiosk-2.2.2.apk", nil)
	unauthResp, _ := client.Do(unauthReq)
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated APK download, got %d", unauthResp.StatusCode)
	}

	dlReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/apks/freekiosk-2.2.2.apk", nil)
	dlReq.Header.Set("Authorization", "Bearer "+apiKey)
	dlResp, err := client.Do(dlReq)
	if err != nil {
		t.Fatalf("apk download failed: %v", err)
	}
	downloaded, _ := io.ReadAll(dlResp.Body)
	dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK || len(downloaded) != len(apkBytes) {
		t.Fatalf("expected 200 + %d bytes, got %d + %d bytes", len(apkBytes), dlResp.StatusCode, len(downloaded))
	}

	// Device reports OTA install success
	code, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/commands/"+updateCmdID+"/result/", apiKey, map[string]any{
		"status": "success",
		"result": map[string]any{"installed_package": "com.freekiosk"},
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 reporting OTA result, got %d", code)
	}

	// 7. Generic remote command + multipart screenshot upload
	code, cmdQueueRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/commands", admin, map[string]any{
		"device_id": deviceID,
		"type":      "screenshot",
		"params":    map[string]any{},
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 201 queuing screenshot cmd, got %d: %v", code, cmdQueueRes)
	}

	code, cmdsRes, _ := doJSON(t, client, http.MethodGet, ts.URL+"/api/v1/devices/"+deviceID+"/commands/", apiKey, nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 polling commands, got %d", code)
	}
	cmds := cmdsRes["commands"].([]any)
	if len(cmds) != 1 {
		t.Fatalf("expected 1 command, got %d", len(cmds))
	}
	cmdID := cmds[0].(map[string]any)["id"].(string)

	// Upload multipart PNG screenshot
	var mpBuf bytes.Buffer
	mpWriter := multipart.NewWriter(&mpBuf)
	part, _ := mpWriter.CreateFormFile("image", "screen.png")
	fakePNG := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 1}
	_, _ = part.Write(fakePNG)
	_ = mpWriter.Close()

	shotReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/devices/"+deviceID+"/screenshot/", &mpBuf)
	shotReq.Header.Set("Authorization", "Bearer "+apiKey)
	shotReq.Header.Set("Content-Type", mpWriter.FormDataContentType())
	shotResp, err := client.Do(shotReq)
	if err != nil {
		t.Fatalf("screenshot upload failed: %v", err)
	}
	shotResp.Body.Close()
	if shotResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 screenshot upload, got %d", shotResp.StatusCode)
	}

	// Admin fetches screenshot
	getShotReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/admin/devices/"+deviceID+"/screenshot", nil)
	getShotReq.Header.Set("Authorization", "Bearer "+admin)
	getShotResp, err := client.Do(getShotReq)
	if err != nil {
		t.Fatalf("admin get screenshot failed: %v", err)
	}
	shotBytes, _ := io.ReadAll(getShotResp.Body)
	getShotResp.Body.Close()
	if getShotResp.StatusCode != http.StatusOK || !bytes.Equal(shotBytes, fakePNG) {
		t.Fatalf("expected matching screenshot PNG, got status=%d len=%d", getShotResp.StatusCode, len(shotBytes))
	}

	// Report command success
	code, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/commands/"+cmdID+"/result/", apiKey, map[string]any{
		"status": "success",
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 reporting command result, got %d", code)
	}

	// 8. Optional one-shot config push applies once, then reverts to sync_action: "none"
	code, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/admin/devices/"+deviceID+"/config", admin, map[string]any{
		"config": map[string]any{"kiosk_enabled": true},
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 queueing one-shot config, got %d", code)
	}

	code, hbApply, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+deviceID+"/heartbeat/", apiKey, map[string]any{
		"config_version": 0,
	})
	if code != http.StatusOK || hbApply["sync_action"] != "apply" || hbApply["config_version"].(float64) != 1 {
		t.Fatalf("expected sync_action=apply version=1, got %v", hbApply)
	}

	// Device confirms version 1 -> server clears pending config and reverts to sync_action="none"
	code, hbBackToNone, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+deviceID+"/heartbeat/", apiKey, map[string]any{
		"config_version": 1,
	})
	if code != http.StatusOK || hbBackToNone["sync_action"] != "none" {
		t.Fatalf("expected sync_action=none after confirm, got %v", hbBackToNone)
	}
}

func TestGORMPersistenceAcrossRestartAndUnenroll(t *testing.T) {
	dataDir := t.TempDir()

	// Boot 1: enroll a device
	srv1, err := app.New(app.Options{
		DataDir:    dataDir,
		AdminToken: "persist-admin",
		QuietLogs:  true,
	})
	if err != nil {
		t.Fatalf("boot 1 failed: %v", err)
	}
	ts1 := httptest.NewServer(srv1.App)
	c1 := ts1.Client()

	_, tokRes, _ := doJSON(t, c1, http.MethodPost, ts1.URL+"/admin/tokens", "persist-admin", map[string]any{"reusable": true})
	_, enrollRes, _ := doJSON(t, c1, http.MethodPost, ts1.URL+"/api/v1/devices/enroll/", "", map[string]any{
		"token": tokRes["token"].(string),
	})
	deviceID := enrollRes["device_id"].(string)
	apiKey := enrollRes["api_key"].(string)

	ts1.Close()
	_ = srv1.Close()

	// Boot 2: re-open same SQLite DB; device credentials MUST survive restart!
	srv2, err := app.New(app.Options{
		DataDir:    dataDir,
		AdminToken: "persist-admin",
		QuietLogs:  true,
	})
	if err != nil {
		t.Fatalf("boot 2 failed: %v", err)
	}
	defer srv2.Close()
	ts2 := httptest.NewServer(srv2.App)
	defer ts2.Close()
	c2 := ts2.Client()

	code, hbRes, _ := doJSON(t, c2, http.MethodPost, ts2.URL+"/api/v1/devices/"+deviceID+"/heartbeat/", apiKey, map[string]any{
		"config_version": 2,
	})
	if code != http.StatusOK || hbRes["sync_action"] != "none" {
		t.Fatalf("expected enrolled device to survive restart, got %d %v", code, hbRes)
	}

	// Device-initiated unenroll revokes credentials immediately
	code, _, _ = doJSON(t, c2, http.MethodPost, ts2.URL+"/api/v1/devices/"+deviceID+"/unenroll/", apiKey, nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 unenroll, got %d", code)
	}

	code, _, _ = doJSON(t, c2, http.MethodPost, ts2.URL+"/api/v1/devices/"+deviceID+"/heartbeat/", apiKey, map[string]any{})
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after unenroll, got %d", code)
	}
}

func TestThirdPartyOTAWarningAndForceUnenroll(t *testing.T) {
	dataDir := t.TempDir()
	srv, err := app.New(app.Options{
		DataDir:    dataDir,
		AdminToken: "admin-3p",
		QuietLogs:  true,
	})
	if err != nil {
		t.Fatalf("boot failed: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.App)
	defer ts.Close()
	client := ts.Client()

	// Create token & enroll WITHOUT trailing slash (both forms must work)
	_, tokRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/tokens", "admin-3p", map[string]any{"reusable": false})
	code, enrollRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/enroll", "", map[string]any{
		"token": tokRes["token"].(string),
	})
	if code != http.StatusOK {
		t.Fatalf("expected 200 enroll without trailing slash, got %d", code)
	}
	devID := enrollRes["device_id"].(string)
	apiKey := enrollRes["api_key"].(string)

	// Reject non-HTTPS external download_url
	code, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/admin/updates", "admin-3p", map[string]any{
		"device_id":    devID,
		"package_name": "com.example.kioskapp",
		"download_url": "http://insecure.example/app.apk",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 for http:// external download_url, got %d", code)
	}

	// Queue external https:// third-party app OTA
	code, updRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/updates", "admin-3p", map[string]any{
		"device_id":    devID,
		"package_name": "com.example.kioskapp",
		"version_name": "3.1.0",
		"download_url": "https://cdn.example.com/app-3.1.0.apk",
	})
	if code != http.StatusCreated || updRes["warning"] != nil {
		t.Fatalf("expected 201 with nil warning for https:// URL, got %d %v", code, updRes)
	}

	// Queue force-unenroll -> heartbeat returns force_unenroll: true and revokes device
	code, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/admin/devices/"+devID+"/force-unenroll", "admin-3p", nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 force-unenroll, got %d", code)
	}
	code, hbRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat", apiKey, map[string]any{})
	if code != http.StatusOK || hbRes["force_unenroll"] != true {
		t.Fatalf("expected force_unenroll=true, got %d %v", code, hbRes)
	}
	code, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat", apiKey, map[string]any{})
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after force_unenroll took effect, got %d", code)
	}
}

func TestSensitiveConfigEncryptionAndCommandAlignment(t *testing.T) {
	dataDir := t.TempDir()
	srv, err := app.New(app.Options{
		DataDir:    dataDir,
		AdminToken: "admin-sec",
		QuietLogs:  true,
	})
	if err != nil {
		t.Fatalf("boot failed: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.App)
	defer ts.Close()
	client := ts.Client()

	// Enroll device
	_, tokRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/tokens", "admin-sec", map[string]any{"reusable": false})
	_, enrollRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/enroll/", "", map[string]any{
		"token": tokRes["token"].(string),
	})
	devID := enrollRes["device_id"].(string)
	apiKey := enrollRes["api_key"].(string)

	// 1. Heartbeat reports config + sensitive_config (matching CloudSyncService.ts)
	code, hbRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat/", apiKey, map[string]any{
		"network": map[string]any{
			"wifi_ssid":           "Lab-5G",
			"wifi_signal_dbm":     -48,
			"ethernet_connected":  false,
			"cellular_connected":  true,
			"cellular_carrier":    "CMCC",
			"cellular_network_type": "5G",
		},
		"app": map[string]any{
			"device_owner": true,
			"kiosk_mode":   true,
			"capabilities": []string{"device_owner", "kiosk_mode", "signage_web"},
		},
		"system": map[string]any{
			"app_version":        "2.2.1-beta.3",
			"form_factor":        "tablet",
			"free_storage_mb":    24500,
			"free_memory_mb":     3100,
			"uptime_seconds":     7200,
			"timezone":           "Asia/Shanghai",
			"utc_offset_minutes": 480,
		},
		"config_version": 1,
		"config": map[string]any{
			"display_mode":         "external_app",
			"multi_app_appearance": map[string]any{"backgroundColor": "#ffffff"},
		},
		"sensitive_config": map[string]any{
			"pin":                   nil,
			"mqttPassword":          "super-mqtt-pass-99",
			"restApiKey":            "fk-rest-secret-key",
			"httpBasicAuthPassword": "",
		},
	})
	if code != http.StatusOK || hbRes["sync_action"] != "none" {
		t.Fatalf("expected 200 sync_action=none, got %d %v", code, hbRes)
	}

	// Verify DB column holds AES-256-GCM ciphertext, NOT plaintext!
	var dbDev models.Device
	if err := srv.Service.DB.First(&dbDev, "device_id = ?", devID).Error; err != nil {
		t.Fatalf("read db device: %v", err)
	}
	if !strings.HasPrefix(dbDev.SensitiveConfigEnc, "enc:v1:") {
		t.Fatalf("expected enc:v1: ciphertext in DB, got %q", dbDev.SensitiveConfigEnc)
	}
	if strings.Contains(dbDev.SensitiveConfigEnc, "super-mqtt-pass-99") || strings.Contains(dbDev.SensitiveConfigEnc, "fk-rest-secret-key") {
		t.Fatalf("plaintext secret leaked into DB column")
	}

	// Default admin GET masks secrets; ?reveal_secrets=1 decrypts them
	code, cfgMasked, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/devices/"+devID+"/config", "admin-sec", nil)
	if code != http.StatusOK || cfgMasked["sensitive_config"] != nil {
		t.Fatalf("expected masked response without reveal_secrets, got %d %v", code, cfgMasked)
	}
	summary := cfgMasked["sensitive_config_summary"].(map[string]any)
	if summary["has_mqtt_password"] != true || summary["has_rest_api_key"] != true || summary["has_http_basic_auth_password"] != false {
		t.Fatalf("unexpected sensitive summary: %v", summary)
	}

	code, cfgRevealed, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/devices/"+devID+"/config?reveal_secrets=1", "admin-sec", nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 reveal_secrets, got %d", code)
	}
	revealed := cfgRevealed["sensitive_config"].(map[string]any)
	if revealed["mqttPassword"] != "super-mqtt-pass-99" || revealed["restApiKey"] != "fk-rest-secret-key" {
		t.Fatalf("unexpected decrypted secrets: %v", revealed)
	}

	// 2. Push ONLY sensitive_config (remote PIN reset) -> heartbeat echoes existing config + decrypted sensitive_config
	code, pushRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/devices/"+devID+"/config", "admin-sec", map[string]any{
		"sensitive_config": map[string]any{
			"pin":          "987654",
			"mqttPassword": "rotated-mqtt-password",
		},
	})
	if code != http.StatusOK || pushRes["config_version"].(float64) != 2 {
		t.Fatalf("expected 200 version=2 pushing sensitive_config, got %d %v", code, pushRes)
	}

	code, hbApply, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat/", apiKey, map[string]any{
		"config_version": 1,
	})
	if code != http.StatusOK || hbApply["sync_action"] != "apply" || hbApply["config_version"].(float64) != 2 {
		t.Fatalf("expected sync_action=apply version=2, got %d %v", code, hbApply)
	}
	echoedCfg, ok := hbApply["config"].(map[string]any)
	echoedGen, _ := echoedCfg["general"].(map[string]any)
	if !ok || echoedGen["displayMode"] != "external_app" {
		t.Fatalf("expected existing config echoed (normalized) alongside sensitive_config so CloudSyncService applies it, got %v", hbApply["config"])
	}
	pushedSens, ok := hbApply["sensitive_config"].(map[string]any)
	if !ok || pushedSens["pin"] != "987654" || pushedSens["mqttPassword"] != "rotated-mqtt-password" {
		t.Fatalf("unexpected pushed sensitive_config: %v", hbApply["sensitive_config"])
	}

	// Confirming version 2 clears pending sensitive config and reverts to sync_action="none"
	code, hbDone, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/"+devID+"/heartbeat/", apiKey, map[string]any{
		"config_version": 2,
	})
	if code != http.StatusOK || hbDone["sync_action"] != "none" || hbDone["sensitive_config"] != nil {
		t.Fatalf("expected sync_action=none & nil sensitive_config after confirm, got %d %v", code, hbDone)
	}

	// 3. Command alignment: launch_app uses package_name, add_wifi_network delivers real password but masks history
	code, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/admin/commands", "admin-sec", map[string]any{
		"device_id": devID,
		"type":      "launch_app",
		"params":    map[string]any{"package": "com.example.kioskapp"},
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 201 launch_app with legacy package alias normalized, got %d", code)
	}
	code, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/admin/commands", "admin-sec", map[string]any{
		"device_id": devID,
		"type":      "add_wifi_network",
		"params":    map[string]any{"ssid": "Lab-Backup", "password": "wifi-secret-password"},
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 201 add_wifi_network, got %d", code)
	}
	code, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/admin/commands", "admin-sec", map[string]any{
		"device_id": devID,
		"type":      "play_sound",
		"params":    map[string]any{"url": "https://cdn.example.com/alert.mp3"},
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 201 play_sound, got %d", code)
	}
	code, _, _ = doJSON(t, client, http.MethodPost, ts.URL+"/admin/commands", "admin-sec", map[string]any{
		"device_id": devID,
		"type":      "audio_stop",
		"params":    map[string]any{},
	})
	if code != http.StatusCreated {
		t.Fatalf("expected 201 audio_stop, got %d", code)
	}

	// Poll commands as device -> verify launch_app has package_name & add_wifi_network has real password
	code, cmdsRes, _ := doJSON(t, client, http.MethodGet, ts.URL+"/api/v1/devices/"+devID+"/commands/", apiKey, nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 commands poll, got %d", code)
	}
	cmds := cmdsRes["commands"].([]any)
	if len(cmds) != 4 {
		t.Fatalf("expected 4 commands, got %d", len(cmds))
	}
	launchParams := cmds[0].(map[string]any)["params"].(map[string]any)
	if launchParams["package_name"] != "com.example.kioskapp" {
		t.Fatalf("expected launch_app params.package_name=com.example.kioskapp, got %v", launchParams)
	}
	wifiParams := cmds[1].(map[string]any)["params"].(map[string]any)
	if wifiParams["ssid"] != "Lab-Backup" || wifiParams["password"] != "wifi-secret-password" {
		t.Fatalf("expected real wifi credentials delivered to device, got %v", wifiParams)
	}

	// Overview history MUST mask Wi-Fi password
	_, ovRes, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/overview", "admin-sec", nil)
	for _, rawItem := range ovRes["history"].([]any) {
		item := rawItem.(map[string]any)
		if item["kind"] == "add_wifi_network" {
			detail := item["detail"].(string)
			if strings.Contains(detail, "wifi-secret-password") {
				t.Fatalf("Wi-Fi password leaked in admin overview history: %s", detail)
			}
		}
	}
}
