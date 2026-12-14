// The one toast channel. The server renders a flash into #toasts, htmx
// swaps error alerts into it, and HX-Trigger "toast" events and islands'
// toast() calls append to it.

export type ToastLevel = 'info' | 'success' | 'warning' | 'error';

export interface ToastDetail {
  level: ToastLevel;
  message: string;
}

export const toastEvent = 'toast';

const levelClass: Record<ToastLevel, string> = {
  info: 'alert-info',
  success: 'alert-success',
  warning: 'alert-warning',
  error: 'alert-error',
};

export function toast(
  detail: ToastDetail,
  target: EventTarget = document.body,
) {
  target.dispatchEvent(new CustomEvent(toastEvent, {detail, bubbles: true}));
}

function isToastDetail(value: unknown): value is ToastDetail {
  return (
    typeof value === 'object' &&
    value !== null &&
    'level' in value &&
    typeof value.level === 'string' &&
    value.level in levelClass &&
    'message' in value &&
    typeof value.message === 'string'
  );
}

export function initToasts(doc: Document, dismissAfterMs = 5000) {
  const container = doc.getElementById('toasts');
  if (!container) return;

  const dismissLater = (el: Element) => {
    setTimeout(() => {
      el.remove();
    }, dismissAfterMs);
  };
  Array.from(container.children).forEach(dismissLater);
  new MutationObserver(records => {
    for (const record of records) {
      record.addedNodes.forEach(node => {
        if (node instanceof Element) dismissLater(node);
      });
    }
  }).observe(container, {childList: true});

  doc.body.addEventListener(toastEvent, event => {
    const detail = (event as CustomEvent<unknown>).detail;
    if (!isToastDetail(detail)) return;
    const alert = doc.createElement('div');
    alert.setAttribute('role', 'alert');
    alert.className = `alert ${levelClass[detail.level]}`;
    const text = doc.createElement('span');
    text.textContent = detail.message;
    alert.append(text);
    container.append(alert);
  });
}
