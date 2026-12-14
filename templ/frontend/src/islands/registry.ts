import type {ReactNode} from 'react';
import type {NoteDuplicateProps} from './NoteDuplicate';

// Island name to props. Each name matches a typed constructor in
// internal/views/island.go.
export interface IslandProps {
  NoteDuplicate: NoteDuplicateProps;
}

export type IslandRegistry = {
  [Name in keyof IslandProps]: () => Promise<
    (props: IslandProps[Name]) => ReactNode
  >;
};

// One lazy chunk per island.
export const islands: IslandRegistry = {
  NoteDuplicate: () => import('./NoteDuplicate').then(m => m.NoteDuplicate),
};
