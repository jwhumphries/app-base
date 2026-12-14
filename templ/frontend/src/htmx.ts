import type htmx from 'htmx.org';
import {toast} from './toast';

interface SwapDetail {
  xhr: XMLHttpRequest;
  shouldSwap: boolean;
}

// The Go error handler retargets its alert into #toasts. Any other error
// response (a proxy error page, say) must not land in the page.
export function guardErrorSwap(detail: SwapDetail): boolean {
  const {status} = detail.xhr;
  if (status < 400 || status === 422) return false;
  if (detail.xhr.getResponseHeader('HX-Retarget')) return false;
  detail.shouldSwap = false;
  return true;
}

export function configureHtmx(h: typeof htmx, doc: Document) {
  h.config.includeIndicatorStyles = false;
  h.config.responseHandling = [
    {code: '204', swap: false},
    {code: '[23]..', swap: true},
    {code: '422', swap: true},
    {code: '[45]..', swap: true, error: true},
    {code: '...', swap: false},
  ];

  doc.addEventListener('htmx:beforeSwap', event => {
    const detail = (event as CustomEvent<SwapDetail>).detail;
    if (guardErrorSwap(detail)) {
      toast({
        level: 'error',
        message: `Request failed (${detail.xhr.status}).`,
      });
    }
  });
  doc.addEventListener('htmx:sendError', () => {
    toast({level: 'error', message: 'Could not reach the server.'});
  });
}
