import { useEffect, useState } from 'react'
import { AppTile } from '../bindings/github.com/ha-li/codeograph/internal/app';
import { Sidebar, type NavItem } from './components/Sidebar';
import { useResizableWidth } from './hooks/useResizableWidth';
import { Home } from './pages/Home';
import { Placeholder } from './pages/Placeholder';

const iconProps = {
  viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 2,
  strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const,
};

const NAV: NavItem[] = [
  {
    id: 'home',
    label: 'Home',
    icon: <svg {...iconProps}><path d="M3 10.5 12 3l9 7.5"/><path d="M5 9.5V21h14V9.5"/></svg>,
  },
  {
    id: 'diagrams',
    label: 'Diagrams',
    icon: <svg {...iconProps}><rect x="3" y="3" width="7" height="6" rx="1"/><rect x="14" y="15" width="7" height="6" rx="1"/><rect x="14" y="3" width="7" height="6" rx="1"/><path d="M10 6h4M17.5 9v6"/></svg>,
  },
  {
    id: 'settings',
    label: 'Settings',
    icon: <svg {...iconProps}><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>,
  },
];

function App() {
  const [page, setPage] = useState('home');
  // The version comes from the Go binary, so it matches what the build stamped.
  const [version, setVersion] = useState('');
  const { width, dragging, separatorProps } = useResizableWidth({
    initial: 220,
    min: 160,
    max: 420,
    reserve: 420,
    storageKey: 'codeograph.sidebarWidth',
  });

  useEffect(() => {
    AppTile.Version().then(setVersion).catch(console.error);
  }, []);

  return (
    <div className={'layout' + (dragging ? ' is-resizing' : '')}>
      <Sidebar items={NAV} active={page} onSelect={setPage} width={width} />
      <div className={'resizer' + (dragging ? ' is-dragging' : '')} {...separatorProps} />

      <main className="main">
        <div className="main-content">
          {page === 'home' && <Home />}
          {page === 'diagrams' && (
            <Placeholder title="Diagrams" description="Import a repository to generate its architecture diagram." />
          )}
          {page === 'settings' && (
            <Placeholder title="Settings" description="App preferences will live here." />
          )}
        </div>

        <hr className="footer-divider"/>
        <footer className="footer">
          <span className="footer-version">Codeograph{version && ` v${version}`}</span>
        </footer>
      </main>
    </div>
  )
}

export default App
