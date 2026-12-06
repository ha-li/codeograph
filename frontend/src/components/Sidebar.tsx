import type { ReactNode } from 'react';

export interface NavItem {
  id: string;
  label: string;
  icon: ReactNode;
}

interface Props {
  items: NavItem[];
  active: string;
  onSelect: (id: string) => void;
  width: number;
}

export function Sidebar({ items, active, onSelect, width }: Props) {
  return (
    <aside className="sidebar" style={{ width }}>
      <div className="sidebar-brand">
        <img src="/codeograph.svg" alt="" className="sidebar-logo" />
        <span className="sidebar-name">Codeograph</span>
      </div>
      <nav className="sidebar-nav" aria-label="Main menu">
        {items.map((item) => (
          <button
            key={item.id}
            type="button"
            className={'nav-item' + (item.id === active ? ' is-active' : '')}
            aria-current={item.id === active ? 'page' : undefined}
            onClick={() => onSelect(item.id)}
          >
            <span className="nav-icon" aria-hidden="true">{item.icon}</span>
            <span className="nav-label">{item.label}</span>
          </button>
        ))}
      </nav>
    </aside>
  );
}
