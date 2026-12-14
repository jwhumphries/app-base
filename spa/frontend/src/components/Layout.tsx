import {Link, Outlet} from 'react-router';
import {useTheme} from '../hooks/useTheme';

export function Layout() {
  return (
    <>
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:absolute focus:p-2"
      >
        Skip to main content
      </a>
      <header className="navbar bg-base-200 px-4">
        <Link to="/" className="text-xl font-semibold">
          Blank Slate
        </Link>
        <div className="ml-auto">
          <ThemeToggle />
        </div>
      </header>
      <main id="main" className="container mx-auto max-w-2xl p-4">
        <Outlet />
      </main>
    </>
  );
}

function ThemeToggle() {
  const {theme, toggle} = useTheme();
  const next = theme === 'dark' ? 'light' : 'dark';
  return (
    <button type="button" className="btn btn-ghost btn-sm" onClick={toggle}>
      Switch to {next} theme
    </button>
  );
}
