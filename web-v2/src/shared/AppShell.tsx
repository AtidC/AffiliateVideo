import { createContext, useContext, useEffect, useRef, useState } from 'react';
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { Icon, type IconName } from './ui/Icon';
import { getCreationStep } from './ui/Stepper';
import { formatWalletPill, useWallet } from '../features/wallet/WalletContext';

export interface TopbarOverride {
  title?: string;
  subtitle?: string | null;
}

const TopbarOverrideContext = createContext<((override: TopbarOverride | null) => void) | null>(null);

/** Lets a child route dynamically override AppShell's topbar title/subtitle. */
export function useTopbarOverride(override: TopbarOverride | null) {
  const setOverride = useContext(TopbarOverrideContext);
  const title = override?.title;
  const hasSubtitle = override !== null && 'subtitle' in override;
  const subtitle = override?.subtitle;

  useEffect(() => {
    if (!setOverride) return;
    if (title === undefined && !hasSubtitle) {
      setOverride(null);
      return;
    }
    setOverride(hasSubtitle ? { title, subtitle } : { title });
    return () => setOverride(null);
  }, [setOverride, title, hasSubtitle, subtitle]);
}

interface Destination {
  label: string;
  icon: IconName;
  path: string;
  isFab?: boolean;
}

const destinations: Destination[] = [
  { label: 'คลัง', icon: 'video', path: '/videos' },
  { label: 'สร้าง', icon: 'plusCircle', path: '/create', isFab: true },
  { label: 'ตัดต่อ', icon: 'scissors', path: '/editor' },
  { label: 'ฉัน', icon: 'character', path: '/wallet' },
];

/**
 * Bottom nav is visible only on the four main routes. It hides on creation
 * sub-routes so it never overlaps the sticky primary CTA.
 */
export function shouldShowBottomNav(pathname: string): boolean {
  return (
    pathname === '/create' ||
    pathname === '/videos' ||
    pathname === '/wallet' ||
    pathname === '/characters'
  );
}

function shouldRenderShellBottomNav(pathname: string): boolean {
  return pathname === '/videos' || pathname === '/wallet' || pathname === '/characters';
}

function ownsCustomTopbar(pathname: string): boolean {
  return (
    pathname === '/videos' ||
    pathname === '/create' ||
    getCreationStep(pathname) === 2
  );
}

function isCreationSubRoute(pathname: string): boolean {
  const step = getCreationStep(pathname);
  return step !== null && step >= 2;
}

function readLocationFrom(state: unknown): string | null {
  if (!state || typeof state !== 'object') return null;
  const from = (state as { from?: unknown }).from;
  if (typeof from !== 'string') return null;
  if (!from.startsWith('/') || from.startsWith('//')) return null;
  return from;
}

/**
 * Resolves the destination of the topbar back button for creation sub-routes.
 * On `/prompt`, honors `location.state.from` (persists across reloads), falls
 * back to the previous in-app pathname, and defaults to `/videos`.
 */
export function resolveBackTarget(
  pathname: string,
  state: unknown,
  previousPathname?: string | null,
): string {
  if (getCreationStep(pathname) === 2) {
    const from = readLocationFrom(state);
    if (from && from.split('?')[0] !== pathname) {
      return from;
    }
    if (previousPathname === '/create') return '/create';
    if (previousPathname === '/videos') return '/videos';
    if (previousPathname && previousPathname.includes('/result')) {
      return previousPathname;
    }
    return '/videos';
  }
  return '/videos';
}

export function AppShell() {
  const location = useLocation();
  const navigate = useNavigate();
  const { wallet, loading, error } = useWallet();
  const [topbarOverride, setTopbarOverride] = useState<TopbarOverride | null>(null);
  const showBottomNav = shouldRenderShellBottomNav(location.pathname);
  const showShellTopbar = !ownsCustomTopbar(location.pathname);
  const showBack = isCreationSubRoute(location.pathname) || location.pathname === '/characters';
  const pathHistoryRef = useRef<{ current: string; previous: string | null }>({
    current: location.pathname,
    previous: null,
  });
  if (pathHistoryRef.current.current !== location.pathname) {
    pathHistoryRef.current = {
      current: location.pathname,
      previous: pathHistoryRef.current.current,
    };
  }
  const backTarget =
    location.pathname === '/characters'
      ? '/wallet'
      : resolveBackTarget(
          location.pathname,
          location.state,
          pathHistoryRef.current.previous,
        );
  const pillText = formatWalletPill(wallet, loading, error);
  const resolvedTitle = topbarOverride?.title ?? pageTitle(location.pathname);

  useEffect(() => {
    setTopbarOverride(null);
  }, [location.pathname]);

  return (
    <div className="m-shell">
      {showShellTopbar && (
        <header className="m-topbar">
          {showBack ? (
            <button
              type="button"
              className="m-icon-btn plain"
              onClick={() => navigate(backTarget)}
              aria-label="ย้อนกลับ"
            >
              <Icon name="chevronLeft" size={20} />
            </button>
          ) : (
            <h1 className="m-topbar-title">{resolvedTitle}</h1>
          )}

          {showBack && (
            <h1 className="m-topbar-title" style={{ flex: 1, textAlign: 'center' }}>
              {resolvedTitle}
            </h1>
          )}

          {location.pathname !== '/wallet' && !showBack ? (
            <button
              type="button"
              className="m-pill-btn tabular-nums"
              onClick={() => navigate('/wallet')}
              aria-label={`ยอดเงินในกระเป๋า ${pillText}`}
            >
              {pillText}
            </button>
          ) : (
            <span style={{ width: 34 }} aria-hidden="true" />
          )}
        </header>
      )}

      <TopbarOverrideContext.Provider value={setTopbarOverride}>
        <Outlet />
      </TopbarOverrideContext.Provider>

      {showBottomNav && (
        <nav className="m-nav" aria-label="เมนูหลัก">
          {destinations.map((d) => (
            <NavLink
              key={d.path}
              to={d.path}
              className={({ isActive }) =>
                `m-nav-item${
                  isActive || (d.path === '/wallet' && location.pathname === '/characters')
                    ? ' active'
                    : ''
                }`
              }
            >
              {d.isFab ? (
                <span className="m-nav-fab" aria-hidden="true">
                  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.6">
                    <path d="M12 5v14M5 12h14" />
                  </svg>
                </span>
              ) : (
                <Icon name={d.icon} size={20} />
              )}
              <span>{d.label}</span>
            </NavLink>
          ))}
        </nav>
      )}
    </div>
  );
}

function pageTitle(pathname: string): string {
  if (pathname === '/wallet') return 'ฉัน';
  if (pathname === '/characters') return 'ตัวละครของฉัน';
  if (pathname.includes('/runs/') || pathname.endsWith('/generate')) return 'กำลังสร้างวิดีโอ';
  if (pathname.includes('/result')) return 'ผลลัพธ์วิดีโอ';
  return 'AffiliateVideo';
}
