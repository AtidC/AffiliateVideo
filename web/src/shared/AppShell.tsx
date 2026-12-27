import { createContext, useContext, useEffect, useState } from 'react';
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { Icon, type IconName } from './ui/Icon';
import { Stepper, getCreationStep } from './ui/Stepper';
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
    setOverride(
      hasSubtitle ? { title, subtitle } : { title },
    );
    return () => setOverride(null);
  }, [setOverride, title, hasSubtitle, subtitle]);
}

interface Destination {
  label: string;
  icon: IconName;
  path: string;
}

const destinations: Destination[] = [
  { label: 'สร้างวิดีโอ', icon: 'plusCircle', path: '/create' },
  { label: 'โปรเจกต์', icon: 'projects', path: '/projects' },
  { label: 'กระเป๋าเงิน', icon: 'wallet', path: '/wallet' },
  { label: 'ตัวละครของฉัน', icon: 'character', path: '/characters' },
];

/**
 * Bottom nav is visible only on the four main routes. It hides on creation
 * sub-routes so it never overlaps the sticky primary CTA.
 */
export function shouldShowBottomNav(pathname: string): boolean {
  return (
    pathname === '/create' ||
    pathname === '/projects' ||
    pathname === '/wallet' ||
    pathname === '/characters'
  );
}

function isCreationSubRoute(pathname: string): boolean {
  const step = getCreationStep(pathname);
  return step !== null && step >= 2;
}

const SIDEBAR_EXPAND_MIN_WIDTH = 1653;

function readShouldCollapseSidebar(): boolean {
  if (typeof window === 'undefined') return false;
  return window.innerWidth < SIDEBAR_EXPAND_MIN_WIDTH;
}

export function AppShell() {
  const location = useLocation();
  const navigate = useNavigate();
  const { wallet, loading, error } = useWallet();
  const [sidebarCollapsed, setSidebarCollapsed] = useState<boolean>(
    readShouldCollapseSidebar,
  );
  const [topbarOverride, setTopbarOverride] = useState<TopbarOverride | null>(null);
  const creationStep = getCreationStep(location.pathname);
  const showBottomNav = shouldShowBottomNav(location.pathname);
  const showBack = isCreationSubRoute(location.pathname);
  const pillText = formatWalletPill(wallet, loading, error);
  const walletLive = error === null && wallet !== null;
  const resolvedTitle = topbarOverride?.title ?? pageTitle(location.pathname);
  const resolvedSubtitle =
    topbarOverride && 'subtitle' in topbarOverride
      ? (topbarOverride.subtitle ?? null)
      : pageSubtitle(location.pathname);

  useEffect(() => {
    setTopbarOverride(null);
  }, [location.pathname]);

  useEffect(() => {
    if (typeof window === 'undefined') return;
    if (typeof window.matchMedia === 'function') {
      const mql = window.matchMedia(`(min-width: ${SIDEBAR_EXPAND_MIN_WIDTH}px)`);
      setSidebarCollapsed(!mql.matches);
      const onChange = (event: MediaQueryListEvent) => {
        setSidebarCollapsed(!event.matches);
      };
      mql.addEventListener('change', onChange);
      return () => mql.removeEventListener('change', onChange);
    }
    const onResize = () => setSidebarCollapsed(readShouldCollapseSidebar());
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []);

  return (
    <div className={`shell${sidebarCollapsed ? ' shell--sidebar-collapsed' : ''}`}>
      <aside
        className={`shell-sidebar${sidebarCollapsed ? ' shell-sidebar--collapsed' : ''}`}
      >
        <div className="shell-sidebar__top">
          <div className="shell-sidebar__head">
            <div className="shell-sidebar__brand">
              <div className="shell-sidebar__logo" aria-hidden="true">
                <Icon name="play" size={18} />
              </div>
              <div className="shell-sidebar__brand-text">
                <div className="shell-sidebar__brand-name">AffiliateVideo</div>
                <div className="shell-sidebar__brand-sub">Creative Studio</div>
              </div>
            </div>
            <button
              type="button"
              className="shell-sidebar__toggle"
              aria-expanded={!sidebarCollapsed}
              aria-label={sidebarCollapsed ? 'ขยายแถบเมนูด้านซ้าย' : 'ย่อแถบเมนูด้านซ้าย'}
              title={sidebarCollapsed ? 'ขยายเมนู' : 'ย่อเมนู'}
              onClick={() => setSidebarCollapsed((prev) => !prev)}
            >
              <Icon name={sidebarCollapsed ? 'chevronRight' : 'chevronLeft'} size={16} />
            </button>
          </div>

          <nav className="shell-sidebar__nav" aria-label="เมนูหลัก">
            {destinations.map((d) => (
              <NavLink
                key={d.path}
                to={d.path}
                title={d.label}
                aria-label={d.label}
                className={({ isActive }) =>
                  `shell-sidebar__link${isActive ? ' active' : ''}`
                }
              >
                <span className="shell-sidebar__icon" aria-hidden="true">
                  <Icon name={d.icon} size={18} />
                </span>
                <span className="shell-sidebar__label">{d.label}</span>
              </NavLink>
            ))}
          </nav>
        </div>

        <button
          type="button"
          className="shell-wallet-mini"
          title={`ยอดเงินในกระเป๋า ${pillText}`}
          aria-label={`ยอดเงินในกระเป๋า ${pillText} — ไปหน้ากระเป๋าเงิน`}
          onClick={() => navigate('/wallet')}
        >
          <Icon name="wallet" size={18} />
          {walletLive && <span className="shell-wallet-mini__dot" aria-hidden="true" />}
        </button>

        <div className="shell-wallet-card">
          <div className="shell-wallet-card__header">
            <span className="shell-wallet-card__label">ยอดเงินในกระเป๋า</span>
            {walletLive && (
              <span className="shell-wallet-card__live">
                <span className="shell-wallet-card__dot" aria-hidden="true" />
                Live
              </span>
            )}
          </div>
          <div
            className={`shell-wallet-card__amount tabular-nums${error !== null && wallet === null ? ' shell-wallet-card__error' : ''}`}
          >
            {pillText}
          </div>
          <button
            type="button"
            className="shell-wallet-card__topup"
            onClick={() => navigate('/wallet')}
          >
            + เติมเงินขั้นต่ำ ฿100
          </button>
        </div>
      </aside>

      <main
        className={`shell-main${showBottomNav ? '' : ' shell-main--no-bottom-nav'}`}
      >
        <header className="shell-topbar">
          <div className="shell-topbar__row">
            <div className="shell-topbar__left">
              {showBack && (
                <button
                  type="button"
                  className="shell-topbar__back"
                  onClick={() => navigate(creationStep === 2 ? '/create' : '/projects')}
                  aria-label="ย้อนกลับ"
                >
                  <Icon name="chevronLeft" size={18} />
                </button>
              )}
              <div className="shell-topbar__heading">
                <h1 className="shell-topbar__title">{resolvedTitle}</h1>
                {resolvedSubtitle && (
                  <p className="shell-topbar__subtitle">
                    {resolvedSubtitle}
                  </p>
                )}
              </div>
            </div>

            {creationStep !== null && (
              <div className="shell-topbar__desktop-stepper">
                <Stepper activeStep={creationStep} />
              </div>
            )}

            <button
              type="button"
              className={`shell-wallet-pill${error !== null && wallet === null ? ' shell-wallet-pill--error' : ''}`}
              onClick={() => navigate('/wallet')}
              aria-label={`ยอดเงินในกระเป๋า ${pillText} — ไปหน้ากระเป๋าเงิน`}
            >
              {walletLive && (
                <span className="shell-wallet-pill__dot" aria-hidden="true" />
              )}
              <span className="tabular-nums">{pillText}</span>
            </button>
          </div>

          {creationStep !== null && (
            <div className="shell-topbar__mobile-stepper">
              <Stepper activeStep={creationStep} />
            </div>
          )}
        </header>
        <TopbarOverrideContext.Provider value={setTopbarOverride}>
          <Outlet />
        </TopbarOverrideContext.Provider>
      </main>

      {showBottomNav && (
        <nav className="shell-bottom-nav" aria-label="เมนูหลัก">
          <div className="shell-bottom-nav__inner">
            {destinations.map((d) => (
              <NavLink
                key={d.path}
                to={d.path}
                className={({ isActive }) =>
                  `shell-bottom-nav__link${isActive ? ' active' : ''}`
                }
              >
                <span className="shell-bottom-nav__icon" aria-hidden="true">
                  <Icon name={d.icon} size={20} />
                </span>
                <span>{d.label}</span>
              </NavLink>
            ))}
          </div>
        </nav>
      )}
    </div>
  );
}

function pageTitle(pathname: string): string {
  if (pathname === '/create') return 'สร้างวิดีโอใหม่';
  if (pathname === '/projects') return 'โปรเจกต์ของฉัน';
  if (pathname === '/wallet') return 'กระเป๋าเงินของฉัน';
  if (pathname === '/characters') return 'ตัวละครของฉัน';
  if (pathname.includes('/prompt')) {
    return 'Video Prompt Studio';
  }
  if (pathname.includes('/runs/')) {
    return 'กำลังสร้างวิดีโอ';
  }
  if (pathname.includes('/result')) {
    return 'วิดีโอและใบเสร็จ';
  }
  return 'AffiliateVideo';
}

function pageSubtitle(pathname: string): string | null {
  if (pathname === '/create') {
    return 'เปิดหน้าสินค้า Shopee ค้างไว้ แล้วสลับกลับมาที่แอปเพื่อดึงข้อมูลอัตโนมัติ';
  }
  if (pathname.includes('/prompt')) {
    return 'ตรวจสอบ แก้ไข และยืนยันราคาในขั้นตอนเดียวก่อนเริ่ม Generate';
  }
  if (pathname.includes('/runs/')) {
    return 'ระบบอัปเดตสถานะอัตโนมัติทุก 8 วินาทีจนสร้างเสร็จ';
  }
  if (pathname.includes('/result')) {
    return 'ดาวน์โหลดวิดีโอและตรวจสอบใบเสร็จค่าใช้จ่าย';
  }
  return null;
}
