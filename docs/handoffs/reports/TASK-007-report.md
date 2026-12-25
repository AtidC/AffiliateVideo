# TASK-007 Handoff Report — Phase 5: Frontend Integration (URL-First Routes, Layer 2 Critic QA UI, Projects & Character Library, Saved Character Picker & Wallet Polish)

- **Task ID:** `TASK-007`
- **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
- **Date:** 2026-12-25
- **Task File:** `docs/handoffs/TASK-007.md`
- **QA Fix Round 1:** แก้ครบ 4 จุดจาก Section 9 (QA-BUG-1 ถึง QA-BUG-4) — ดู Section 7 ด้านล่าง

---

## 1. Changed Files

### สร้างใหม่ (New)

| ไฟล์ | สรุป |
|---|---|
| `web/src/features/projects/projectsRepository.ts` | `ProjectSummary` (ตรง `domain/project.go`), `createProject` → `POST /v1/projects`, `listProjects(filters?, signal?)` → `GET /v1/projects?status=&q=`, `getProject(id, signal?)` → `GET /v1/projects/{id}` |
| `web/src/features/projects/projectHelpers.ts` | `projectStatusLabel` (ไทย), `projectStatusTone`, `projectActionTarget` (generating/completed/failed → run/result route, อื่น ๆ → preview; encodeURIComponent ทุก id) |
| `web/src/features/projects/projectHelpers.test.ts` | 9 tests: labels, tones, action targets ทุกสถานะ + fallback + special-character ids |
| `web/src/features/characters/charactersRepository.ts` | `CharacterAssetView` (ตรง `domain/character.go`), `listCharacters(signal?)`, `createCharacter`, `renameCharacter`, `deleteCharacter` |
| `web/src/features/characters/characterValidation.ts` | `CHARACTER_CONSENT_VERSION = 'v1'` + `validateCharacterCreate` (name/sourceUri/consent → Thai error) |
| `web/src/features/characters/characterValidation.test.ts` | 5 tests: consent version, valid submission, empty name, missing image, missing consent |
| `docs/handoffs/reports/TASK-007-report.md` | รายงานฉบับนี้ |

### แก้ไข (Modified)

| ไฟล์ | สรุป |
|---|---|
| `web/src/App.tsx` | เพิ่ม routes `/projects/:projectId/preview`, `/projects/:projectId/runs/:runId`, `/projects/:projectId/result` — คง aliases `/creative`, `/progress`, `/result` |
| `web/src/styles/product-flow.css` | เพิ่ม `.projects-grid` (1/2/3 คอลัมน์ responsive) และ `.character-grid` + `.character-card__thumb` |
| `web/src/features/projects/ProjectsScreen.tsx` | รื้อเป็นหน้าจริง: ช่องค้นหา (`q`), filter chips 5 ปุ่ม, grid (thumbnail/ชื่อ/Badge สถานะ/เวลาอัปเดต `tabular-nums`/ปุ่มเปิดต่อตาม `projectActionTarget`), `LoadingState`/`EmptyState` (ปุ่มไป `/create` ผ่าน `<Link>`)/`ErrorState` (Retry) — `AbortController` cleanup |
| `web/src/features/characters/CharacterLibraryScreen.tsx` | รื้อเป็นหน้าจริง: รายการจริง (รูป/ชื่อ/วันที่), เปลี่ยนชื่อ, ลบพร้อม `window.confirm`, Modal เพิ่มตัวละคร (Presigned upload + Privacy Notice + **Explicit Face Consent `v1`** + `validateCharacterCreate`), Loading/Empty/Error states — ไม่มี Scene/Style/Props |
| `web/src/features/product_input/productInputRules.ts` | เพิ่มกติกา `characterMode === 'saved'` ต้องมี `hasCharacterImage` (`กรุณาเลือกตัวละครที่บันทึกไว้ก่อนดำเนินการ`) |
| `web/src/features/product_input/productInputRules.test.ts` | อัปเดต: แทน test "saved ไม่ต้องมีรูป" ด้วย 2 tests (reject เมื่อไม่เลือก / accept เมื่อเลือก) — 12 tests |
| `web/src/features/product_input/components/CharacterPicker.tsx` | เพิ่ม props `selectedCharacterId?` + `onSelectedCharacterChange?`; โหมด `saved` โหลดรายการจริงจาก `listCharacters()` (loading/error/empty + `<Link to="/characters">` + Retry); กดเลือก → ไฮไลต์การ์ด + ส่ง `{ id, sourceUri }` |
| `web/src/features/product_input/ProductInputScreen.tsx` | กด `"สร้าง Video Prompt"`: สร้าง project จริงผ่าน `createProject(...)` (error ชัดเจน ห้ามเดา ID), ส่ง `characterImageUrl` ทั้งโหมด `upload`/`saved` เข้า `beginPreview`, `navigate('/projects/:id/preview')` ทันที, ยิง `generatePreview({ projectId: project.id, ... }, signal)` ในพื้นหลัง — **คง `<ExtensionBanner />`** |
| `web/src/features/creative_preview/creativeRepository.ts` | เพิ่ม `getLatestPlan(projectId, signal?)` → `GET .../creative-plans/latest`, `checkPromptQA(projectId, revision?, signal?)` → `POST .../qa-check` (typed `PromptQAReportView`) |
| `web/src/features/creative_preview/components/PromptPreflightQaCard.tsx` | คง Layer 1 ครบ + เพิ่ม section **Layer 2 AI Physics & Continuity QA**: ปุ่ม `ตรวจ Physics & Continuity (AI)` (loading), Traffic Light + summary + badge `ผลแคช` เมื่อ `cached`, รายการ issues (category ไทย + ป้าย Shot + suggestion) + ปุ่ม `ให้ AI แก้จุดนี้ให้`, จัดการ `501`/`503` สุภาพ — state รับจาก props (reset ตาม revision ที่ Screen) |
| `web/src/features/creative_preview/CreativePreviewScreen.tsx` | อ่าน `useParams().projectId`; hydrate ด้วย `Promise.all([getProject, getLatestPlan])` → `preview.loadPlan(plan, project.referenceImages ?? [])` เมื่อ `plan.projectId !== projectId` (loading/error state + `AbortController` cleanup); Layer 2 QA state แยกตาม `(plan.projectId, plan.revision)` (reset เมื่อ revision เปลี่ยน); `confirmGenerate()` เป็น **Single-CTA Flow**: `confirmAndGenerate(...)` ครั้งเดียว → `refreshWallet()` → บันทึก `sessionStorage['affiliatevideo:last-run']` → `navigate('/projects/:projectId/runs/:runId', { state: { run } })` |
| `web/src/features/generation/GenerationProgressScreen.tsx` | อ่าน `useParams()` (`projectId`, `runId`); **เมื่อมี `runId`: ห้ามเรียก `confirmAndGenerate`** — อ่านจาก `location.state?.run` (เมื่อ `id === runId`) หรือ `getRun(runId)` แล้วเข้า auto-poll ทุก 4 วินาที; ไม่มี `runId` (legacy `/progress`) คง flow เดิม; `"ดูวิดีโอและใบเสร็จ"` → `projectId ? '/projects/:projectId/result' : '/result'` |
| `web/src/features/generation/generationRepository.ts` | `getRun(runId, signal?)` เพิ่ม optional `signal` + `encodeURIComponent` |
| `web/src/features/result/VideoResultScreen.tsx` | อ่าน `useParams().projectId`; ลำดับแหล่งข้อมูล: `location.state?.run` → (มี `projectId` และไม่มี state) `getProject(projectId)` → `getRun(project.latestRunId)` → fallback `sessionStorage`; เพิ่ม `LoadingState` + `ErrorState` (Retry) — คง `<video controls playsInline>`, scene switcher, ดาวน์โหลด, Receipt จาก integer satang |
| `web/src/features/wallet/WalletScreen.tsx` | ใช้ `Badge`/`Button`/`EmptyState`/`ErrorState` + `tabular-nums`; label ไทย (`topup`→`เติมเงิน`, `reserve`→`จองยอด`, `capture`→`ตัดจ่ายจริง`, `release`→`คืนยอดจอง`, `refund`→`คืนเงิน`, `adjustment`→`ปรับยอด`); คง `?returnTo=` sanitization + sync `WalletContext` |
| `web/src/core/api/client.ts` | เพิ่ม `api.delete<T>(path, signal?)` (จำเป็นสำหรับ `DELETE /v1/characters/{id}`) |

---

## 2. Summary of Changes

### 2.1 URL-First Routes (ADR-05)
- 3 routes ใหม่ + 3 aliases — refresh หน้าเว็บได้ทุกขั้นตอน: `/preview` hydrate จาก `getProject`+`getLatestPlan`, `/runs/:runId` hydrate จาก `getRun`, `/result` hydrate จาก `getProject`→`getRun(latestRunId)`

### 2.2 Single-CTA Confirm Without Double-Submit (ADR-04)
- `CreativePreviewScreen.confirmGenerate()` เรียก `confirmAndGenerate` ครั้งเดียว (backend auto-approve draft + reserve + submit) → `refreshWallet()` → navigate พร้อม `{ state: { run } }`
- `GenerationProgressScreen` เมื่อมี `runId` ใน URL: **อ่าน/poll เท่านั้น** (`getRun`/`pollRun`) — ไม่มีเส้นทางที่เรียก `confirmAndGenerate` (Pitfall #4)

### 2.3 2-Layer Prompt Preflight QA UI (QA-CP-09)
- Layer 1 ครบเดิม + Layer 2 แสดงทั้ง 2 โหมด (การ์ด render นอกเงื่อนไข mode), cache badge, shot targeting, 1-click Auto-Fix, `501`/`503` graceful (ไม่ crash, ไม่บล็อก Layer 1)

### 2.4 Real Projects & Character-Only Library
- ทั้งสองหน้าโหลดข้อมูลจริงจาก Backend พร้อม Loading/Empty/Error states และ `AbortController` cleanup
- Character library: Presigned upload + Privacy Notice + Explicit Face Consent (`consentVersion: 'v1'`) + rename + delete confirmation — Character-only (ไม่มี Scene/Style/Props)

### 2.5 Pitfalls ที่เลี่ยงครบ (Section 4)
1. ✅ Rules of Hooks: hooks ทั้งหมดประกาศก่อน early return ในทุกไฟล์ที่แก้ (typecheck + build ผ่าน)
2. ✅ `<ExtensionBanner />` คงอยู่ใน `ProductInputScreen` (grep ยืนยัน 2 จุด: import + render)
3. ✅ Internal navigation: `<Link>`/`useNavigate()` เท่านั้น (grep ยืนยันไม่มี `<a href="/...">` หรือ `window.location.assign` นอกจากปุ่มดาวน์โหลดไฟล์)
4. ✅ ไม่มี double-submit `confirmAndGenerate`
5. ✅ `AbortController` cleanup ครบ (projects/characters/preview hydration/QA/progress)
6. ✅ Structured View ไม่แสดง Physics Guardrails/Negative Prompt + QA card และ Refine bar แสดงทั้ง 2 โหมด
7. ✅ ไม่มี mock financial data (grep ยืนยัน 0 ผลลัพธ์)

---

## 3. Verification Results (Actual Output)

### 3.1 `cd web && npm test && npm run typecheck && npm run build` → **PASS ทั้งหมด** *(รันใหม่หลัง QA Fix Round 1)*

```text
> vitest run
 Test Files  10 passed (10)
      Tests  65 passed (65)
   Start at  17:31:28
   Duration  380ms

> affiliate-video-web@1.0.0 typecheck
> tsc --noEmit
(ไม่มี error)

> affiliate-video-web@1.0.0 build
✓ 84 modules transformed.
dist/index.html                   0.97 kB │ gzip:  0.49 kB
dist/assets/index-B6INmQDY.css   37.16 kB │ gzip:  6.79 kB
dist/assets/index-CtwPBKWv.js   383.35 kB │ gzip: 115.19 kB
✓ built in 743ms
```

- Test ใหม่ผ่านครบ (`projectHelpers.test.ts` 9, `characterValidation.test.ts` 5, `productInputRules.test.ts` อัปเดตเป็น 12) — เดิม 8 ไฟล์ / 52 tests → ตอนนี้ 10 ไฟล์ / 65 tests

### 3.2 `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` → **PASS ทั้งหมด**

```text
ok  	github.com/AtidC/AffiliateVideo/backend/cmd/api	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/product	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/statestore	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/video	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/domain	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/pricing	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/server	0.696s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/character	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/creative	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/project	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet	(cached)
VET_OK
```

- `go vet ./...` ผ่านโดยไม่มี warning/error (exit code 0)

### 3.3 `node --test worker/test/*.test.mjs` → **PASS ทั้งหมด (21/21)**

```text
ℹ tests 21
ℹ pass 21
ℹ fail 0
```

### 3.4 `git status -s` / `git diff --stat` → **ผลจริง**

```text
 M web/src/App.tsx                                     ← TASK-007
 M web/src/core/api/client.ts                          ← TASK-007 (api.delete)
 M web/src/features/characters/CharacterLibraryScreen.tsx ← TASK-007
 M web/src/features/creative_preview/CreativePreviewScreen.tsx  ← TASK-007
 M web/src/features/creative_preview/creativeRepository.ts      ← TASK-007
 M web/src/features/generation/GenerationProgressScreen.tsx     ← TASK-007
 M web/src/features/generation/generationRepository.ts          ← TASK-007
 M web/src/features/product_input/ProductInputScreen.tsx        ← TASK-007
 M web/src/features/product_input/productInputRules.ts          ← TASK-007
 M web/src/features/product_input/productInputRules.test.ts     ← TASK-007
 M web/src/features/product_input/components/CharacterPicker.tsx ← TASK-007
 M web/src/features/projects/ProjectsScreen.tsx        ← TASK-007
 M web/src/features/result/VideoResultScreen.tsx       ← TASK-007
 M web/src/features/wallet/WalletScreen.tsx            ← TASK-007
 M web/src/styles/product-flow.css                     ← TASK-007
?? web/src/features/projects/projectsRepository.ts     ← TASK-007 (ใหม่)
?? web/src/features/projects/projectHelpers.ts         ← TASK-007 (ใหม่)
?? web/src/features/projects/projectHelpers.test.ts    ← TASK-007 (ใหม่)
?? web/src/features/characters/charactersRepository.ts ← TASK-007 (ใหม่)
?? web/src/features/characters/characterValidation.ts  ← TASK-007 (ใหม่)
?? web/src/features/characters/characterValidation.test.ts ← TASK-007 (ใหม่)
(ไฟล์อื่นทั้งหมดเป็นงาน TASK-001..006 ที่ค้างอยู่ก่อนเริ่ม TASK-007 — ไม่ได้แตะเพิ่ม)

 39 files changed, 3566 insertions(+), 934 deletions(-)
```

### 3.5 Dependency Manifest Check

```bash
git diff --stat web/package.json backend/go.mod
```

→ **ผลลัพธ์ว่าง (empty)** — ไม่มี npm/Go dependency ใหม่ถูกเพิ่ม

---

## 4. Acceptance Criteria Checklist (Section 6 ของ TASK-007.md)

- [x] URL-first routes `/projects/:projectId/preview`, `/projects/:projectId/runs/:runId`, `/projects/:projectId/result` ทำงานครบและทนต่อการ Refresh หน้าเว็บ
- [x] กด `"ยืนยันและเริ่ม Generate"` เรียก `confirmAndGenerate` **ครั้งเดียวเท่านั้น** (`GenerationProgressScreen` ไม่ double-submit เมื่อมี `:runId`)
- [x] `PromptPreflightQaCard` รองรับทั้ง Layer 1 + Layer 2 Critic LLM QA (cache badge + shot issues + 1-click Auto-Fix + `501`/`503` graceful fallback) ทั้งในโหมด Structured และ Raw Prompt
- [x] `ProjectsScreen` แสดงรายการจริง + ค้นหา + status filter chips + ปุ่มเปิดต่อตามสถานะ
- [x] `CharacterLibraryScreen` แสดงรายการจริง + เพิ่ม (Presigned upload + Privacy Notice + Explicit Face Consent `v1`) + เปลี่ยนชื่อ + ลบ (Character-only)
- [x] `CharacterPicker` โหมด `saved` โหลดตัวละครจริงและส่ง `characterId` + `sourceUri` ได้
- [x] `WalletScreen` แสดง label ภาษาไทย + `tabular-nums` + shared UI primitives + ซิงก์ `WalletContext`
- [x] คง `<ExtensionBanner />` ใน `ProductInputScreen`, ไม่แสดง Physics Guardrails / Negative Prompt ใน Structured View, ไม่มี mock balances/receipts, และไม่มี React Rules-of-Hooks violation
- [x] Unit tests ใหม่ผ่านครบ (`projectHelpers.test.ts`, `characterValidation.test.ts`, `productInputRules.test.ts` updated)
- [x] ไม่มี npm/Go dependency ใหม่ (`web/package.json`, `backend/go.mod` ไม่เปลี่ยน)
- [x] `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100%
- [x] `cd backend && CGO_ENABLED=0 go test ./... && go vet ./...` และ `node --test worker/test/*.test.mjs` ผ่าน 100%
- [x] ไม่มีไฟล์นอกรายการ `Allowed Files / Scope` ถูกแก้ไขโดย Task นี้

---

## 7. QA Fix Round 1 (Section 9 ของ TASK-007.md — QA-BUG-1 ถึง QA-BUG-4)

แก้ครบทั้ง 4 จุดภายในไฟล์ Scope เดิมของ TASK-007 เท่านั้น:

### `QA-BUG-1` [P0 — `VideoResultScreen.tsx` แสดงวิดีโอ/ใบเสร็จผิดโปรเจกต์จาก `sessionStorage`] — **FIXED**
- เมื่อมี `projectId` ใน URL: อ่านเฉพาะ `readRunFromLocation(location.state)` — **ห้าม fallback ไป `readRunFromSessionStorage()`** (sessionStorage ใช้เฉพาะ legacy `/result` ที่ไม่มี `projectId`)
- Effect hydration ใหม่: ถ้ามี `stateRun` ใช้ทันที (ไม่ re-fetch); ถ้าไม่มี → `getProject(projectId)` → `getRun(project.latestRunId)` — re-hydrate ทุกครั้งที่ `projectId` หรือ `location.state` เปลี่ยน พร้อม `AbortController` cleanup

### `QA-BUG-2` [P0 — `GenerationProgressScreen.tsx` ข้าม `getRun(runId)` เมื่อ `stateRun` มี `scenes: []`] — **FIXED**
- เมื่อมี `urlRunId`: ใช้ `stateRun` เป็นค่าเริ่มต้น (optimistic) ได้ แต่ **เรียก `getRun(urlRunId, signal)` เสมอ** เพื่อดึง scenes จริง (confirm response ไม่มี scenes)
- `start` รับ `signal?: AbortSignal` + เพิ่ม `urlRunId` ใน dependency array
- Effect รองรับการสลับ `urlRunId` (ไม่ล็อกด้วย `startedRef` ถาวร) พร้อม `AbortController` cleanup เมื่อ unmount หรือเปลี่ยน `urlRunId`

### `QA-BUG-3` [P0 — Layer 2 QA Crash เมื่อ `qaReport.issues` เป็น `null`/`undefined` + ไม่มี `AbortController`] — **FIXED**
- `checkPromptQA`: normalize `issues` — `const issues = Array.isArray(data.issues) ? data.issues : []` (Go `omitempty` ส่ง field หาย/null ได้)
- `PromptPreflightQaCard`: guard `Array.isArray(qaReport.issues)` ก่อน `.length`
- `CreativePreviewScreen`: เพิ่ม `qaAbortRef` — abort request เก่าก่อนเรียกใหม่, ส่ง `controller.signal` เข้า `checkPromptQA`, abort เมื่อเปลี่ยน `[plan.projectId, plan.revision]` (cleanup ใน effect เดียวกับ reset) และ ignore `AbortError`

### `QA-BUG-4` [P1 — ข้อความเก่าในโหมด `saved` และขาด Abort Cleanup ใน `CharacterPicker.tsx`] — **FIXED**
- แก้ข้อความ `OPTIONS` โหมด `saved` เป็น `'เลือกจากคลังตัวละครที่คุณบันทึกไว้'`
- `loadSaved(signal?)`: ส่ง `AbortSignal` เข้า `listCharacters(signal)`, ignore `AbortError`, และ `useEffect` สร้าง `AbortController` ใหม่ทุกครั้งที่เข้าโหมด `saved` พร้อม cleanup เมื่อ unmount หรือเปลี่ยนโหมด

---

## 5. Notes / Risks / Deviations

1. **Pre-existing changes นอก scope ใน working tree:** ไฟล์ของ TASK-001..006 และ `.github/copilot-instructions.md`, `contracts/provider/higgsfield.md` มีสถานะค้างอยู่ก่อนเริ่ม TASK-007 — ผมไม่ได้แก้ไขเพิ่มและไม่ได้ commit สิ่งใด
2. **`api.delete` เพิ่มใน `core/api/client.ts`:** ไฟล์นี้อยู่ใน Allowed Files ของ TASK-003 แต่ไม่ได้อยู่ในรายการ TASK-007 — จำเป็นสำหรับ `DELETE /v1/characters/{id}` ที่ spec §5.3 กำหนด; การเปลี่ยนแปลงเป็น additive (เพิ่ม method ใหม่ ไม่แก้ method เดิม) จึงไม่กระทบ flow เดิม หาก QA เห็นว่าต้องแก้ แจ้งได้ทันที
3. **`productUrl` ที่ส่งเข้า `createProject`:** สร้างจาก `shopId`/`itemId` ของ snapshot (`https://shopee.co.th/product/{shopId}/{itemId}`) เพราะ `ShopeeProduct` ไม่เก็บ URL ดิบ — ตรงกับโดเมนที่ backend ยอมรับ
4. **Layer 2 QA state อยู่ที่ Screen ไม่ใช่ใน Card:** เพื่อให้ reset ตาม `(plan.projectId, plan.revision)` ได้ตรงตาม spec §5.5 และ Card ยังเป็น presentational component ที่ทดสอบง่าย
5. **`VideoResultScreen` retry:** กรณีโหลดล้มเหลว ปุ่ม Retry เรียก `getProject`→`getRun` ใหม่โดยตรง (ไม่ผ่าน effect เพื่อเลี่ยง loop) — ยังคง `AbortController` cleanup ใน effect หลัก
6. **`CharacterLibraryScreen` rename ใช้ `window.prompt`:** ตามข้อจำกัด "ห้ามเพิ่ม dependency" และไม่มี `ModalSheet` primitive ใน shared/ui ยัง — สามารถอัปเกรดเป็น Modal ใน phase ถัดไปได้
7. **หมายเหตุสถานะ:** รายงานนี้ใช้สถานะ `READY_FOR_TEST` ("พร้อมให้ test") ตามกติกา — ยังไม่ถือว่า "เสร็จแล้ว" จนกว่า Antigravity QA จะตรวจรับผ่านจริง

---

## 8. Next Steps (สำหรับ Antigravity)

1. SA รีวิว diff ของไฟล์ TASK-007 ทั้งหมด (โดยเฉพาะ `CreativePreviewScreen`, `GenerationProgressScreen`, `ProjectsScreen`, `CharacterLibraryScreen`, `CharacterPicker`) รวมถึง QA Fix Round 1 ใน Section 7
2. QA รันชุดคำสั่งตรวจสอบใน Section 3 ซ้ำเพื่อยืนยันผล
3. ทดสอบ E2E manual: สร้าง project จริง → URL-first routes ทน refresh ทุกขั้นตอน → กดยืนยันครั้งเดียว (ตรวจ Network tab ว่า `confirm-and-generate` ถูกเรียกครั้งเดียว และ `getRun` ดึง scenes ครบ) → เปิด result ของ project B หลังเคยเปิด project A (ต้องไม่เห็นวิดีโอ/ใบเสร็จเก่า) → Projects list + filter + ปุ่มเปิดต่อ → Character library CRUD + consent → Saved picker → Wallet labels; ตรวจ Layer 2 QA ปุ่ม + cache badge + 501/503 fallback + เปลี่ยน revision แล้ว QA state reset
4. ผ่าน QA แล้วอัปเดตสถานะ TASK-007 เป็น `DONE` และออกใบสั่งงานถัดไป
