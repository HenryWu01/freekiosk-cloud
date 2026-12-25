import { useEffect, useRef, useState } from 'react';
import { buildAdminWsUrl } from '../api/client';

export type AdminWsState = 'disconnected' | 'connecting' | 'connected' | 'reconnecting';

export interface AdminWsEvent {
  type: string;
  event?: string;
  device_id?: string;
  server_time?: string;
  ws_devices?: number;
  detail?: Record<string, unknown>;
}

interface UseAdminWebSocketOptions {
  apiBaseUrl: string;
  adminToken: string;
  enabled: boolean;
  onEvent: (evt: AdminWsEvent) => void;
  onAuthFailed: () => void;
}

const BACKOFF_MS = [1000, 2000, 4000, 8000, 15000];
const PING_INTERVAL_MS = 25000;

export function useAdminWebSocket({
  apiBaseUrl,
  adminToken,
  enabled,
  onEvent,
  onAuthFailed,
}: UseAdminWebSocketOptions): AdminWsState {
  const [state, setState] = useState<AdminWsState>('disconnected');
  const onEventRef = useRef(onEvent);
  const onAuthFailedRef = useRef(onAuthFailed);
  onEventRef.current = onEvent;
  onAuthFailedRef.current = onAuthFailed;

  useEffect(() => {
    if (!enabled || !adminToken) {
      setState('disconnected');
      return;
    }

    let disposed = false;
    let ws: WebSocket | null = null;
    let reconnectTimer: number | null = null;
    let pingTimer: number | null = null;
    let attempt = 0;

    const clearTimers = () => {
      if (reconnectTimer !== null) {
        window.clearTimeout(reconnectTimer);
        reconnectTimer = null;
      }
      if (pingTimer !== null) {
        window.clearInterval(pingTimer);
        pingTimer = null;
      }
    };

    const closeSocket = () => {
      clearTimers();
      if (ws) {
        const cur = ws;
        ws = null;
        try {
          cur.onopen = null;
          cur.onmessage = null;
          cur.onclose = null;
          cur.onerror = null;
          cur.close(1000, 'client pause');
        } catch {
          // ignore close errors
        }
      }
    };

    const connect = () => {
      if (disposed || document.visibilityState === 'hidden') return;
      closeSocket();
      setState(attempt === 0 ? 'connecting' : 'reconnecting');

      const wsUrl = buildAdminWsUrl(apiBaseUrl);
      let socket: WebSocket;
      try {
        socket = new WebSocket(wsUrl);
      } catch {
        scheduleReconnect();
        return;
      }
      ws = socket;

      socket.onopen = () => {
        if (disposed || ws !== socket) return;
        // Authenticate in-band so ADMIN_TOKEN never appears in URLs or reverse-proxy logs
        socket.send(JSON.stringify({ type: 'auth', token: adminToken }));
      };

      socket.onmessage = (ev) => {
        if (disposed || ws !== socket || typeof ev.data !== 'string') return;
        let parsed: AdminWsEvent;
        try {
          parsed = JSON.parse(ev.data) as AdminWsEvent;
        } catch {
          return;
        }
        if (parsed.type === 'auth_ok') {
          attempt = 0;
          setState('connected');
          if (pingTimer !== null) window.clearInterval(pingTimer);
          pingTimer = window.setInterval(() => {
            if (ws === socket && socket.readyState === WebSocket.OPEN) {
              socket.send(JSON.stringify({ type: 'ping' }));
            }
          }, PING_INTERVAL_MS);
          onEventRef.current(parsed);
          return;
        }
        if (parsed.type === 'event') {
          onEventRef.current(parsed);
        }
      };

      socket.onerror = () => {
        // onclose handles reconnect cleanly
      };

      socket.onclose = (ev) => {
        if (ws === socket) {
          ws = null;
        }
        clearTimers();
        if (disposed) return;
        if (ev.code === 4401) {
          setState('disconnected');
          onAuthFailedRef.current();
          return;
        }
        if (document.visibilityState === 'hidden') {
          setState('disconnected');
          return;
        }
        scheduleReconnect();
      };
    };

    const scheduleReconnect = () => {
      if (disposed || document.visibilityState === 'hidden') return;
      const delay = BACKOFF_MS[Math.min(attempt, BACKOFF_MS.length - 1)];
      attempt += 1;
      setState('reconnecting');
      reconnectTimer = window.setTimeout(() => {
        reconnectTimer = null;
        connect();
      }, delay);
    };

    const handleVisibility = () => {
      if (disposed) return;
      if (document.visibilityState === 'hidden') {
        closeSocket();
        setState('disconnected');
      } else {
        attempt = 0;
        connect();
      }
    };

    document.addEventListener('visibilitychange', handleVisibility);
    connect();

    return () => {
      disposed = true;
      document.removeEventListener('visibilitychange', handleVisibility);
      closeSocket();
    };
  }, [apiBaseUrl, adminToken, enabled]);

  return state;
}
