import type {ReactNode} from 'react';

// Islands are function components; never accepts any props type.
export type Island = (props: never) => ReactNode;

export type IslandLoaders = Record<string, () => Promise<Island>>;

// <react-island data-name data-props> mounts itself when the browser
// inserts it (first load, htmx swaps, history restore) and unmounts when it
// is removed, so htmx needs no event wiring.
export function defineIslands(
  loaders: IslandLoaders,
  tagName = 'react-island',
) {
  if (customElements.get(tagName)) return;

  customElements.define(
    tagName,
    class extends HTMLElement {
      #unmount: (() => void) | undefined;
      #mounting = false;

      connectedCallback() {
        void this.#mount();
      }

      disconnectedCallback() {
        // A move is a disconnect and a connect in one task.
        queueMicrotask(() => {
          if (this.isConnected) return;
          this.#unmount?.();
          this.#unmount = undefined;
          delete this.dataset.mounted;
        });
      }

      async #mount() {
        if (this.#unmount || this.#mounting) return;
        const name = this.dataset.name ?? '';
        const load = loaders[name];
        if (!load) {
          console.error(`unknown island "${name}"; keeping its fallback`);
          return;
        }
        this.#mounting = true;
        try {
          const props = JSON.parse(this.dataset.props ?? '{}') as unknown;
          const [Component, {mountIsland}] = await Promise.all([
            load(),
            import('./mount'),
          ]);
          if (!this.isConnected) return;
          this.#unmount = mountIsland(this, Component, props);
          this.dataset.mounted = '';
        } catch (err) {
          console.error(`island "${name}" failed to mount`, err);
        } finally {
          this.#mounting = false;
        }
      }
    },
  );
}
