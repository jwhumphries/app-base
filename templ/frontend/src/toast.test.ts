import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import {initToasts, toast, toastEvent} from './toast';

describe('toasts', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    document.body.innerHTML =
      '<div id="toasts"><div role="alert">flash from the server</div></div>';
    initToasts(document, 1000);
  });

  afterEach(() => {
    vi.useRealTimers();
    document.body.replaceChildren();
  });

  it('shows a toast() call as an alert', () => {
    toast({level: 'success', message: 'Saved <b>.'});

    const alert = document.querySelector('#toasts .alert-success');
    expect(alert?.textContent).toBe('Saved <b>.');
    expect(alert?.querySelector('b')).toBeNull();
  });

  it('shows an HX-Trigger toast event that bubbles from an element', () => {
    const button = document.createElement('button');
    document.body.append(button);

    button.dispatchEvent(
      new CustomEvent(toastEvent, {
        bubbles: true,
        detail: {level: 'error', message: 'Nope.', elt: button},
      }),
    );

    expect(document.querySelector('#toasts .alert-error')?.textContent).toBe(
      'Nope.',
    );
  });

  it('ignores malformed events', () => {
    document.body.dispatchEvent(
      new CustomEvent(toastEvent, {detail: {level: 'loud', message: 'x'}}),
    );

    expect(document.querySelectorAll('#toasts [role=alert]')).toHaveLength(1);
  });

  it('dismisses the flash and new toasts after a while', async () => {
    toast({level: 'info', message: 'Hi.'});
    await vi.advanceTimersByTimeAsync(1001);

    expect(document.getElementById('toasts')?.children).toHaveLength(0);
  });
});
