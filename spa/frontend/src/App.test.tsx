import {screen} from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {describe, expect, it, vi} from 'vitest';
import {App} from './App';
import {jsonResponse, renderWithProviders} from './test/utils';

describe('App routes', () => {
  it('renders the not-found page for an unknown path', () => {
    renderWithProviders(<App />, {route: '/no/such/page'});

    expect(
      screen.getByRole('heading', {name: 'Page not found'}),
    ).toBeInTheDocument();
  });

  it('links from the not-found page back to the notes', async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      'fetch',
      vi.fn(() => Promise.resolve(jsonResponse([]))),
    );
    renderWithProviders(<App />, {route: '/missing'});

    await user.click(screen.getByRole('link', {name: 'Back to notes'}));

    expect(
      await screen.findByRole('heading', {name: 'Notes'}),
    ).toBeInTheDocument();
  });
});
