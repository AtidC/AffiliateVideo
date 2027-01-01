import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  getFreshIdToken,
  getStoredSession,
  mapFirebaseError,
  signOutSession,
  subscribeAuth,
} from './firebaseAuth';

function createMemoryStorage(): Storage {
  const store = new Map<string, string>();
  return {
    get length() {
      return store.size;
    },
    clear() {
      store.clear();
    },
    getItem(key: string) {
      return store.get(key) ?? null;
    },
    key(index: number) {
      return Array.from(store.keys())[index] ?? null;
    },
    removeItem(key: string) {
      store.delete(key);
    },
    setItem(key: string, value: string) {
      store.set(key, value);
    },
  };
}

describe('firebaseAuth', () => {
  beforeEach(() => {
    vi.stubEnv('VITE_FIREBASE_API_KEY', 'test-api-key');
    vi.stubGlobal('window', {
      location: { origin: 'http://localhost:5173' },
      localStorage: createMemoryStorage(),
    });
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('maps Firebase error codes to Thai messages', () => {
    expect(mapFirebaseError('INVALID_LOGIN_CREDENTIALS')).toBe('อีเมลหรือรหัสผ่านไม่ถูกต้อง');
    expect(mapFirebaseError('EMAIL_EXISTS')).toBe('อีเมลนี้ถูกใช้งานแล้ว');
    expect(mapFirebaseError('WEAK_PASSWORD : Password should be at least 6 characters')).toBe(
      'รหัสผ่านต้องมีอย่างน้อย 6 ตัวอักษร',
    );
    expect(mapFirebaseError('INVALID_EMAIL')).toBe('รูปแบบอีเมลไม่ถูกต้อง');
    expect(mapFirebaseError('TOO_MANY_ATTEMPTS_TRY_LATER')).toBe(
      'ลองเข้าสู่ระบบหลายครั้งเกินไป กรุณารอสักครู่',
    );
    expect(mapFirebaseError('UNKNOWN_CODE')).toBe('ไม่สามารถเข้าสู่ระบบได้ กรุณาลองใหม่อีกครั้ง');
  });

  it('returns cached token when not near expiry and refreshes when expired', async () => {
    const validSession = {
      uid: 'u-1',
      email: 'u1@example.com',
      idToken: 'tok-fresh',
      refreshToken: 'ref-1',
      expiresAt: Date.now() + 30 * 60 * 1000,
    };
    window.localStorage.setItem('av_auth_session', JSON.stringify(validSession));
    expect(getStoredSession()?.uid).toBe('u-1');
    expect(await getFreshIdToken()).toBe('tok-fresh');

    const expiredSession = {
      ...validSession,
      idToken: 'tok-old',
      expiresAt: Date.now() - 1000,
    };
    window.localStorage.setItem('av_auth_session', JSON.stringify(expiredSession));

    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        id_token: 'tok-renewed',
        refresh_token: 'ref-2',
        expires_in: '3600',
        user_id: 'u-1',
      }),
    });
    vi.stubGlobal('fetch', fetchMock);

    expect(await getFreshIdToken()).toBe('tok-renewed');
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(getStoredSession()?.refreshToken).toBe('ref-2');
  });

  it('notifies subscribers and clears storage on signOutSession', () => {
    window.localStorage.setItem(
      'av_auth_session',
      JSON.stringify({
        uid: 'u-1',
        email: 'u1@example.com',
        idToken: 'tok-1',
        refreshToken: 'ref-1',
        expiresAt: Date.now() + 600_000,
      }),
    );
    const spy = vi.fn();
    const unsub = subscribeAuth(spy);
    signOutSession();
    unsub();

    expect(getStoredSession()).toBeNull();
    expect(spy).toHaveBeenCalledWith(null);
  });
});
