import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import { formatSatang } from '../../core/utils/money';
import { getWallet, type WalletSummary } from './walletRepository';

export interface WalletContextValue {
  wallet: WalletSummary | null;
  loading: boolean;
  error: string | null;
  refresh: () => Promise<void>;
}

const WalletContext = createContext<WalletContextValue | null>(null);

export function WalletProvider({ children }: { children: ReactNode }) {
  const [wallet, setWallet] = useState<WalletSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const refresh = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      setWallet(await getWallet());
    } catch (e) {
      setError(e instanceof Error ? e.message : 'โหลดยอดเงินไม่สำเร็จ');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const value = useMemo<WalletContextValue>(
    () => ({ wallet, loading, error, refresh }),
    [wallet, loading, error, refresh],
  );

  return <WalletContext.Provider value={value}>{children}</WalletContext.Provider>;
}

export function useWallet(): WalletContextValue {
  const ctx = useContext(WalletContext);
  if (!ctx) {
    throw new Error('useWallet must be used within WalletProvider');
  }
  return ctx;
}

/** Formats the wallet pill text for every state combination. */
export function formatWalletPill(
  wallet: WalletSummary | null,
  loading: boolean,
  error: string | null,
): string {
  if (loading && wallet === null) return 'กำลังโหลด...';
  if (error !== null && wallet === null) return 'เชื่อมต่อไม่ได้';
  if (wallet !== null) return formatSatang(wallet.availableSatang);
  return '—';
}
