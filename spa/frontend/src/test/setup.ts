import '@testing-library/jest-dom/vitest';
import {cleanup, configure} from '@testing-library/react';
import {afterEach} from 'vitest';

// The first dynamic import can take over the default 1s on a busy CI runner.
configure({asyncUtilTimeout: 10_000});

afterEach(() => {
  cleanup();
});
