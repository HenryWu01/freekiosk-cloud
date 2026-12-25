package controllers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"go.laravel.com/web"

	appmw "freekiosk-cloud/app/middleware"
	"freekiosk-cloud/app/models"
	"freekiosk-cloud/app/services"
)

func wsAcceptOptions() *websocket.AcceptOptions {
	return &websocket.AcceptOptions{
		// Auth is strictly token-based (Bearer header or in-band admin auth), never cookies.
		// Allowing any origin avoids spurious 403s behind LAN IPs, Vite proxy, and Android OkHttp.
		InsecureSkipVerify: true,
		CompressionMode:    websocket.CompressionDisabled,
	}
}

// DeviceWebSocket handles GET /api/v1/devices/{deviceId}/ws
// Authenticated via RequireDevice middleware (Authorization: Bearer <device_api_key>).
// Upgrades the connection using github.com/coder/websocket and maintains a real-time wake channel.
func DeviceWebSocket(r *web.Request) *web.Response {
	svc := services.From(r)
	dev := appmw.DeviceFrom(r)
	if dev == nil {
		return jsonErr(http.StatusUnauthorized, "Unauthorized device")
	}
	deviceID := dev.DeviceID
	transportHint := strings.TrimSpace(r.URL.Query().Get("transport"))
	if transportHint == "" {
		transportHint = "okhttp_ws"
	}

	return web.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, hr *http.Request) {
		conn, err := websocket.Accept(w, hr, wsAcceptOptions())
		if err != nil {
			return
		}
		defer conn.CloseNow()
		conn.SetReadLimit(64 * 1024)

		ctx, cancel := context.WithCancel(hr.Context())
		defer cancel()

		connID, sendCh := svc.WSHub.RegisterDevice(deviceID, conn, transportHint)
		defer func() {
			if svc.WSHub.UnregisterDevice(deviceID, connID) {
				svc.WSHub.BroadcastAdmin("device.ws_disconnected", deviceID, nil)
			}
		}()

		// Mark device online immediately and fire online recovery alert if needed
		now := time.Now().UTC()
		var freshDev models.Device
		if err := svc.DB.First(&freshDev, "device_id = ?", deviceID).Error; err == nil && freshDev.UnenrolledAt == nil {
			svc.NotifyOnlineRecovery(&freshDev)
			freshDev.LastSeenAt = &now
			freshDev.LastOnlineState = "online"
			freshDev.UpdatedAt = now
			_ = svc.DB.Save(&freshDev).Error
		}
		svc.WSHub.BroadcastAdmin("device.ws_connected", deviceID, map[string]any{
			"transport": transportHint,
		})

		// Send welcome frame + immediate catch-up wake if work was queued while offline
		pendingCount := svc.PendingCountFor(deviceID)
		_ = services.WriteJSONFrame(ctx, conn, map[string]any{
			"type":             "connected",
			"device_id":        deviceID,
			"pending_commands": pendingCount,
			"server_time":      services.FormatTime(now),
		})
		if freshDev.DeviceID != "" {
			if freshDev.ForceUnenroll || freshDev.PendingConfigJSON != "" || freshDev.PendingSensitiveConfigEnc != "" {
				svc.WSHub.NotifyDevice(deviceID, "sync_now", map[string]any{"reason": "catchup"})
			} else if pendingCount > 0 {
				svc.WSHub.NotifyDevice(deviceID, "poll_commands", map[string]any{"pending": pendingCount})
			}
		}

		// Writer + server-side ping keepalive goroutine
		go func() {
			ticker := time.NewTicker(services.WSPingInterval())
			defer ticker.Stop()
			defer cancel()

			for {
				select {
				case <-ctx.Done():
					return
				case raw, ok := <-sendCh:
					if !ok {
						return
					}
					wctx, wcancel := context.WithTimeout(ctx, services.WSWriteTimeout())
					err := conn.Write(wctx, websocket.MessageText, raw)
					wcancel()
					if err != nil {
						return
					}
				case <-ticker.C:
					pctx, pcancel := context.WithTimeout(ctx, services.WSPingTimeout())
					err := conn.Ping(pctx)
					pcancel()
					if err != nil {
						return
					}
				}
			}
		}()

		// Reader loop: handle optional client keepalive/hello messages and detect close
		for {
			msgType, payload, err := conn.Read(ctx)
			if err != nil {
				return
			}
			touchNow := time.Now().UTC()
			_ = svc.DB.Model(&models.Device{}).
				Where("device_id = ? AND unenrolled_at IS NULL", deviceID).
				Updates(map[string]any{"last_seen_at": &touchNow, "last_online_state": "online"}).Error

			if msgType != websocket.MessageText || len(payload) == 0 {
				continue
			}
			var msg struct {
				Type string `json:"type"`
			}
			if err := json.Unmarshal(payload, &msg); err != nil {
				continue
			}
			switch msg.Type {
			case "ping":
				svc.WSHub.NotifyDevice(deviceID, "pong", nil)
			case "hello":
				svc.WSHub.BroadcastAdmin("device.ws_hello", deviceID, nil)
			}
		}
	}))(r)
}

// AdminWebSocket handles GET /admin/ws for real-time Admin Console updates.
// Supports Authorization: Bearer <ADMIN_TOKEN> on upgrade OR in-band first-message auth
// (`{"type":"auth","token":"<ADMIN_TOKEN>"}`) so browser WebSocket clients never expose
// credentials in URL query strings.
func AdminWebSocket(r *web.Request) *web.Response {
	svc := services.From(r)
	headerAuthed := svc.IsAdminToken(r.BearerToken())

	return web.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, hr *http.Request) {
		conn, err := websocket.Accept(w, hr, wsAcceptOptions())
		if err != nil {
			return
		}
		defer conn.CloseNow()
		conn.SetReadLimit(16 * 1024)

		ctx, cancel := context.WithCancel(hr.Context())
		defer cancel()

		// Browser clients authenticate via the first text frame (avoids leaking token in URL/logs)
		if !headerAuthed {
			authCtx, authCancel := context.WithTimeout(ctx, services.WSAuthReadTimeout())
			msgType, payload, err := conn.Read(authCtx)
			authCancel()
			if err != nil || msgType != websocket.MessageText {
				_ = conn.Close(websocket.StatusCode(4401), "admin auth required")
				return
			}
			var authFrame struct {
				Type  string `json:"type"`
				Token string `json:"token"`
			}
			if err := json.Unmarshal(payload, &authFrame); err != nil || authFrame.Type != "auth" || !svc.IsAdminToken(authFrame.Token) {
				_ = conn.Close(websocket.StatusCode(4401), "invalid admin token")
				return
			}
		}

		connID, sendCh := svc.WSHub.RegisterAdmin(conn)
		defer svc.WSHub.UnregisterAdmin(connID)

		// Confirm auth + send current live counters
		if err := services.WriteJSONFrame(ctx, conn, map[string]any{
			"type":        "auth_ok",
			"server_time": services.FormatTime(time.Now().UTC()),
			"ws_devices":  svc.WSHub.ConnectedDeviceCount(),
			"ws_admins":   svc.WSHub.ConnectedAdminCount(),
		}); err != nil {
			return
		}

		// Writer + ping keepalive goroutine
		go func() {
			ticker := time.NewTicker(services.WSPingInterval())
			defer ticker.Stop()
			defer cancel()

			for {
				select {
				case <-ctx.Done():
					return
				case raw, ok := <-sendCh:
					if !ok {
						return
					}
					wctx, wcancel := context.WithTimeout(ctx, services.WSWriteTimeout())
					err := conn.Write(wctx, websocket.MessageText, raw)
					wcancel()
					if err != nil {
						return
					}
				case <-ticker.C:
					pctx, pcancel := context.WithTimeout(ctx, services.WSPingTimeout())
					err := conn.Ping(pctx)
					pcancel()
					if err != nil {
						return
					}
				}
			}
		}()

		// Reader loop: handle client ping and wait for disconnect
		for {
			msgType, payload, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if msgType != websocket.MessageText || len(payload) == 0 {
				continue
			}
			var msg struct {
				Type string `json:"type"`
			}
			if err := json.Unmarshal(payload, &msg); err == nil && msg.Type == "ping" {
				_ = services.WriteJSONFrame(ctx, conn, map[string]any{
					"type":        "pong",
					"server_time": services.FormatTime(time.Now().UTC()),
					"ws_devices":  svc.WSHub.ConnectedDeviceCount(),
				})
			}
		}
	}))(r)
}
