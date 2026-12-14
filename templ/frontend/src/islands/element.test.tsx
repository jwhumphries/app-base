import {screen, waitFor} from '@testing-library/react';
import {useEffect} from 'react';
import {afterEach, describe, expect, it, vi} from 'vitest';
import {defineIslands} from './element';

const unmounted = vi.fn();

function Greeting({name}: {name: string}) {
  useEffect(() => unmounted, []);
  return <p>hello {name}</p>;
}

const tag = 'test-island';
defineIslands({Greeting: () => Promise.resolve(Greeting)}, tag);

function island(name: string, props: object): HTMLElement {
  const el = document.createElement(tag);
  el.dataset.name = name;
  el.dataset.props = JSON.stringify(props);
  el.innerHTML = '<span>fallback</span>';
  return el;
}

describe('island element', () => {
  afterEach(() => {
    document.body.replaceChildren();
    unmounted.mockClear();
  });

  it('mounts with its props and replaces the fallback', async () => {
    const el = island('Greeting', {name: 'Ada'});
    document.body.append(el);

    expect(await screen.findByText('hello Ada')).toBeInTheDocument();
    expect(el).toHaveAttribute('data-mounted');
    expect(screen.queryByText('fallback')).not.toBeInTheDocument();
  });

  it('unmounts when removed, as after an htmx swap', async () => {
    const el = island('Greeting', {name: 'Ada'});
    document.body.append(el);
    await screen.findByText('hello Ada');

    el.remove();

    await waitFor(() => {
      expect(unmounted).toHaveBeenCalled();
    });
    expect(el).not.toHaveAttribute('data-mounted');
  });

  it('stays mounted when moved within the page', async () => {
    const el = island('Greeting', {name: 'Ada'});
    const other = document.createElement('div');
    document.body.append(el, other);
    await screen.findByText('hello Ada');
    // StrictMode runs effect cleanups once on mount.
    unmounted.mockClear();

    other.append(el);
    await Promise.resolve();

    expect(unmounted).not.toHaveBeenCalled();
    expect(screen.getByText('hello Ada')).toBeInTheDocument();
  });

  it('mounts again when a swapped-in copy arrives', async () => {
    document.body.append(island('Greeting', {name: 'Ada'}));
    await screen.findByText('hello Ada');

    document.body.replaceChildren(island('Greeting', {name: 'Grace'}));

    expect(await screen.findByText('hello Grace')).toBeInTheDocument();
    expect(screen.queryByText('hello Ada')).not.toBeInTheDocument();
  });

  it('keeps the fallback for an unknown island', () => {
    const error = vi.spyOn(console, 'error').mockImplementation(() => {});
    document.body.append(island('Nope', {}));

    expect(screen.getByText('fallback')).toBeInTheDocument();
    expect(error).toHaveBeenCalledWith(
      'unknown island "Nope"; keeping its fallback',
    );
  });
});
