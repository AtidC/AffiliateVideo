import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { Icon, type IconName } from './ui/Icon';
import { Stepper, getCreationStep } from './ui/Stepper';
import { formatWalletPill, useWallet } from '../features/wallet/WalletContext';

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

export function AppShell() {
  const location = useLocation();
  const navigate = useNavigate();
  const { wallet, loading, error } = useWallet();
  const creationStep = getCreationStep(location.pathname);
  const showBottomNav = shouldShowBottomNav(location.pathname);
  const showBack = isCreationSubRoute(location.pathname);
  const pillText = formatWalletPill(wallet, loading, error);
  const walletLive = error === null && wallet !== null;

  return (
    <div className="shell">
      <aside className="shell-sidebar">
        <div className="shell-sidebar__top">
          <div className="shell-sidebar__brand">
            <div className="shell-sidebar__logo" aria-hidden="true">
              <Icon name="play" size={18} />
            </div>
            <div>
              <div className="shell-sidebar__brand-name">AffiliateVideo</div>
              <div className="shell-sidebar__brand-sub">Creative Studio</div>
            </div>
          </div>

          <nav className="shell-sidebar__nav" aria-label="เมนูหลัก">
            {destinations.map((d) => (
              <NavLink
                key={d.path}
                to={d.path}
                className={({ isActive }) =>
                  `shell-sidebar__link${isActive ? ' active' : ''}`
                }
              >
                <span className="shell-sidebar__icon" aria-hidden="true">
                  <Icon name={d.icon} size={18} />
                </span>
                <span>{d.label}</span>
              </NavLink>
            ))}
          </nav>
        </div>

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
                <h1 className="shell-topbar__title">{pageTitle(location.pathname)}</h1>
                {pageSubtitle(location.pathname) && (
                  <p className="shell-topbar__subtitle">
                    {pageSubtitle(location.pathname)}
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
        <Outlet />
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
  if (pathname === '/creative' || pathname.includes('/preview')) {
    return 'Video Prompt Studio';
  }
  if (pathname === '/progress' || pathname.includes('/runs/')) {
    return 'กำลังสร้างวิดีโอ';
  }
  if (pathname === '/result' || pathname.includes('/result')) {
    return 'วิดีโอและใบเสร็จ';
  }
  return 'AffiliateVideo';
}

function pageSubtitle(pathname: string): string | null {
  if (pathname === '/create') {
    return 'เปิดหน้าสินค้า Shopee ค้างไว้ แล้วสลับกลับมาที่แอปเพื่อดึงข้อมูลอัตโนมัติ';
  }
  if (pathname === '/creative' || pathname.includes('/preview')) {
    return 'ตรวจสอบ แก้ไข และยืนยันราคาในขั้นตอนเดียวก่อนเริ่ม Generate';
  }
  if (pathname === '/progress' || pathname.includes('/runs/')) {
    return 'ระบบอัปเดตสถานะอัตโนมัติทุก 4 วินาทีจนสร้างเสร็จ';
  }
  if (pathname === '/result' || pathname.includes('/result')) {
    return 'ดาวน์โหลดวิดีโอและตรวจใบเสร็จค่าใช้จ่ายจริงจาก Backend';
  }
  return null;
}
