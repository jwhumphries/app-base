import {createElement, StrictMode} from 'react';
import type {FunctionComponent} from 'react';
import {createRoot} from 'react-dom/client';
import {ErrorBoundary} from '../components/ErrorBoundary';
import type {Island} from './element';

// Replaces the server-rendered fallback with the island. Loaded lazily, so
// pages without islands load no React.
export function mountIsland(
  el: HTMLElement,
  Component: Island,
  props: unknown,
): () => void {
  el.replaceChildren();
  const root = createRoot(el);
  root.render(
    <StrictMode>
      <ErrorBoundary>
        {createElement(Component as FunctionComponent<object>, props as object)}
      </ErrorBoundary>
    </StrictMode>,
  );
  return () => {
    root.unmount();
  };
}
