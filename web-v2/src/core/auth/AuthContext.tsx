import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import {
  getFreshIdToken,
  getStoredSession,
  isFirebaseAuthEnabled,
  signInWithEmail,
  signInWithGoogleCredential,
  signOutSession,
  signUpWithEmail,
  subscribeAuth,
  type AuthSession,
} from './firebaseAuth';

export interface AuthContextValue {
  authEnabled: boolean;
  user: AuthSession | null;
  loading: boolean;
  signInEmail: (email: string, password: string) => Promise<void>;
  signUpEmail: (email: string, password: string) => Promise<void>;
  signInGoogle: (googleIdToken: string) => Promise<void>;
  signOut: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const authEnabled = isFirebaseAuthEnabled();
  const [user, setUser] = useState<AuthSession | null>(() =>
    authEnabled ? getStoredSession() : null,
  );
  const [loading, setLoading] = useState<boolean>(authEnabled);

  useEffect(() => {
    if (!authEnabled) return;
    const unsubscribe = subscribeAuth((session) => {
      setUser(session);
    });
    let cancelled = false;
    (async () => {
      const stored = getStoredSession();
      if (!stored) {
        if (!cancelled) {
          setUser(null);
          setLoading(false);
        }
        return;
      }
      const token = await getFreshIdToken();
      if (!cancelled) {
        setUser(token ? getStoredSession() : null);
        setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
      unsubscribe();
    };
  }, [authEnabled]);

  const signInEmail = useCallback(async (email: string, password: string) => {
    await signInWithEmail(email, password);
  }, []);

  const signUpEmail = useCallback(async (email: string, password: string) => {
    await signUpWithEmail(email, password);
  }, []);

  const signInGoogle = useCallback(async (googleIdToken: string) => {
    await signInWithGoogleCredential(googleIdToken);
  }, []);

  const signOut = useCallback(() => {
    signOutSession();
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      authEnabled,
      user,
      loading,
      signInEmail,
      signUpEmail,
      signInGoogle,
      signOut,
    }),
    [authEnabled, user, loading, signInEmail, signUpEmail, signInGoogle, signOut],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error('useAuth must be used within AuthProvider');
  }
  return ctx;
}
