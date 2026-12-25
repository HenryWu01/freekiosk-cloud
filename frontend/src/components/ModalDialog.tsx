import { useEffect, useId, useRef, type ReactNode } from 'react';
import { X } from 'lucide-react';

interface ModalDialogProps {
  open: boolean;
  title: string;
  subtitle?: string;
  wide?: boolean;
  onClose: () => void;
  children: ReactNode;
  footer?: ReactNode;
}

/**
 * Accessible native modal <dialog> using showModal() and closedby="any"
 * with a Safari backdrop hit-test fallback when closedBy is unsupported.
 */
export function ModalDialog({
  open,
  title,
  subtitle,
  wide = false,
  onClose,
  children,
  footer,
}: ModalDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleId = useId();

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open) {
      if (!dialog.open) {
        dialog.showModal();
      }
    } else if (dialog.open) {
      dialog.close();
    }
  }, [open]);

  // Fallback for browsers without native closedby="any" support (e.g. Safari)
  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog || 'closedBy' in HTMLDialogElement.prototype) return;

    const handleBackdropClick = (event: MouseEvent) => {
      if (event.target !== dialog) return;
      const rect = dialog.getBoundingClientRect();
      const insideContent =
        rect.top <= event.clientY &&
        event.clientY <= rect.top + rect.height &&
        rect.left <= event.clientX &&
        event.clientX <= rect.left + rect.width;
      if (!insideContent) {
        dialog.close();
      }
    };

    dialog.addEventListener('click', handleBackdropClick);
    return () => dialog.removeEventListener('click', handleBackdropClick);
  }, []);

  const closedByProps = { closedby: 'any' } as Record<string, string>;

  return (
    <dialog
      ref={dialogRef}
      {...closedByProps}
      aria-labelledby={titleId}
      className={`modal-dialog${wide ? ' modal-dialog--wide' : ''}`}
      onClose={onClose}
    >
      <div className="modal-dialog__header">
        <div>
          <h2 id={titleId} className="modal-dialog__title">
            {title}
          </h2>
          {subtitle ? <p className="modal-dialog__subtitle">{subtitle}</p> : null}
        </div>
        <button
          type="button"
          className="icon-btn"
          onClick={() => dialogRef.current?.close()}
          aria-label="关闭弹窗"
        >
          <X size={18} aria-hidden="true" />
        </button>
      </div>
      <div className="modal-dialog__body">{children}</div>
      {footer ? <div className="modal-dialog__footer">{footer}</div> : null}
    </dialog>
  );
}
