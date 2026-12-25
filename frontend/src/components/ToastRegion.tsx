import { useEffect, useRef, type CSSProperties } from 'react';
import { AlertCircle, CheckCircle2, Info, TriangleAlert, X } from 'lucide-react';
import type { ToastMessage } from '../types/cloud';

interface ToastRegionProps {
  toasts: ToastMessage[];
  onDismiss: (id: string) => void;
}

declare global {
  interface Document {
    ariaNotify?: (message: string, options?: { priority?: 'normal' | 'high' }) => void;
  }
}

let polyfillRequested = false;

function ToastItem({
  toast,
  index,
  onDismiss,
}: {
  toast: ToastMessage;
  index: number;
  onDismiss: (id: string) => void;
}) {
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    // Defer showPopover safely until native API or polyfill has initialized
    const openNow = () => {
      try {
        if (typeof el.showPopover === 'function' && !el.matches(':popover-open')) {
          el.showPopover();
        }
      } catch {
        // Ignore if already open or top-layer unavailable
      }
    };
    openNow();
    const timer = window.setTimeout(openNow, 60);
    return () => {
      window.clearTimeout(timer);
      try {
        if (typeof el.hidePopover === 'function' && el.matches(':popover-open')) {
          el.hidePopover();
        }
      } catch {
        // Ignore on unmount
      }
    };
  }, []);

  const popoverAttrs = { popover: 'manual' } as Record<string, string>;
  const closeBtnAttrs = {
    popovertarget: `toast-${toast.id}`,
    popovertargetaction: 'hide',
  } as Record<string, string>;

  const Icon =
    toast.tone === 'success'
      ? CheckCircle2
      : toast.tone === 'error'
        ? AlertCircle
        : toast.tone === 'warning'
          ? TriangleAlert
          : Info;

  return (
    <div
      ref={ref}
      id={`toast-${toast.id}`}
      {...popoverAttrs}
      style={{ '--toast-index': index } as CSSProperties}
      className={`toast-card toast-card--${toast.tone}`}
      onToggle={(e) => {
        const evt = e.nativeEvent as ToggleEvent;
        if (evt.newState === 'closed') {
          onDismiss(toast.id);
        }
      }}
    >
      <Icon size={16} className="toast-card__icon" aria-hidden="true" />
      <span className="toast-card__text">{toast.text}</span>
      <button
        type="button"
        {...closeBtnAttrs}
        className="toast-card__close"
        aria-label="关闭通知"
        onClick={() => onDismiss(toast.id)}
      >
        <X size={14} aria-hidden="true" />
      </button>
    </div>
  );
}

/**
 * Persistent top-layer toast notification region using popover="manual",
 * conditional @oddbird/popover-polyfill loading, and ariaNotify() with a
 * pre-populated ARIA live region fallback.
 */
export function ToastRegion({ toasts, onDismiss }: ToastRegionProps) {
  const liveRef = useRef<HTMLDivElement>(null);
  const announcedIdsRef = useRef<Set<string>>(new Set());

  useEffect(() => {
    if (
      !polyfillRequested &&
      typeof HTMLElement !== 'undefined' &&
      !Object.hasOwn(HTMLElement.prototype, 'popover')
    ) {
      polyfillRequested = true;
      void import('@oddbird/popover-polyfill');
    }
  }, []);

  useEffect(() => {
    const latest = toasts[toasts.length - 1];
    if (!latest || announcedIdsRef.current.has(latest.id)) return;
    announcedIdsRef.current.add(latest.id);

    if (typeof document.ariaNotify === 'function') {
      document.ariaNotify(latest.text);
    } else if (liveRef.current) {
      liveRef.current.textContent = '';
      window.setTimeout(() => {
        if (liveRef.current) liveRef.current.textContent = latest.text;
      }, 30);
    }
  }, [toasts]);

  const handleDismiss = (id: string) => {
    const active = document.activeElement;
    const toastEl = document.getElementById(`toast-${id}`);
    const wasFocusedInside = Boolean(toastEl && active && toastEl.contains(active));
    const idx = toasts.findIndex((t) => t.id === id);
    const remaining = toasts.filter((t) => t.id !== id);
    onDismiss(id);

    if (wasFocusedInside && remaining.length > 0) {
      const nextToast = remaining[Math.min(idx, remaining.length - 1)];
      window.setTimeout(() => {
        const nextBtn = document.querySelector<HTMLButtonElement>(
          `#toast-${nextToast.id} .toast-card__close`,
        );
        nextBtn?.focus();
      }, 0);
    }
  };

  return (
    <>
      <p className="visually-hidden">屏幕阅读器通知播报</p>
      <div
        ref={liveRef}
        className="visually-hidden"
        aria-live="polite"
        aria-atomic="true"
      />
      <div className="toast-region" role="region" aria-label="系统通知">
        {toasts.map((toast, idx) => (
          <ToastItem key={toast.id} toast={toast} index={idx} onDismiss={handleDismiss} />
        ))}
      </div>
    </>
  );
}
