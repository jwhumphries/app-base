import {render, screen, waitFor} from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {describe, expect, it, vi} from 'vitest';
import {notesChanged} from '../events';
import {jsonResponse} from '../test/utils';
import {toastEvent} from '../toast';
import {NoteDuplicate} from './NoteDuplicate';

function listen(name: string) {
  const handler = vi.fn<(e: Event) => void>();
  document.body.addEventListener(name, handler);
  return handler;
}

describe('NoteDuplicate', () => {
  it('posts the note, then refreshes the list and toasts', async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn(() =>
      Promise.resolve(jsonResponse({id: 2, body: 'buy milk'}, 201)),
    );
    vi.stubGlobal('fetch', fetchMock);
    const changed = listen(notesChanged);
    const toasted = listen(toastEvent);
    render(<NoteDuplicate body="buy milk" />);

    await user.click(screen.getByRole('button', {name: 'Duplicate'}));

    await waitFor(() => {
      expect(changed).toHaveBeenCalledOnce();
    });
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/notes',
      expect.objectContaining({method: 'POST', body: '{"body":"buy milk"}'}),
    );
    expect((toasted.mock.calls[0]![0] as CustomEvent).detail).toEqual({
      level: 'success',
      message: 'Note duplicated.',
    });
  });

  it('toasts the server message on failure and refreshes nothing', async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      'fetch',
      vi.fn(() =>
        Promise.resolve(
          jsonResponse({message: 'Keep it under 1000 characters.'}, 422),
        ),
      ),
    );
    const changed = listen(notesChanged);
    const toasted = listen(toastEvent);
    render(<NoteDuplicate body="x" />);

    await user.click(screen.getByRole('button', {name: 'Duplicate'}));

    await waitFor(() => {
      expect(toasted).toHaveBeenCalled();
    });
    expect((toasted.mock.calls.at(-1)![0] as CustomEvent).detail).toEqual({
      level: 'error',
      message: 'Keep it under 1000 characters.',
    });
    expect(changed).not.toHaveBeenCalled();
    expect(screen.getByRole('button', {name: 'Duplicate'})).toBeEnabled();
  });
});
