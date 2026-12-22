# AffiliateVideo — Web Project

Vite + React + TypeScript web client for AffiliateVideo. This is the primary
development target; the Flutter app in `app/` is kept for the later Android port.

## Run

```bash
# terminal 1 — Go backend on :8080
make dev-backend

# terminal 2 — Web Project on :8081 (opens Brave with the Shopee extension)
make dev-web
```

Or directly:

```bash
cd web
npm install
VITE_API_BASE_URL=http://localhost:8080 npm run dev
```

## Build

```bash
make web-build   # outputs web/dist
make web-serve   # serves web/dist on :8081
```

## Structure

- `src/core/` — API client, validators, money formatter
- `src/features/product_input/` — Product Input screen, Shopee extractor, extension bridge, extension gate
- `src/features/creative_preview/` — Creative Preview screen + plan state (edit/undo)
- `src/features/generation/` — Generation Progress screen
- `src/features/result/` — Video Result screen
- `src/features/wallet/` — Wallet screen + repository
- `src/features/projects/`, `src/features/characters/` — placeholder screens
- `public/shopee_extension_bridge.js` — bridge to the Chrome extension (`extension/`)

The Go backend (`backend/`) and Chrome extension (`extension/`) are shared with
the Flutter app.
