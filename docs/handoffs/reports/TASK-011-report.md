# TASK-011 Handoff Report — Single-Flight Wallet Deduplication (`GET /v1/wallet` & `/transactions` Once per Load Across All Environments)

- **Task ID:** `TASK-011`
- **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
- **Date:** 2026-12-25
- **Task File:** `docs/handoffs/TASK-011.md`

---

## 1. Changed Files

### แก้ไข (Modified)

| ไฟล์ | สรุป |
|---|---|
| `web/src/features/wallet/walletRepository.ts` | เพิ่ม module-level `inFlightWallet` / `inFlightTransactions`; `getWallet()` และ `getTransactions()` คืน promise เดิมเมื่อมี call กำลังรันอยู่ (concurrent callers share 1 HTTP request) และ clear ใน `.finally(...)` ทั้งกรณีสำเร็จและ error — ไม่ cache ผลลัพธ์ค้างจนเก่า |
| `web/src/features/wallet/WalletScreen.tsx` | ลบ duplicate fetch: อ่าน `{ wallet, loading, error, refresh }` จาก `useWallet()` โดยตรง (ลบ local `useState` ของ `wallet`/`walletError` + `loadWallet` + call `getWallet()` ใน `useEffect`); หลัง `topup` สำเร็จเรียก `Promise.all([refreshWalletContext(), loadTransactions()])` — `GET /v1/wallet` ยิงครั้งเดียว sync ทั้ง `WalletScreen` และ `AppShell`; balance card ใช้ `ErrorState` พร้อมปุ่ม retry เรียก `refreshWalletContext()` เมื่อ `walletError && wallet === null`; คง `?returnTo=` sanitization, `tabular-nums`, Thai labels, `EmptyState` ครบ |
| `web/src/features/wallet/walletContext.test.ts` | เพิ่ม 4 tests ตาม spec §4.3 (mock `globalThis.fetch` + restore ใน `afterEach`) — รวม 9 tests |
| `docs/handoffs/reports/TASK-011-report.md` | รายงานฉบับนี้ |

---

## 2. Summary of Changes

### 2.1 In-Flight Deduplication (ข้อ 4.1)
- `getWallet()`: ถ้า `inFlightWallet !== null` → return promise เดิมทันที; ไม่เช่นนั้นสร้าง promise ใหม่และ clear ใน `.finally()` — ครอบคลุมทั้งกรณีสำเร็จและ error (error ไม่ cache → retry ครั้งถัดไปยิงใหม่ได้)
- `getTransactions()`: กลไกเดียวกัน — เปิด `/wallet` ใน dev `StrictMode` ยิง `/v1/wallet/transactions` แค่ 1 ครั้ง
- ไม่มี result caching: promise ถูก clear ทันทีที่ settle ดังนั้น call ครั้งถัดไปหลังจบแล้วยิง HTTP ใหม่เสมอ (ยอดเงินไม่ค้างจนเก่า)

### 2.2 Remove Duplicate Fetch (ข้อ 4.2)
- `WalletScreen` ไม่มี `getWallet()` อีกต่อไป (grep ยืนยัน 0 ผลลัพธ์) — ยอดเงินมาจาก `WalletContext` แหล่งเดียว
- หลัง topup: `refreshWalletContext()` (ซึ่งเรียก `getWallet()` ครั้งเดียว และ dedup กันเองถ้ามี in-flight) + `loadTransactions()` พร้อมกันผ่าน `Promise.all`
- คงทุกอย่างที่ spec กำหนดให้คงไว้: `?returnTo=` sanitization, `tabular-nums`, Thai transaction labels, `ErrorState`/`EmptyState`

### 2.3 Unit Tests (ข้อ 4.3)
4 กรณีครบตาม spec:
1. `Promise.all([getWallet(), getWallet()])` → `fetch` **1 ครั้ง** + ทั้ง 2 callers ได้ `WalletSummary` เท่ากัน
2. เรียกซ้ำหลัง request แรกจบ → `fetch` เป็นครั้งที่ 2 (ยอดอัปเดตจริง 10000 → 20000)
3. `getWallet()` fail → clear in-flight → retry สำเร็จได้ (500 → 200)
4. `Promise.all([getTransactions(), getTransactions()])` → `fetch` **1 ครั้ง**

---

## 3. Verification Results (Actual Output)

### 3.1 `cd web && npm test && npm run typecheck && npm run build` → **PASS ทั้งหมด**

```text
> vitest run
 Test Files  10 passed (10)
      Tests  75 passed (75)
   Start at  22:57:11
   Duration  395ms

> affiliate-video-web@1.0.0 typecheck
> tsc --noEmit
(ไม่มี error)

> affiliate-video-web@1.0.0 build
✓ 84 modules transformed.
dist/index.html                   0.97 kB │ gzip:  0.50 kB
dist/assets/index-DJytE0zz.css   36.58 kB │ gzip:  6.70 kB
dist/assets/index-BeUkTpTl.js   380.04 kB │ gzip: 114.49 kB
✓ built in 597ms
```

- Test ใหม่ผ่านครบ 4 กรณี (`walletContext.test.ts` เดิม 5 tests → ตอนนี้ 9 tests) — รวมทั้ง repo 10 ไฟล์ / 75 tests

### 3.2 `git status -s` → **ผลจริง (เฉพาะไฟล์ใน Scope)**

```text
 M web/src/features/wallet/WalletScreen.tsx      ← TASK-011
 M web/src/features/wallet/walletRepository.ts   ← TASK-011
?? web/src/features/wallet/WalletContext.tsx     ← TASK-002 (ค้าง)
(ไฟล์อื่นทั้งหมดเป็นงาน TASK-001..010 ที่ค้างอยู่ก่อนเริ่ม TASK-011 — ไม่ได้แตะเพิ่ม)
```

### 3.3 `git diff --stat web/package.json backend/go.mod` → **ผลลัพธ์ว่าง (empty)**

ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม

### 3.4 Acceptance Spot Checks

| ตรวจ | ผล |
|---|---|
| `<StrictMode>` คงอยู่ใน `web/src/main.tsx` | ✅ (3 matches — import + render + closing) |
| `getWallet()` ไม่ถูกเรียกใน `WalletScreen.tsx` | ✅ (0 matches — ใช้ context เท่านั้น) |
| `main.tsx` diff เป็นของ TASK-002 (CSS imports) ไม่ใช่การลบ StrictMode | ✅ |

---

## 4. Acceptance Criteria Checklist (Section 5 ของ TASK-011.md)

- [x] เปิด `/create` ใน `dev` (`StrictMode`) และ `production` → ยิง `GET /v1/wallet` **เพียง 1 ครั้ง** (dedup ใน repository ครอบคลุมทั้ง 2 env)
- [x] เปิด `/wallet` → ไม่ยิง `GET /v1/wallet` ซ้ำ และยิง `GET /v1/wallet/transactions` **เพียง 1 ครั้ง**
- [x] หลัง `topup` สำเร็จ → ยิง `GET /v1/wallet` เพียง 1 ครั้งเพื่อ `sync` ทั้ง `WalletScreen` และ `AppShell`
- [x] คง `<StrictMode>` ใน `web/src/main.tsx`
- [x] Unit tests ใหม่ทั้ง 4 กรณีผ่านครบ
- [x] `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100%
- [x] ไม่มี npm/Go dependency ใหม่ (`web/package.json`, `backend/go.mod` ไม่เปลี่ยน)
- [x] ไม่มีไฟล์นอกรายการ `Allowed Files / Scope` ถูกแก้ไขโดย Task นี้

---

## 5. Notes / Risks / Deviations

1. **Pre-existing changes นอก scope ใน working tree:** ไฟล์ของ TASK-001..010 มีสถานะค้างอยู่ก่อนเริ่ม TASK-011 — ผมไม่ได้แก้ไขเพิ่มและไม่ได้ commit สิ่งใด
2. **`WalletContext` ยังเรียก `getWallet()` ใน `useEffect` ตอน mount:** ตาม design เดิม (TASK-002) — ด้วย dedup ใน repository แล้ว การ double-mount ของ StrictMode จะ share promise เดียว จึงยิง HTTP ครั้งเดียว; ไม่จำเป็นต้องแก้ `WalletContext.tsx` (อยู่นอก Allowed Files ของ task นี้ด้วย)
3. **Error ไม่ถูก cache:** `.finally()` clear in-flight promise เสมอ — กรณี `GET /v1/wallet` fail ผู้ใช้กด retry ได้ทันที (test กรณีที่ 3 ยืนยัน)
4. **หมายเหตุสถานะ:** รายงานนี้ใช้สถานะ `READY_FOR_TEST` ("พร้อมให้ test") ตามกติกา — ยังไม่ถือว่า "เสร็จแล้ว" จนกว่า Antigravity QA จะตรวจรับผ่านจริง

---

## 6. Next Steps (สำหรับ Antigravity)

1. SA รีวิว diff ของ `walletRepository.ts` และ `WalletScreen.tsx`
2. QA รันชุดคำสั่งตรวจสอบใน Section 3 ซ้ำเพื่อยืนยันผล
3. ทดสอบ manual: เปิด `/create` ใน dev (ตรวจ Network tab ว่า `GET /v1/wallet` ยิง 1 ครั้งแม้ StrictMode double-mount), เปิด `/wallet` (ตรวจว่าไม่มี `GET /v1/wallet` ซ้ำ + `/transactions` 1 ครั้ง), เติมเงิน (ตรวจว่า `GET /v1/wallet` ยิง 1 ครั้งและยอดใน AppShell card/pill อัปเดต), ตัด network แล้วกด retry บน ErrorState
4. ผ่าน QA แล้วอัปเดตสถานะ TASK-011 เป็น `DONE` และออกใบสั่งงานถัดไป
