import {fireEvent, render, screen} from '@testing-library/react';
import {expect, it} from 'vitest';
import {App} from './App';

it('counts clicks', () => {
  render(<App />);
  fireEvent.click(screen.getByRole('button'));
  expect(screen.getByRole('button').textContent).toBe('fixture clicks: 1');
});
