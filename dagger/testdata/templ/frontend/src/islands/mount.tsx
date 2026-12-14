import {createRoot} from 'react-dom/client';
import {Counter} from './Counter';

const islands = {Counter};

export function mount(root: ParentNode) {
  for (const el of root.querySelectorAll<HTMLElement>('react-island')) {
    const name = el.dataset.name;
    if (name === 'Counter') {
      const Island = islands[name];
      createRoot(el).render(<Island />);
    }
  }
}
