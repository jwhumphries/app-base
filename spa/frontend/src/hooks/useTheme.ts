import {useState} from 'react';

export type Theme = 'light' | 'dark';

const storageKey = 'blank-slate-theme';

function currentTheme(): Theme {
  const set = document.documentElement.dataset.theme;
  if (set === 'light' || set === 'dark') return set;
  return window.matchMedia('(prefers-color-scheme: dark)').matches
    ? 'dark'
    : 'light';
}

// index.html applies the stored theme before first paint; this keeps it in
// sync when the user toggles.
export function useTheme() {
  const [theme, setTheme] = useState<Theme>(currentTheme);

  function toggle() {
    const next: Theme = theme === 'dark' ? 'light' : 'dark';
    document.documentElement.dataset.theme = next;
    try {
      localStorage.setItem(storageKey, next);
    } catch {
      // Storage is unavailable in some private modes; the theme still applies.
    }
    setTheme(next);
  }

  return {theme, toggle};
}
