import type { ShopeeProduct } from './shopeeClientExtractor';
import { shopeeImageHash, shopeeImageUrl } from './shopeeImage';

export interface ShopeeExtensionMedia {
  hash: string;
  url?: string;
}

export interface ShopeeExtensionSnapshot {
  url: string;
  shopId: string;
  itemId: string;
  title: string;
  description: string;
  media: ShopeeExtensionMedia[];
  videos?: string[];
}

const SUSERCONTENT_MP4_RE =
  /^https:\/\/[^/?#]+\.susercontent\.com\/[^?#]*\.mp4(?:[?#].*)?$/i;

export interface ShopeeExtensionBridge {
  connect(onSnapshot: (snapshot: ShopeeExtensionSnapshot) => void, onError: (error: string) => void): () => void;
  isInstalled(): Promise<boolean>;
  disconnect(): void;
}

const EXTENSION_ID = 'gbkdockifbppejanoafjbkimglplbddg';

interface BridgeJs {
  connect(extensionId: string, callback: (json: string) => void): void;
  disconnect(): void;
  checkInstalled(extensionId: string, callback: (json: string) => void): void;
}

declare global {
  interface Window {
    shopeeExtensionBridge?: BridgeJs;
  }
}

/** Stable signature used to ignore duplicate snapshots on tab-focus reconnect. */
export function snapshotSignature(snapshot: ShopeeExtensionSnapshot): string {
  const mediaKey = snapshot.media
    .map((m) => (m.hash || m.url || '').trim())
    .join(',');
  const videoKey = (snapshot.videos ?? []).map((u) => u.trim()).join(',');
  return `${snapshot.shopId}|${snapshot.itemId}|${snapshot.title.trim()}|${mediaKey}|${videoKey}`;
}

export function snapshotToProduct(snapshot: ShopeeExtensionSnapshot): ShopeeProduct {
  const suffix = ' | Shopee Thailand';
  const idx = snapshot.title.lastIndexOf(suffix);
  const title = idx > 0 ? snapshot.title.slice(0, idx) : snapshot.title;
  const media = snapshot.media
    .map((m) => {
      const hash = shopeeImageHash(m.hash || m.url || '');
      return hash ? { hash, url: shopeeImageUrl(hash) } : null;
    })
    .filter((m): m is { hash: string; url: string } => m !== null);
  const videos = [
    ...new Set(
      (snapshot.videos ?? [])
        .map((u) => (typeof u === 'string' ? u.trim() : ''))
        .filter((u) => SUSERCONTENT_MP4_RE.test(u)),
    ),
  ];
  return {
    shopId: snapshot.shopId,
    itemId: snapshot.itemId,
    title,
    images: media.map((m) => m.url),
    media,
    ...(videos.length > 0 ? { videos } : {}),
    description: snapshot.description.length > 0 ? snapshot.description : undefined,
  };
}

export function createShopeeExtensionBridge(): ShopeeExtensionBridge {
  const bridge = window.shopeeExtensionBridge;

  return {
    isInstalled(): Promise<boolean> {
      if (!bridge) return Promise.resolve(false);
      return new Promise((resolve) => {
        try {
          bridge.checkInstalled(EXTENSION_ID, (json) => {
            try {
              const message = JSON.parse(json) as { installed?: boolean };
              resolve(message.installed === true);
            } catch {
              resolve(false);
            }
          });
        } catch {
          resolve(false);
        }
      });
    },

    connect(onSnapshot, onError): () => void {
      if (!bridge) {
        onError('chrome_runtime_unavailable');
        return () => {};
      }
      try {
        bridge.connect(EXTENSION_ID, (json) => {
          try {
            const message = JSON.parse(json) as {
              type?: string;
              error?: string;
              snapshot?: ShopeeExtensionSnapshot;
            };
            if (message.type === 'ERROR') {
              onError(message.error ?? 'unknown_error');
              return;
            }
            if (message.snapshot) {
              onSnapshot(message.snapshot);
            }
          } catch (error) {
            onError(String(error));
          }
        });
      } catch (error) {
        onError(String(error));
      }
      return () => bridge.disconnect();
    },

    disconnect(): void {
      bridge?.disconnect();
    },
  };
}
