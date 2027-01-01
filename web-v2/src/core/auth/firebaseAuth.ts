const STORAGE_KEY = 'av_auth_session';
const EXPIRY_BUFFER_MS = 60_000;

export interface AuthSession {
  uid: string;
  email: string;
  displayName?: string;
  idToken: string;
  refreshToken: string;
  expiresAt: number;
}

type AuthListener = (session: AuthSession | null) => void;

const listeners = new Set<AuthListener>();
let inFlightRefresh: Promise<string | null> | null = null;

function readEnv(key: string): string {
  const val = (import.meta.env as Record<string, string | undefined>)[key];
  return (val ?? '').trim();
}

export function getFirebaseApiKey(): string {
  return readEnv('VITE_FIREBASE_API_KEY');
}

export function getGoogleClientId(): string {
  return readEnv('VITE_GOOGLE_CLIENT_ID');
}

export function isFirebaseAuthEnabled(): boolean {
  return getFirebaseApiKey().length > 0;
}

export function isGoogleSignInEnabled(): boolean {
  return isFirebaseAuthEnabled() && getGoogleClientId().length > 0;
}

function safeLocalStorage(): Storage | null {
  try {
    if (typeof window !== 'undefined' && window.localStorage) {
      return window.localStorage;
    }
  } catch {
    return null;
  }
  return null;
}

function notify(session: AuthSession | null): void {
  for (const listener of listeners) {
    listener(session);
  }
}

export function subscribeAuth(listener: AuthListener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function getStoredSession(): AuthSession | null {
  const storage = safeLocalStorage();
  if (!storage) return null;
  const raw = storage.getItem(STORAGE_KEY);
  if (!raw) return null;
  try {
    const parsed = JSON.parse(raw) as Partial<AuthSession>;
    if (
      typeof parsed.uid === 'string' &&
      typeof parsed.idToken === 'string' &&
      typeof parsed.refreshToken === 'string' &&
      typeof parsed.expiresAt === 'number'
    ) {
      return {
        uid: parsed.uid,
        email: typeof parsed.email === 'string' ? parsed.email : '',
        displayName: typeof parsed.displayName === 'string' ? parsed.displayName : undefined,
        idToken: parsed.idToken,
        refreshToken: parsed.refreshToken,
        expiresAt: parsed.expiresAt,
      };
    }
  } catch {
    return null;
  }
  return null;
}

function saveSession(session: AuthSession): void {
  const storage = safeLocalStorage();
  if (storage) {
    storage.setItem(STORAGE_KEY, JSON.stringify(session));
  }
  notify(session);
}

export function signOutSession(): void {
  const storage = safeLocalStorage();
  if (storage) {
    storage.removeItem(STORAGE_KEY);
  }
  notify(null);
}

export function mapFirebaseError(rawCode: string): string {
  const code = rawCode.split(':')[0].trim().toUpperCase();
  switch (code) {
    case 'EMAIL_NOT_FOUND':
    case 'INVALID_PASSWORD':
    case 'INVALID_LOGIN_CREDENTIALS':
      return 'อีเมลหรือรหัสผ่านไม่ถูกต้อง';
    case 'EMAIL_EXISTS':
      return 'อีเมลนี้ถูกใช้งานแล้ว';
    case 'WEAK_PASSWORD':
      return 'รหัสผ่านต้องมีอย่างน้อย 6 ตัวอักษร';
    case 'INVALID_EMAIL':
      return 'รูปแบบอีเมลไม่ถูกต้อง';
    case 'TOO_MANY_ATTEMPTS_TRY_LATER':
      return 'ลองเข้าสู่ระบบหลายครั้งเกินไป กรุณารอสักครู่';
    case 'USER_DISABLED':
      return 'บัญชีนี้ถูกระงับการใช้งาน';
    default:
      return 'ไม่สามารถเข้าสู่ระบบได้ กรุณาลองใหม่อีกครั้ง';
  }
}

interface IdentityToolkitResponse {
  localId?: string;
  email?: string;
  displayName?: string;
  idToken?: string;
  refreshToken?: string;
  expiresIn?: string;
  error?: { message?: string };
}

async function callIdentityToolkit(
  endpoint: string,
  body: Record<string, unknown>,
): Promise<AuthSession> {
  const apiKey = getFirebaseApiKey();
  if (!apiKey) {
    throw new Error('ยังไม่ได้ตั้งค่า Firebase Auth');
  }
  const res = await fetch(
    `https://identitytoolkit.googleapis.com/v1/${endpoint}?key=${encodeURIComponent(apiKey)}`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    },
  );
  const data = (await res.json().catch(() => ({}))) as IdentityToolkitResponse;
  if (!res.ok || !data.idToken || !data.refreshToken || !data.localId) {
    const rawCode = data.error?.message ?? '';
    throw new Error(mapFirebaseError(rawCode));
  }
  const expiresInSec = Number.parseInt(data.expiresIn ?? '3600', 10) || 3600;
  const session: AuthSession = {
    uid: data.localId,
    email: data.email ?? '',
    displayName: data.displayName || undefined,
    idToken: data.idToken,
    refreshToken: data.refreshToken,
    expiresAt: Date.now() + expiresInSec * 1000,
  };
  saveSession(session);
  return session;
}

export function signInWithEmail(email: string, password: string): Promise<AuthSession> {
  return callIdentityToolkit('accounts:signInWithPassword', {
    email: email.trim(),
    password,
    returnSecureToken: true,
  });
}

export function signUpWithEmail(email: string, password: string): Promise<AuthSession> {
  return callIdentityToolkit('accounts:signUp', {
    email: email.trim(),
    password,
    returnSecureToken: true,
  });
}

export function signInWithGoogleCredential(googleIdToken: string): Promise<AuthSession> {
  const origin = typeof window !== 'undefined' ? window.location.origin : 'http://localhost';
  return callIdentityToolkit('accounts:signInWithIdp', {
    postBody: `id_token=${encodeURIComponent(googleIdToken)}&providerId=google.com`,
    requestUri: origin,
    returnIdpCredential: true,
    returnSecureToken: true,
  });
}

interface SecureTokenResponse {
  id_token?: string;
  refresh_token?: string;
  expires_in?: string;
  user_id?: string;
}

export async function getFreshIdToken(forceRefresh = false): Promise<string | null> {
  const session = getStoredSession();
  if (!session) return null;
  if (!forceRefresh && session.expiresAt - EXPIRY_BUFFER_MS > Date.now()) {
    return session.idToken;
  }
  if (inFlightRefresh) {
    return inFlightRefresh;
  }
  const apiKey = getFirebaseApiKey();
  if (!apiKey) {
    return null;
  }
  const refreshPromise = (async () => {
    try {
      const params = new URLSearchParams({
        grant_type: 'refresh_token',
        refresh_token: session.refreshToken,
      });
      const res = await fetch(
        `https://securetoken.googleapis.com/v1/token?key=${encodeURIComponent(apiKey)}`,
        {
          method: 'POST',
          headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
          body: params.toString(),
        },
      );
      if (!res.ok) {
        signOutSession();
        return null;
      }
      const data = (await res.json()) as SecureTokenResponse;
      if (!data.id_token || !data.refresh_token) {
        signOutSession();
        return null;
      }
      const expiresInSec = Number.parseInt(data.expires_in ?? '3600', 10) || 3600;
      const updated: AuthSession = {
        ...session,
        uid: data.user_id ?? session.uid,
        idToken: data.id_token,
        refreshToken: data.refresh_token,
        expiresAt: Date.now() + expiresInSec * 1000,
      };
      saveSession(updated);
      return updated.idToken;
    } catch {
      return null;
    } finally {
      inFlightRefresh = null;
    }
  })();
  inFlightRefresh = refreshPromise;
  return refreshPromise;
}
