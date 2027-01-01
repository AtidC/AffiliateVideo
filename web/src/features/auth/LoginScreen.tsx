import { useEffect, useRef, useState, type FormEvent } from 'react';
import { useAuth } from '../../core/auth/AuthContext';
import { getGoogleClientId, isGoogleSignInEnabled } from '../../core/auth/firebaseAuth';
import { Button, Icon } from '../../shared/ui';

declare global {
  interface Window {
    google?: {
      accounts?: {
        id?: {
          initialize: (config: {
            client_id: string;
            callback: (response: { credential?: string }) => void;
          }) => void;
          renderButton: (
            parent: HTMLElement,
            options: {
              theme?: 'outline' | 'filled_blue' | 'filled_black';
              size?: 'large' | 'medium' | 'small';
              width?: number;
              text?: 'signin_with' | 'signup_with' | 'continue_with';
              shape?: 'rectangular' | 'pill';
            },
          ) => void;
        };
      };
    };
  }
}

export function LoginScreen() {
  const { signInEmail, signUpEmail, signInGoogle } = useAuth();
  const [mode, setMode] = useState<'login' | 'signup'>('login');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const googleBtnRef = useRef<HTMLDivElement | null>(null);
  const showGoogle = isGoogleSignInEnabled();

  useEffect(() => {
    if (!showGoogle || !googleBtnRef.current) return;
    const clientId = getGoogleClientId();
    if (!clientId) return;

    const renderBtn = () => {
      if (!googleBtnRef.current || !window.google?.accounts?.id) return;
      googleBtnRef.current.innerHTML = '';
      window.google.accounts.id.initialize({
        client_id: clientId,
        callback: (resp) => {
          if (!resp.credential) return;
          setBusy(true);
          setError(null);
          void signInGoogle(resp.credential)
            .catch((e) => {
              setError(e instanceof Error ? e.message : 'เข้าสู่ระบบด้วย Google ไม่สำเร็จ');
            })
            .finally(() => setBusy(false));
        },
      });
      window.google.accounts.id.renderButton(googleBtnRef.current, {
        theme: 'outline',
        size: 'large',
        width: 320,
        text: 'continue_with',
        shape: 'rectangular',
      });
    };

    if (window.google?.accounts?.id) {
      renderBtn();
      return;
    }

    const existing = document.querySelector<HTMLScriptElement>(
      'script[src="https://accounts.google.com/gsi/client"]',
    );
    if (existing) {
      existing.addEventListener('load', renderBtn);
      return () => existing.removeEventListener('load', renderBtn);
    }

    const script = document.createElement('script');
    script.src = 'https://accounts.google.com/gsi/client';
    script.async = true;
    script.defer = true;
    script.addEventListener('load', renderBtn);
    document.head.appendChild(script);
    return () => {
      script.removeEventListener('load', renderBtn);
    };
  }, [showGoogle, signInGoogle]);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!email.trim()) {
      setError('กรุณากรอกอีเมล');
      return;
    }
    if (mode === 'signup' && password.length < 6) {
      setError('รหัสผ่านต้องมีอย่างน้อย 6 ตัวอักษร');
      return;
    }
    setBusy(true);
    setError(null);
    try {
      if (mode === 'login') {
        await signInEmail(email, password);
      } else {
        await signUpEmail(email, password);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'ไม่สามารถเข้าสู่ระบบได้');
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="auth-page">
      <div className="auth-card">
        <div className="auth-card__brand">
          <div className="shell-sidebar__logo" aria-hidden="true">
            <Icon name="play" size={20} />
          </div>
          <div>
            <h1 className="auth-card__title">AffiliateVideo</h1>
            <p className="auth-card__subtitle">
              เข้าสู่ระบบเพื่อสร้างวิดีโอและจัดการกระเป๋าเงิน
            </p>
          </div>
        </div>

        <div className="auth-tabs" role="tablist" aria-label="เข้าสู่ระบบหรือสมัครสมาชิก">
          <button
            type="button"
            role="tab"
            aria-selected={mode === 'login'}
            className={`auth-tabs__btn${mode === 'login' ? ' active' : ''}`}
            onClick={() => {
              setMode('login');
              setError(null);
            }}
          >
            เข้าสู่ระบบ
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={mode === 'signup'}
            className={`auth-tabs__btn${mode === 'signup' ? ' active' : ''}`}
            onClick={() => {
              setMode('signup');
              setError(null);
            }}
          >
            สมัครสมาชิก
          </button>
        </div>

        <form className="auth-form" onSubmit={(e) => void handleSubmit(e)}>
          <div className="auth-field">
            <label htmlFor="auth-email">อีเมล</label>
            <input
              id="auth-email"
              type="email"
              autoComplete="email"
              className="text-field"
              placeholder="name@example.com"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              disabled={busy}
            />
          </div>

          <div className="auth-field">
            <label htmlFor="auth-password">
              รหัสผ่าน{mode === 'signup' ? ' (อย่างน้อย 6 ตัวอักษร)' : ''}
            </label>
            <input
              id="auth-password"
              type="password"
              autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
              className="text-field"
              placeholder="••••••••"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              disabled={busy}
            />
          </div>

          {error && (
            <div className="danger small" role="alert">
              {error}
            </div>
          )}

          <Button type="submit" variant="primary" loading={busy} style={{ width: '100%' }}>
            {mode === 'login' ? 'เข้าสู่ระบบ' : 'สร้างบัญชี'}
          </Button>
        </form>

        {showGoogle && (
          <>
            <div className="auth-divider">
              <span>หรือ</span>
            </div>
            <div className="auth-google-slot" ref={googleBtnRef} />
          </>
        )}
      </div>
    </div>
  );
}
