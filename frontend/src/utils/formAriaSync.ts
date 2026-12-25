/**
 * Synchronizes native :user-invalid validation states with ARIA attributes
 * (aria-invalid + conditional aria-describedby linking via data-error) and
 * announces newly surfaced field errors via a single page-level polite live region.
 * Also activates a WeakMap-based fallback when :user-invalid is unsupported.
 */
export function attachFormAriaSync(): () => void {
  const supportsUserInvalid =
    typeof CSS !== 'undefined' &&
    typeof CSS.supports === 'function' &&
    CSS.supports('selector(:user-invalid)');

  const announcer = document.createElement('div');
  announcer.setAttribute('aria-live', 'polite');
  announcer.className = 'visually-hidden';
  document.body.append(announcer);

  let announceTimer: number | undefined;
  let announcedField: Element | null = null;

  const flagged = new WeakSet<Element>();
  const announced = new WeakSet<Element>();
  const dirtyState = new WeakMap<
    Element,
    { hasInteracted: boolean; hasBlurred: boolean }
  >();

  const spokenText = (node: Element): string => {
    const copy = node.cloneNode(true) as Element;
    copy.querySelectorAll('[aria-hidden="true"]').forEach((n) => n.remove());
    copy
      .querySelectorAll('[role="img"][aria-label]')
      .forEach((n) => n.replaceWith(`${n.getAttribute('aria-label')}: `));
    return (copy.textContent || '').replace(/\s+/g, ' ').trim();
  };

  const linkError = (el: HTMLElement, shown: boolean) => {
    const errorId = el.dataset.error;
    if (!errorId) return;
    const ids = (el.getAttribute('aria-describedby') || '')
      .split(/\s+/)
      .filter((id) => id && id !== errorId);
    if (shown) ids.push(errorId);
    if (ids.length > 0) el.setAttribute('aria-describedby', ids.join(' '));
    else el.removeAttribute('aria-describedby');
  };

  const announceError = (el: HTMLElement) => {
    const errorId = el.dataset.error;
    if (!errorId) return;
    const errorEl = document.getElementById(errorId);
    if (!errorEl) return;
    const inputEl = el as HTMLInputElement;
    const label = inputEl.labels?.[0] ? `${spokenText(inputEl.labels[0])}: ` : '';
    window.clearTimeout(announceTimer);
    announcer.textContent = '';
    announcedField = el;
    announceTimer = window.setTimeout(() => {
      announcer.textContent = label + spokenText(errorEl);
    }, 500);
  };

  const isField = (el: EventTarget | null): el is HTMLElement =>
    el instanceof HTMLElement && el.matches('input, select, textarea');

  const syncAria = (el: HTMLElement, announce = false) => {
    const invalid = supportsUserInvalid
      ? el.matches(':user-invalid')
      : el.classList.contains('user-invalid-fallback');

    if (invalid) {
      if (announce && !announced.has(el)) {
        announceError(el);
        announced.add(el);
      }
      el.setAttribute('aria-invalid', 'true');
      linkError(el, true);
      flagged.add(el);
    } else if (flagged.has(el) || el.getAttribute('aria-invalid') !== 'true') {
      el.setAttribute('aria-invalid', 'false');
      linkError(el, false);
      flagged.delete(el);
      announced.delete(el);
      if (announcedField === el) {
        window.clearTimeout(announceTimer);
        announcer.textContent = '';
      }
    }
  };

  const updateFallbackState = (el: HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement) => {
    const valid = el.validity.valid;
    el.classList.toggle('user-invalid-fallback', !valid);
    el.classList.toggle('user-valid-fallback', valid);
    syncAria(el, !valid);
  };

  const initFieldDefaults = (root: ParentNode = document) => {
    root.querySelectorAll('input, select, textarea').forEach((node) => {
      if (node instanceof HTMLElement && !node.hasAttribute('aria-invalid')) {
        node.setAttribute('aria-invalid', 'false');
      }
    });
  };
  initFieldDefaults();

  const onBlur = (e: Event) => {
    if (!isField(e.target)) return;
    if (!supportsUserInvalid) {
      const state = dirtyState.get(e.target) ?? {
        hasInteracted: false,
        hasBlurred: false,
      };
      state.hasBlurred = true;
      dirtyState.set(e.target, state);
      if (state.hasInteracted) {
        updateFallbackState(e.target as HTMLInputElement);
      }
      return;
    }
    syncAria(e.target, true);
  };

  const onInput = (e: Event) => {
    if (!isField(e.target)) return;
    if (!supportsUserInvalid) {
      const state = dirtyState.get(e.target) ?? {
        hasInteracted: false,
        hasBlurred: false,
      };
      state.hasInteracted = true;
      dirtyState.set(e.target, state);
      if (state.hasBlurred) {
        updateFallbackState(e.target as HTMLInputElement);
      }
      return;
    }
    if (e.target.hasAttribute('aria-invalid')) {
      syncAria(e.target, false);
    }
  };

  const onChange = (e: Event) => {
    if (!isField(e.target)) return;
    if (!supportsUserInvalid) {
      const state = dirtyState.get(e.target) ?? {
        hasInteracted: false,
        hasBlurred: false,
      };
      state.hasInteracted = true;
      dirtyState.set(e.target, state);
      if (state.hasBlurred) {
        updateFallbackState(e.target as HTMLInputElement);
      }
      return;
    }
    syncAria(e.target, true);
  };

  const onInvalid = (e: Event) => {
    if (!isField(e.target)) return;
    announced.add(e.target);
    if (!supportsUserInvalid) {
      dirtyState.set(e.target, { hasInteracted: true, hasBlurred: true });
      updateFallbackState(e.target as HTMLInputElement);
      return;
    }
    syncAria(e.target, false);
  };

  const onReset = (e: Event) => {
    const form = e.target;
    if (!(form instanceof HTMLFormElement)) return;
    window.setTimeout(() => {
      for (const control of Array.from(form.elements)) {
        if (control instanceof HTMLElement && control.matches('input, select, textarea')) {
          dirtyState.delete(control);
          control.classList.remove('user-invalid-fallback', 'user-valid-fallback');
          syncAria(control, false);
        }
      }
    }, 0);
  };

  document.addEventListener('blur', onBlur, true);
  document.addEventListener('input', onInput);
  document.addEventListener('change', onChange, true);
  document.addEventListener('invalid', onInvalid, true);
  document.addEventListener('reset', onReset, true);

  return () => {
    document.removeEventListener('blur', onBlur, true);
    document.removeEventListener('input', onInput);
    document.removeEventListener('change', onChange, true);
    document.removeEventListener('invalid', onInvalid, true);
    document.removeEventListener('reset', onReset, true);
    window.clearTimeout(announceTimer);
    announcer.remove();
  };
}
