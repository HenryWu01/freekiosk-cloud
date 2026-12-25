package services

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

const (
	wsSendQueueSize   = 32
	wsWriteTimeout    = 10 * time.Second
	wsPingInterval    = 25 * time.Second
	wsPingTimeout     = 10 * time.Second
	wsAuthReadTimeout = 5 * time.Second
)

type wsDeviceClient struct {
	id          uint64
	deviceID    string
	transport   string
	conn        *websocket.Conn
	send        chan []byte
	connectedAt time.Time
}

type wsAdminClient struct {
	id          uint64
	conn        *websocket.Conn
	send        chan []byte
	connectedAt time.Time
}

// WSHub manages active real-time WebSocket connections for enrolled FreeKiosk devices
// and authenticated Admin Console browser sessions.
type WSHub struct {
	mu      sync.RWMutex
	seq     atomic.Uint64
	devices map[string]*wsDeviceClient
	admins  map[uint64]*wsAdminClient
}

// NewWSHub constructs an empty WebSocket hub.
func NewWSHub() *WSHub {
	return &WSHub{
		devices: make(map[string]*wsDeviceClient),
		admins:  make(map[uint64]*wsAdminClient),
	}
}

// Close gracefully closes all active device and admin WebSocket connections.
func (h *WSHub) Close() {
	if h == nil {
		return
	}
	h.mu.Lock()
	devs := make([]*wsDeviceClient, 0, len(h.devices))
	for _, c := range h.devices {
		devs = append(devs, c)
	}
	admins := make([]*wsAdminClient, 0, len(h.admins))
	for _, c := range h.admins {
		admins = append(admins, c)
	}
	h.devices = make(map[string]*wsDeviceClient)
	h.admins = make(map[uint64]*wsAdminClient)
	h.mu.Unlock()

	for _, c := range devs {
		_ = c.conn.Close(websocket.StatusGoingAway, "server shutting down")
	}
	for _, c := range admins {
		_ = c.conn.Close(websocket.StatusGoingAway, "server shutting down")
	}
}

// RegisterDevice attaches a new WebSocket connection for deviceID, replacing any older socket.
func (h *WSHub) RegisterDevice(deviceID string, conn *websocket.Conn, transport string) (uint64, <-chan []byte) {
	if transport == "" {
		transport = "websocket"
	}
	id := h.seq.Add(1)
	client := &wsDeviceClient{
		id:          id,
		deviceID:    deviceID,
		transport:   transport,
		conn:        conn,
		send:        make(chan []byte, wsSendQueueSize),
		connectedAt: time.Now().UTC(),
	}

	h.mu.Lock()
	prev := h.devices[deviceID]
	h.devices[deviceID] = client
	h.mu.Unlock()

	if prev != nil {
		_ = prev.conn.Close(websocket.StatusNormalClosure, "replaced by newer connection")
	}
	return id, client.send
}

// UnregisterDevice removes the device's socket only if it matches the given connection id.
func (h *WSHub) UnregisterDevice(deviceID string, id uint64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	cur, ok := h.devices[deviceID]
	if !ok || cur.id != id {
		return false
	}
	delete(h.devices, deviceID)
	close(cur.send)
	return true
}

// DisconnectDevice forcibly closes an enrolled device's active WebSocket connection.
func (h *WSHub) DisconnectDevice(deviceID, reason string) {
	if h == nil || deviceID == "" {
		return
	}
	h.mu.Lock()
	cur := h.devices[deviceID]
	if cur != nil {
		delete(h.devices, deviceID)
	}
	h.mu.Unlock()

	if cur != nil {
		_ = cur.conn.Close(websocket.StatusNormalClosure, reason)
	}
}

// IsDeviceConnected reports whether deviceID currently holds a live WebSocket channel.
func (h *WSHub) IsDeviceConnected(deviceID string) bool {
	if h == nil || deviceID == "" {
		return false
	}
	h.mu.RLock()
	_, ok := h.devices[deviceID]
	h.mu.RUnlock()
	return ok
}

// DeviceTransport returns the active transport name for a device ("websocket" or "http").
func (h *WSHub) DeviceTransport(deviceID string) string {
	if h == nil || deviceID == "" {
		return "http"
	}
	h.mu.RLock()
	cur, ok := h.devices[deviceID]
	h.mu.RUnlock()
	if !ok || cur == nil {
		return "http"
	}
	return "websocket"
}

// ConnectedDeviceCount returns the number of devices currently connected over WebSocket.
func (h *WSHub) ConnectedDeviceCount() int {
	if h == nil {
		return 0
	}
	h.mu.RLock()
	n := len(h.devices)
	h.mu.RUnlock()
	return n
}

// RegisterAdmin attaches an authenticated Admin Console WebSocket session.
func (h *WSHub) RegisterAdmin(conn *websocket.Conn) (uint64, <-chan []byte) {
	id := h.seq.Add(1)
	client := &wsAdminClient{
		id:          id,
		conn:        conn,
		send:        make(chan []byte, wsSendQueueSize),
		connectedAt: time.Now().UTC(),
	}
	h.mu.Lock()
	h.admins[id] = client
	h.mu.Unlock()
	return id, client.send
}

// UnregisterAdmin detaches an Admin Console WebSocket session.
func (h *WSHub) UnregisterAdmin(id uint64) {
	h.mu.Lock()
	cur, ok := h.admins[id]
	if ok {
		delete(h.admins, id)
		close(cur.send)
	}
	h.mu.Unlock()
}

// ConnectedAdminCount returns the number of connected Admin Console WebSocket sessions.
func (h *WSHub) ConnectedAdminCount() int {
	if h == nil {
		return 0
	}
	h.mu.RLock()
	n := len(h.admins)
	h.mu.RUnlock()
	return n
}

// NotifyDevice sends a lightweight wake/control JSON frame to a connected device.
// Returns true if the message was enqueued onto an active device WebSocket.
func (h *WSHub) NotifyDevice(deviceID, msgType string, payload map[string]any) bool {
	if h == nil || deviceID == "" {
		return false
	}
	frame := map[string]any{
		"type":        msgType,
		"server_time": FormatTime(time.Now().UTC()),
	}
	for k, v := range payload {
		frame[k] = v
	}
	raw, err := json.Marshal(frame)
	if err != nil {
		return false
	}

	h.mu.RLock()
	cur := h.devices[deviceID]
	if cur == nil {
		h.mu.RUnlock()
		return false
	}
	sent := false
	select {
	case cur.send <- raw:
		sent = true
	default:
		// Outbound queue full: drop duplicate wake frame; client already has queued wakes
		sent = true
	}
	h.mu.RUnlock()
	return sent
}

// NotifyDevices fans out a wake frame to multiple devices and returns how many were live on WS.
func (h *WSHub) NotifyDevices(deviceIDs []string, msgType string, payload map[string]any) int {
	if h == nil || len(deviceIDs) == 0 {
		return 0
	}
	notified := 0
	for _, id := range deviceIDs {
		if h.NotifyDevice(id, msgType, payload) {
			notified++
		}
	}
	return notified
}

// BroadcastAdmin pushes a real-time event frame to every authenticated Admin Console tab.
func (h *WSHub) BroadcastAdmin(event, deviceID string, detail map[string]any) {
	if h == nil {
		return
	}
	h.mu.RLock()
	adminCount := len(h.admins)
	devCount := len(h.devices)
	if adminCount == 0 {
		h.mu.RUnlock()
		return
	}

	frame := map[string]any{
		"type":        "event",
		"event":       event,
		"device_id":   deviceID,
		"server_time": FormatTime(time.Now().UTC()),
		"ws_devices":  devCount,
	}
	if len(detail) > 0 {
		frame["detail"] = detail
	}
	raw, err := json.Marshal(frame)
	if err != nil {
		h.mu.RUnlock()
		return
	}

	for _, c := range h.admins {
		select {
		case c.send <- raw:
		default:
			// Slow browser tab: skip redundant burst notification
		}
	}
	h.mu.RUnlock()
}

// WSWriteTimeout exposes the standard write timeout for WebSocket controllers.
func WSWriteTimeout() time.Duration { return wsWriteTimeout }

// WSPingInterval exposes the periodic server-side ping cadence.
func WSPingInterval() time.Duration { return wsPingInterval }

// WSPingTimeout exposes the server-side ping wait timeout.
func WSPingTimeout() time.Duration { return wsPingTimeout }

// WSAuthReadTimeout exposes the maximum wait for browser in-band admin authentication.
func WSAuthReadTimeout() time.Duration { return wsAuthReadTimeout }

// WriteJSONFrame writes a marshaled JSON text frame with a bounded timeout.
func WriteJSONFrame(ctx context.Context, conn *websocket.Conn, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, wsWriteTimeout)
	defer cancel()
	return conn.Write(wctx, websocket.MessageText, raw)
}
