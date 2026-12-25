package main_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"freekiosk-cloud/app"
)

func readWSJSON(t *testing.T, ctx context.Context, conn *websocket.Conn) map[string]any {
	t.Helper()
	rctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, data, err := conn.Read(rctx)
	if err != nil {
		t.Fatalf("ws read failed: %v", err)
	}
	out := map[string]any{}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("invalid ws json %q: %v", string(data), err)
	}
	return out
}

func TestDeviceAndAdminWebSocketRealtimePush(t *testing.T) {
	srv, err := app.New(app.Options{
		DataDir:       t.TempDir(),
		AdminToken:    "admin-ws-secret",
		PublicBaseURL: "https://cloud.example.com",
		QuietLogs:     true,
	})
	if err != nil {
		t.Fatalf("boot failed: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv.App)
	defer ts.Close()
	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http")
	client := ts.Client()
	admin := "admin-ws-secret"
	ctx := context.Background()

	// 1. Enroll a device
	_, tokRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/tokens", admin, map[string]any{"reusable": true})
	_, enr, _ := doJSON(t, client, http.MethodPost, ts.URL+"/api/v1/devices/enroll/", "", map[string]any{
		"token":       tokRes["token"],
		"device_info": map[string]any{"model": "Lenovo TB376FC"},
	})
	devID := enr["device_id"].(string)
	apiKey := enr["api_key"].(string)

	// 2. Unauthorized device WS upgrade must fail with HTTP 401
	_, badResp, badErr := websocket.Dial(ctx, wsBase+"/api/v1/devices/"+devID+"/ws", &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": []string{"Bearer wrong-key"}},
	})
	if badErr == nil || badResp == nil || badResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthorized device ws, got err=%v resp=%v", badErr, badResp)
	}

	// 3. Admin WS rejects invalid in-band auth token with custom close code 4401
	badAdminConn, _, err := websocket.Dial(ctx, wsBase+"/admin/ws", nil)
	if err != nil {
		t.Fatalf("admin ws dial failed: %v", err)
	}
	_ = badAdminConn.Write(ctx, websocket.MessageText, []byte(`{"type":"auth","token":"wrong"}`))
	_, _, closeErr := badAdminConn.Read(ctx)
	if websocket.CloseStatus(closeErr) != websocket.StatusCode(4401) {
		t.Fatalf("expected close code 4401 for bad admin auth, got %v (err=%v)", websocket.CloseStatus(closeErr), closeErr)
	}

	// 4. Connect authenticated Admin WS via in-band browser auth
	adminConn, _, err := websocket.Dial(ctx, wsBase+"/admin/ws", nil)
	if err != nil {
		t.Fatalf("admin ws dial failed: %v", err)
	}
	defer adminConn.CloseNow()
	if err := adminConn.Write(ctx, websocket.MessageText, []byte(`{"type":"auth","token":"`+admin+`"}`)); err != nil {
		t.Fatalf("write admin auth failed: %v", err)
	}
	authOk := readWSJSON(t, ctx, adminConn)
	if authOk["type"] != "auth_ok" {
		t.Fatalf("expected auth_ok, got %v", authOk)
	}

	// 5. Connect Device WS with Bearer device API key
	devConn, _, err := websocket.Dial(ctx, wsBase+"/api/v1/devices/"+devID+"/ws?transport=okhttp_ws", &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": []string{"Bearer " + apiKey}},
	})
	if err != nil {
		t.Fatalf("device ws dial failed: %v", err)
	}
	defer devConn.CloseNow()

	welcome := readWSJSON(t, ctx, devConn)
	if welcome["type"] != "connected" || welcome["device_id"] != devID {
		t.Fatalf("expected device welcome frame, got %v", welcome)
	}

	// Admin WS must immediately receive device.ws_connected event
	admEvt := readWSJSON(t, ctx, adminConn)
	if admEvt["type"] != "event" || admEvt["event"] != "device.ws_connected" || admEvt["device_id"] != devID {
		t.Fatalf("expected admin device.ws_connected event, got %v", admEvt)
	}

	// Overview must report ws_connected=true and transport="websocket"
	code, ov, _ := doJSON(t, client, http.MethodGet, ts.URL+"/admin/overview", admin, nil)
	if code != http.StatusOK || ov["ws_enabled"] != true || ov["ws_connected_devices"].(float64) != 1 {
		t.Fatalf("expected overview ws_connected_devices=1, got %d %v", code, ov)
	}
	devs := ov["devices"].([]any)
	d0 := devs[0].(map[string]any)
	if d0["ws_connected"] != true || d0["transport"] != "websocket" || d0["online"] != true {
		t.Fatalf("expected device ws_connected/websocket/online, got %v", d0)
	}

	// 6. Queue command -> device immediately receives poll_commands wake frame AND admin receives command.queued
	code, cmdRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/commands", admin, map[string]any{
		"device_id": devID,
		"type":      "screenshot",
	})
	if code != http.StatusCreated || cmdRes["ws_notified"].(float64) != 1 {
		t.Fatalf("expected ws_notified=1 on queue command, got %d %v", code, cmdRes)
	}
	devWake := readWSJSON(t, ctx, devConn)
	if devWake["type"] != "poll_commands" || devWake["command_type"] != "screenshot" {
		t.Fatalf("expected device poll_commands wake, got %v", devWake)
	}
	admCmdEvt := readWSJSON(t, ctx, adminConn)
	if admCmdEvt["event"] != "command.queued" {
		t.Fatalf("expected admin command.queued event, got %v", admCmdEvt)
	}

	// 7. Push config -> device immediately receives sync_now wake frame
	code, cfgRes, _ := doJSON(t, client, http.MethodPost, ts.URL+"/admin/devices/"+devID+"/config", admin, map[string]any{
		"sensitive_config": map[string]any{"pin": "4321"},
	})
	if code != http.StatusOK || cfgRes["ws_notified"] != true {
		t.Fatalf("expected ws_notified=true on config push, got %d %v", code, cfgRes)
	}
	cfgWake := readWSJSON(t, ctx, devConn)
	if cfgWake["type"] != "sync_now" {
		t.Fatalf("expected device sync_now wake on config push, got %v", cfgWake)
	}
	admCfgEvt := readWSJSON(t, ctx, adminConn)
	if admCfgEvt["event"] != "config.queued" {
		t.Fatalf("expected admin config.queued event, got %v", admCfgEvt)
	}

	// 8. Close device WS -> admin receives device.ws_disconnected
	_ = devConn.Close(websocket.StatusNormalClosure, "bye")
	admDiscEvt := readWSJSON(t, ctx, adminConn)
	if admDiscEvt["event"] != "device.ws_disconnected" || admDiscEvt["device_id"] != devID {
		t.Fatalf("expected admin device.ws_disconnected event, got %v", admDiscEvt)
	}
}
