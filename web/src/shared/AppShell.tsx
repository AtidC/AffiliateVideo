import { NavLink, Outlet } from 'react-router-dom';

const destinations = [
  { label: 'สร้าง', icon: '＋', path: '/create' },
  { label: 'โปรเจกต์', icon: '▤', path: '/projects' },
  { label: 'กระเป๋าเงิน', icon: '◈', path: '/wallet' },
  { label: 'ตัวละคร', icon: '☺', path: '/characters' },
];

export function AppShell() {
  return (
    <div className="app-shell">
      <aside className="side-nav">
        <div className="brand">AffiliateVideo</div>
        <nav>
          {destinations.map((d) => (
            <NavLink
              key={d.path}
              to={d.path}
              className={({ isActive }) => (isActive ? 'active' : '')}
            >
              <span className="nav-icon">{d.icon}</span>
              <span>{d.label}</span>
            </NavLink>
          ))}
        </nav>
      </aside>
      <main className="app-main">
        <Outlet />
      </main>
      <nav className="bottom-nav">
        <div className="bottom-nav-inner">
          {destinations.map((d) => (
            <NavLink
              key={d.path}
              to={d.path}
              className={({ isActive }) => (isActive ? 'active' : '')}
            >
              <span className="nav-icon">{d.icon}</span>
              <span>{d.label}</span>
            </NavLink>
          ))}
        </div>
      </nav>
    </div>
  );
}
