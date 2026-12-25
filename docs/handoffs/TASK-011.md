# TASK-011 — Single-Flight Wallet Deduplication (`GET /v1/wallet` & `/transactions` Once per Load Across All Environments)

> **Status:** `DONE` *(QA passed 2026-12-25: 75/75 Web tests, typecheck, build, zero P0/P1 bugs)*  
> **Assigned To:** GitHub Copilot (DeepSeek / GLM via Deploy.com in VS Code)  
> **Issued By:** Antigravity (PM / SA / UX-UI / QA)  
> **Depends On:** `TASK-010` (`DONE`)

---

## 1. Objective

ทำให้ `GET /v1/wallet` และ `GET /v1/wallet/transactions` ถูกเรียก **เพียง 1 ครั้งต่อการ load ทุก environment** (ทั้ง `dev` ที่เปิด React `StrictMode` และ `production`):

1. **In-flight deduplication** ใน `walletRepository.ts` เพื่อให้ concurrent calls ที่วิ่งพร้อมกัน (รวม double-mount ของ `StrictMode`) share promise เดียวกันแทนที่จะยิง HTTP ซ้ำ
2. **ลบ duplicate wallet fetch** ใน `WalletScreen.tsx` โดยใช้ `wallet` state จาก `useWallet()` (`WalletContext`) แหล่งเดียว ไม่ต้องยิง `getWallet()` ซ้ำอีกรอบตอนเข้าหน้า `/wallet` หรือหลัง `topup`

---

## 2. Mandatory Context to Read First

- `AGENTS.md` (§3.6 Backend Financial Authority)
- `docs/handoffs/TASK-011.md` (ใบสั่งงานนี้)

---

## 3. Allowed Files / Scope (Strict Boundary — `web/` only + report)

อนุญาตให้แก้ไข/สร้างได้ **เฉพาะไฟล์ต่อไปนี้เท่านั้น**:

- `web/src/features/wallet/walletRepository.ts`
- `web/src/features/wallet/WalletScreen.tsx`
- `web/src/features/wallet/walletContext.test.ts`
- `docs/handoffs/reports/TASK-011-report.md` *(สร้างใหม่)*

**Explicit Out of Scope (ห้ามแตะใน Task นี้):**
- **ห้ามลบ `<StrictMode>`** ออกจาก `web/src/main.tsx` (คงไว้เพื่อช่วยตรวจหา React `bug`)
- **ห้ามเพิ่ม npm หรือ Go dependency ใหม่** (`web/package.json`, `backend/go.mod` ต้องไม่เปลี่ยน)
- **ห้ามแก้** `backend/`, `worker/`, `extension/`, `app/`, หรือหน้าจออื่นนอก `wallet/`

---

## 4. Implementation Requirements

### 4.1 In-Flight Deduplication (`web/src/features/wallet/walletRepository.ts`)
- เพิ่ม module-level variable `let inFlightWallet: Promise<WalletSummary> | null = null;`
- ใน `getWallet()`:
  - ถ้า `inFlightWallet !== null` → return `inFlightWallet` ตัวเดิมทันที
  - ถ้ายังไม่มี → สร้าง promise เรียก `api.get('/v1/wallet')` → `walletSummaryFromJson`, clear `inFlightWallet = null` ใน `.finally(...)` (ทั้งกรณีสำเร็จและ `error`)
- ทำแบบเดียวกันสำหรับ `getTransactions()` ด้วย `let inFlightTransactions: Promise<Record<string, unknown>[]> | null = null;` เพื่อให้การเปิด `/wallet` ใน `dev` `StrictMode` เรียก `/v1/wallet/transactions` แค่ 1 ครั้งเช่นกัน

### 4.2 Remove Duplicate Fetch in `web/src/features/wallet/WalletScreen.tsx`
- อ่าน `{ wallet, loading: walletLoading, error: walletError, refresh: refreshWalletContext }` จาก `useWallet()` โดยตรง แทนการเก็บ local `useState` ของ `wallet`/`walletError` และลบ `loadWallet` / call `getWallet()` ใน `useEffect`
- หลัง `topup(...)` สำเร็จ: เรียก `await Promise.all([refreshWalletContext(), loadTransactions()])` (update ทั้ง `WalletScreen` และ `AppShell` ด้วย `GET /v1/wallet` เพียงครั้งเดียว)
- คง `?returnTo=` sanitization, `tabular-nums`, Thai transaction labels, และ `ErrorState` / `EmptyState` เดิมไว้ครบ (ถ้า `walletError && wallet === null` แสดง `error` พร้อมปุ่ม `retry` ที่เรียก `refreshWalletContext()`)

### 4.3 Unit Tests (`web/src/features/wallet/walletContext.test.ts`)
- Mock `globalThis.fetch` (restore ใน `afterEach`) แล้วทดสอบ 4 กรณี:
  1. `Promise.all([getWallet(), getWallet()])` → เรียก `fetch` **1 ครั้งเท่านั้น** และทั้ง 2 callers ได้ `WalletSummary` เท่ากัน
  2. เรียก `getWallet()` ซ้ำหลัง request แรกจบแล้ว → เรียก `fetch` เป็นครั้งที่ 2 (ไม่ `cache` ยอดเงินค้างจนเก่า)
  3. `getWallet()` fail → clear `inFlightWallet` แล้วครั้งถัดไป `retry` สำเร็จได้
  4. `Promise.all([getTransactions(), getTransactions()])` → เรียก `fetch` **1 ครั้งเท่านั้น**

---

## 5. Acceptance Criteria (Definition of Done)

- [ ] เปิด `/create` ใน `dev` (`StrictMode`) และ `production` → ยิง `GET /v1/wallet` **เพียง 1 ครั้ง**
- [ ] เปิด `/wallet` → ไม่ยิง `GET /v1/wallet` ซ้ำ และยิง `GET /v1/wallet/transactions` **เพียง 1 ครั้ง**
- [ ] หลัง `topup` สำเร็จ → ยิง `GET /v1/wallet` เพียง 1 ครั้งเพื่อ `sync` ทั้ง `WalletScreen` และ `AppShell`
- [ ] คง `<StrictMode>` ใน `web/src/main.tsx`
- [ ] Unit tests ใหม่ทั้ง 4 กรณีผ่านครบ
- [ ] `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100%
- [ ] ไม่มี npm/Go dependency ใหม่ (`web/package.json`, `backend/go.mod` ไม่เปลี่ยน)
- [ ] ไม่มีไฟล์นอกรายการ `Allowed Files / Scope` ถูกแก้ไข

---

## 6. Required Verification Commands

```bash
cd web && npm test && npm run typecheck && npm run build
git status -s
git diff --stat web/package.json backend/go.mod
```

---

## 7. Handoff Report (Write to Repo)

เขียนรายงานฉบับเต็มลงไฟล์ **`docs/handoffs/reports/TASK-011-report.md`** (ใช้สถานะ `READY_FOR_TEST` หรือ `BLOCKED` — ห้ามใช้คำว่า "เสร็จแล้ว" ก่อนผ่าน QA จริง) และตอบสั้น ๆ ในแชทพร้อมยืนยัน path ของไฟล์รายงานครับ
