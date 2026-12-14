import {screen, waitFor, within} from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {describe, expect, it, vi} from 'vitest';
import type {Note} from '../api/types';
import {jsonResponse, renderWithProviders} from '../test/utils';
import {NotesPage} from './NotesPage';

function note(id: number, body: string): Note {
  return {id, body, createdAt: '2026-12-14T12:00:00Z'};
}

// A fake of the notes API at the network edge, routed by method and URL.
function stubNotesApi(initial: Note[]) {
  let notes = [...initial];
  let nextId = 100;
  const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
    const url = input instanceof Request ? input.url : String(input);
    const method = init?.method ?? 'GET';
    if (method === 'GET' && url === '/api/notes') {
      return Promise.resolve(jsonResponse(notes));
    }
    if (method === 'POST' && url === '/api/notes') {
      const {body} = JSON.parse(String(init?.body)) as {body: string};
      const created = note(nextId++, body);
      notes = [created, ...notes];
      return Promise.resolve(jsonResponse(created, 201));
    }
    const deleted = /^\/api\/notes\/(\d+)$/.exec(url);
    if (method === 'DELETE' && deleted) {
      notes = notes.filter(n => String(n.id) !== deleted[1]);
      return Promise.resolve(new Response(null, {status: 204}));
    }
    return Promise.resolve(jsonResponse({message: 'unexpected'}, 500));
  });
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

describe('NotesPage', () => {
  it('lists notes from the API', async () => {
    stubNotesApi([note(1, 'buy milk'), note(2, 'call mum')]);
    renderWithProviders(<NotesPage />);

    expect(await screen.findByText('buy milk')).toBeInTheDocument();
    expect(screen.getByText('call mum')).toBeInTheDocument();
  });

  it('shows an empty state', async () => {
    stubNotesApi([]);
    renderWithProviders(<NotesPage />);

    expect(await screen.findByText('No notes yet.')).toBeInTheDocument();
  });

  it('creates a note and clears the form', async () => {
    const user = userEvent.setup();
    stubNotesApi([]);
    renderWithProviders(<NotesPage />);
    await screen.findByText('No notes yet.');

    await user.type(screen.getByLabelText('New note'), 'water plants');
    await user.click(screen.getByRole('button', {name: 'Add note'}));

    expect(await screen.findByText('water plants')).toBeInTheDocument();
    expect(screen.getByLabelText('New note')).toHaveValue('');
  });

  it('deletes a note after confirming in the dialog', async () => {
    const user = userEvent.setup();
    const fetchMock = stubNotesApi([note(1, 'buy milk')]);
    renderWithProviders(<NotesPage />);

    await user.click(
      await screen.findByRole('button', {name: 'Delete note: buy milk'}),
    );
    const dialog = screen.getByRole('dialog', {name: 'Delete this note?'});
    await user.click(within(dialog).getByRole('button', {name: 'Delete'}));

    expect(await screen.findByText('No notes yet.')).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/notes/1',
      expect.objectContaining({method: 'DELETE'}),
    );
  });

  it('cancelling the dialog keeps the note', async () => {
    const user = userEvent.setup();
    const fetchMock = stubNotesApi([note(1, 'buy milk')]);
    renderWithProviders(<NotesPage />);

    await user.click(
      await screen.findByRole('button', {name: 'Delete note: buy milk'}),
    );
    await user.click(
      within(screen.getByRole('dialog')).getByRole('button', {name: 'Cancel'}),
    );

    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
    expect(screen.getByText('buy milk')).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('shows the server error with a retry', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => Promise.resolve(jsonResponse({message: 'db down'}, 500))),
    );
    renderWithProviders(<NotesPage />);

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Could not load notes: db down',
    );
    expect(screen.getByRole('button', {name: 'Retry'})).toBeInTheDocument();
  });
});
