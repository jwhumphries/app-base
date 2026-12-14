import {describe, expect, it} from 'vitest';
import {guardErrorSwap} from './htmx';

function detail(status: number, retarget: string | null = null) {
  const xhr = {
    status,
    getResponseHeader: (name: string) =>
      name === 'HX-Retarget' ? retarget : null,
  } as XMLHttpRequest;
  return {xhr, shouldSwap: true};
}

describe('guardErrorSwap', () => {
  it.each([200, 422])('lets a %i response swap', status => {
    const d = detail(status);
    expect(guardErrorSwap(d)).toBe(false);
    expect(d.shouldSwap).toBe(true);
  });

  it('lets the error handler swap its alert into #toasts', () => {
    const d = detail(404, '#toasts');
    expect(guardErrorSwap(d)).toBe(false);
    expect(d.shouldSwap).toBe(true);
  });

  it('blocks other error pages', () => {
    const d = detail(502);
    expect(guardErrorSwap(d)).toBe(true);
    expect(d.shouldSwap).toBe(false);
  });
});
