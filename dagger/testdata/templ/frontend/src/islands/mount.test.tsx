import {act} from 'react';
import {expect, it} from 'vitest';
import {mount} from './mount';

it('mounts a known island and skips unknown ones', async () => {
  document.body.innerHTML =
    '<react-island data-name="Counter"></react-island><react-island data-name="Nope"></react-island>';
  await act(async () => {
    mount(document);
  });
  const [known, unknown] = document.querySelectorAll('react-island');
  expect(known?.textContent).toBe('island clicks: 0');
  expect(unknown?.textContent).toBe('');
});
