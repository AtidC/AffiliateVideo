# TASK-007 — Phase 5: Frontend Integration (URL-First Routes, Layer 2 Critic QA UI, Projects & Character Library, Saved Character Picker & Wallet Polish)

> **Status:** `DONE` *(QA Passed หลัง Fix Round 1 วันที่ 2026-12-25 — Web 65/65 tests + typecheck + build, Worker 21/21, Backend go test + go vet ผ่านครบ, แก้ครบ QA-BUG-1..4)*  
> **Assigned To:** GitHub Copilot (DeepSeek / GLM via Deploy.com in VS Code)  
> **Issued By:** Antigravity (PM / SA / UX-UI / QA)  
> **Depends On:** `TASK-006` (`DONE`)

---

## 1. Objective

เชื่อม Frontend (`web/`) เข้ากับ Backend & D1 APIs ที่สร้างไว้ใน `TASK-005` และ `TASK-006` ให้ครบทั้ง End-to-End Flow และทนต่อการ Refresh หน้าเว็บ:

1. **URL-First Routes (`ADR-05`):**
   - เพิ่ม routes `/projects/:projectId/preview`, `/projects/:projectId/runs/:runId`, `/projects/:projectId/result` (คง aliases `/creative`, `/progress`, `/result` ไว้เพื่อความเข้ากันได้)
   - สร้าง project จริงผ่าน `POST /v1/projects` เมื่อกด `"สร้าง Video Prompt"` แล้วเปิด `/projects/:projectId/preview` ทันทีระหว่าง `AiThinkingView`
   - Refresh หน้าเว็บได้ทุกขั้นตอนโดย hydrate จาก Backend (`getProject`, `getLatestPlan`, `getRun`)
2. **Single-CTA Confirm Without Double-Submit (`ADR-04`):**
   - ใน `CreativePreviewScreen` กด **"ยืนยันและเริ่ม Generate"** → เรียก `confirmAndGenerate(...)` ครั้งเดียว → `refresh()` ยอด `WalletContext` → นำทางไป `/projects/:projectId/runs/:runId` พร้อม `{ state: { run } }`
   - ใน `GenerationProgressScreen` เมื่อมี `:runId` ใน URL ให้ **อ่าน/poll เท่านั้น (`getRun` / `pollRun`) ห้ามเรียก `confirmAndGenerate` ซ้ำ**
3. **2-Layer Prompt Preflight QA UI (`QA-CP-09`):**
   - อัปเกรด `PromptPreflightQaCard.tsx` (แสดงทั้งใน Structured และ Raw Prompt) ให้เรียก `POST /v1/projects/{id}/qa-check` เพื่อแสดง **Layer 2 Critic LLM QA** (Object Count, Continuity, Physics) พร้อม Traffic Light, badge `"ใช้ผลแคช"`, ชี้เป้า Shot, ปุ่ม `"ให้ AI แก้จุดนี้ให้"` และจัดการกรณี `501`/`503` อย่างสุภาพ
4. **Real Projects Screen (`ProjectsScreen.tsx`):**
   - แสดงรายการโปรเจกต์จริงจาก `GET /v1/projects` พร้อมช่องค้นหา (`?q=`), filter chips (`ทั้งหมด`, `แบบร่าง`, `กำลังสร้าง`, `เสร็จแล้ว`, `ล้มเหลว`), Loading/Empty/Error states และปุ่มเปิดต่อตามสถานะ (draft → preview, generating → run, completed → result)
5. **Real Character-Only Library (`CharacterLibraryScreen.tsx`) & Saved Character Picker:**
   - เชื่อม `GET/POST/PATCH/DELETE /v1/characters` พร้อมอัปโหลดรูปผ่าน Presigned URL, Privacy Notice, **Explicit Face Consent (`consentVersion: 'v1'`)**, เปลี่ยนชื่อ, และยืนยันก่อนลบ (Character-only library — ไม่มี Scene/Style/Props)
   - เชื่อมโหมด `saved` ใน `CharacterPicker.tsx` ให้โหลดรายการจริงจาก `listCharacters()` และเลือกส่ง `characterId` + `sourceUri` ได้
6. **Wallet Screen Polish (`WalletScreen.tsx`):**
   - ปรับใช้ shared UI primitives (`Card`, `Button`, `Badge`, `EmptyState`, `ErrorState`), `tabular-nums`, label ภาษาไทยสำหรับประเภทธุรกรรม (`เติมเงิน`, `จองยอด`, `ตัดจ่ายจริง`, `คืนยอดจอง`) และซิงก์ `WalletContext`

---

## 2. Mandatory Context to Read First

- `AGENTS.md` (§3.2, §3.3, §3.4, §3.6, §3.9)
- `docs/02-ux-ui-spec.md`
- `docs/03-architecture.md` (§2.2, §3 Canonical API Surface)
- `docs/04-qa-test-plan.md` (`QA-CP-09`, `QA-FIN-04`)
- `docs/handoffs/TASK-007.md` (ใบสั่งงานนี้)

---

## 3. Allowed Files / Scope (Strict Boundary — `web/` only + report)

อนุญาตให้แก้ไข/สร้างได้ **เฉพาะไฟล์ต่อไปนี้เท่านั้น**:

- `web/src/App.tsx`
- `web/src/core/api/client.ts` *(เพิ่ม `api.delete` สำหรับ DELETE character)*
- `web/src/styles/product-flow.css`
- `web/src/features/projects/projectsRepository.ts` *(สร้างใหม่)*
- `web/src/features/projects/projectHelpers.ts` *(สร้างใหม่)*
- `web/src/features/projects/projectHelpers.test.ts` *(สร้างใหม่)*
- `web/src/features/projects/ProjectsScreen.tsx`
- `web/src/features/characters/charactersRepository.ts` *(สร้างใหม่)*
- `web/src/features/characters/characterValidation.ts` *(สร้างใหม่)*
- `web/src/features/characters/characterValidation.test.ts` *(สร้างใหม่)*
- `web/src/features/characters/CharacterLibraryScreen.tsx`
- `web/src/features/product_input/productInputRules.ts`
- `web/src/features/product_input/productInputRules.test.ts`
- `web/src/features/product_input/components/CharacterPicker.tsx`
- `web/src/features/product_input/ProductInputScreen.tsx`
- `web/src/features/creative_preview/creativeRepository.ts`
- `web/src/features/creative_preview/components/PromptPreflightQaCard.tsx`
- `web/src/features/creative_preview/CreativePreviewScreen.tsx`
- `web/src/features/generation/generationRepository.ts` *(เพิ่ม `signal` + `encodeURIComponent` ใน `getRun`)*
- `web/src/features/generation/GenerationProgressScreen.tsx`
- `web/src/features/result/VideoResultScreen.tsx`
- `web/src/features/wallet/WalletScreen.tsx`
- `docs/handoffs/reports/TASK-007-report.md` *(สร้างใหม่)*

**Explicit Out of Scope (ห้ามแตะใน Task นี้):**
- **ห้ามเพิ่ม npm หรือ Go dependency ใหม่** (`web/package.json`, `backend/go.mod` ต้องไม่เปลี่ยน)
- **ห้ามแก้** `backend/`, `worker/`, `extension/`, `app/`, หรือ `scripts/d1/`

---

## 4. Explicit Pitfalls to Avoid (Lessons from TASK-003..TASK-006 QA)

1. **React Rules of Hooks:** ประกาศ `useState`, `useEffect`, `useMemo`, `useCallback`, `useRef` **ทั้งหมดก่อน** conditional early `return` เสมอ!
2. **Keep `<ExtensionBanner />`** render ด้านบนใน `ProductInputScreen.tsx` (ห้ามเผลอลบเหมือน `TASK-004`)
3. **Internal Navigation:** ใช้ `<Link>` / `useNavigate()` จาก `react-router-dom` เสมอ (ห้ามใช้ `<a href="/...">` หรือ `window.location.assign` ที่ทำให้ reload ทั้งหน้าและล้าง Context)
4. **No `confirmAndGenerate` Double-Submit:** เมื่อ `CreativePreviewScreen` เรียก `confirmAndGenerate` แล้ว navigate ไป `/projects/:projectId/runs/:runId`, หน้า `GenerationProgressScreen` **ต้องเรียกเฉพาะ `getRun(runId)` / `pollRun(runId)` เท่านั้น — ห้ามเรียก `confirmAndGenerate` ซ้ำเมื่อมี `:runId` ใน URL**
5. **`AbortController` Cleanup:** ยกเลิก request เมื่อ unmount หรือเปลี่ยน `projectId`/`revision` สำหรับ `getLatestPlan`, `checkPromptQA`, `getRun`
6. **Structured View Rule (`AGENTS.md` §3.2):** ห้ามแสดงการ์ด `Object & Physics Locks`, `Action–Speech Lock` หรือ `Negative Prompt` ในโหมด Structured และต้องแสดง `PromptPreflightQaCard` + `AiRefineBar` **ทั้ง 2 โหมด**
7. **Zero Mock Financial Data:** ห้ามใส่ค่า mock balance, mock receipt หรือ mock project/character list ใน production UI

---

## 5. Implementation Requirements

### 5.1 Routes (`web/src/App.tsx`)
- เพิ่ม:
  - `/projects/:projectId/preview` → `<CreativePreviewScreen />`
  - `/projects/:projectId/runs/:runId` → `<GenerationProgressScreen />`
  - `/projects/:projectId/result` → `<VideoResultScreen />`
- คง `/creative`, `/progress`, `/result` aliases เดิมไว้

### 5.2 Projects Feature (`web/src/features/projects/`)
- `projectsRepository.ts`:
  - `ProjectSummary` interface ตรงกับ `backend/internal/domain/project.go`
  - `createProject(input)` → `POST /v1/projects`
  - `listProjects(filters?: { status?: string; q?: string }, signal?: AbortSignal)` → `GET /v1/projects`
  - `getProject(id, signal?)` → `GET /v1/projects/{id}`
- `projectHelpers.ts` (+ `projectHelpers.test.ts`):
  - `projectStatusLabel(status)` → ภาษาไทย (`แบบร่าง`, `กำลังสร้าง`, `เสร็จแล้ว`, `ล้มเหลว`)
  - `projectStatusTone(status)` → `'neutral' | 'primary' | 'success' | 'danger'`
  - `projectActionTarget(project)` → `{ label, to }`:
    - `generating` (มี `latestRunId`) → `/projects/${id}/runs/${latestRunId}` (`ดูความคืบหน้า`)
    - `completed` (มี `latestRunId`) → `/projects/${id}/result` (`ดูวิดีโอและใบเสร็จ`)
    - `failed` (มี `latestRunId`) → `/projects/${id}/runs/${latestRunId}` (`ตรวจสอบ / ลองใหม่`)
    - อื่น ๆ → `/projects/${id}/preview` (`เปิดรีวิว Prompt`)
- `ProjectsScreen.tsx`:
  - ช่องค้นหา (`q`) + status filter chips (`ทั้งหมด`, `แบบร่าง`, `กำลังสร้าง`, `เสร็จแล้ว`, `ล้มเหลว`)
  - Grid แสดง thumbnail, ชื่อสินค้า, status badge, เวลาอัปเดตล่าสุด, ปุ่มเปิดต่อตาม `projectActionTarget`
  - จัดการ `LoadingState`, `EmptyState` (พร้อมปุ่มไป `/create`), `ErrorState` (พร้อมปุ่มลองใหม่)

### 5.3 Character-Only Library (`web/src/features/characters/`)
- `charactersRepository.ts`:
  - `CharacterAssetView` interface ตรงกับ `backend/internal/domain/character.go`
  - `listCharacters(signal?)` → `GET /v1/characters`
  - `createCharacter({ name, sourceUri, consentAccepted, consentVersion })` → `POST /v1/characters`
  - `renameCharacter(id, name)` → `PATCH /v1/characters/{id}`
  - `deleteCharacter(id)` → `DELETE /v1/characters/{id}`
- `characterValidation.ts` (+ `characterValidation.test.ts`):
  - `CHARACTER_CONSENT_VERSION = 'v1'`
  - `validateCharacterCreate({ name, sourceUri, consentAccepted })` → Thai error string หรือ `null`
- `CharacterLibraryScreen.tsx`:
  - แสดงรายการตัวละครจริง (รูป + ชื่อ + ปุ่มเปลี่ยนชื่อ + ปุ่มลบพร้อม confirmation modal)
  - ปุ่ม **`+ เพิ่มตัวละคร`** เปิด Modal: ชื่อตัวละคร + อัปโหลดรูปผ่าน `uploadImageViaPresignedUrl` + Privacy Notice + **Explicit Face Consent Checkbox**
  - ไม่มี Scene/Style/Props tabs หรือปุ่มใด ๆ (Character-only library)

### 5.4 Product Input & Saved Character Picker (`web/src/features/product_input/`)
- `productInputRules.ts` (+ `productInputRules.test.ts`):
  - เพิ่มการตรวจกรณี `characterMode === 'saved'` ต้องมี `hasCharacterImage` (เช่น `กรุณาเลือกตัวละครที่บันทึกไว้ก่อนดำเนินการ`)
- `CharacterPicker.tsx`:
  - เพิ่ม props optional `selectedCharacterId?: string | null` และ `onSelectedCharacterChange?: (char: { id: string; sourceUri: string } | null) => void`
  - เมื่อเลือกโหมด `saved` ให้โหลดรายการจริงจาก `listCharacters()` (พร้อม loading/error/empty state + `<Link to="/characters">`)
  - กดเลือกตัวละคร → ไฮไลต์การ์ดและส่ง `{ id, sourceUri }` กลับ parent
- `ProductInputScreen.tsx`:
  - คง `<ExtensionBanner />` ไว้ด้านบน
  - เมื่อกด `"สร้าง Video Prompt"`:
    1. สร้าง `projectId` จริงผ่าน `createProject({ productUrl, productTitle, referenceImages: chosenImages, brief, format: '9:16', characterId })` (ถ้า API ล้มเหลวแสดง error ชัดเจน ห้ามเดา ID ปลอม)
    2. ส่ง `characterImageUrl` สำหรับทั้งโหมด `upload` และ `saved` เข้า `preview.beginPreview(chosenImages, characterImageUrl)`
    3. `navigate(\`/projects/${project.id}/preview\`)` ทันทีเพื่อให้เห็น `AiThinkingView`
    4. ยิง `generatePreview({ projectId: project.id, ... }, controller.signal)` ในพื้นหลัง

### 5.5 Creative Preview, URL Hydration & Layer 2 Critic QA (`web/src/features/creative_preview/`)
- `creativeRepository.ts`:
  - เพิ่ม `getLatestPlan(projectId, signal?)` → `GET /v1/projects/${projectId}/creative-plans/latest`
  - เพิ่ม `checkPromptQA(projectId, revision?, signal?)` → `POST /v1/projects/${projectId}/qa-check` (ส่ง typed `PromptQAReport`)
- `PromptPreflightQaCard.tsx`:
  - คง Layer 1 instant lint เดิมไว้ทั้งหมด
  - เพิ่ม section **Layer 2 AI Physics & Continuity QA**:
    - ปุ่ม **`ตรวจ Physics & Continuity (AI)`** (loading state ระหว่างตรวจ)
    - แสดง status Traffic Light, summary, badge `"ผลแคช"` เมื่อ `report.cached === true`
    - แสดงรายการ issues (`object_count`, `continuity`, `physics`, `other`) พร้อมป้าย Shot (ถ้ามี) และปุ่ม **`ให้ AI แก้จุดนี้ให้`** เรียก `onAutoFix`
    - หาก backend ตอบ `501` / `503` หรือ error ให้แสดงข้อความสุภาพ (ไม่ crash และไม่บล็อก Layer 1)
- `CreativePreviewScreen.tsx`:
  - อ่าน `const { projectId } = useParams()`
  - หากมี `projectId` และ `!preview.isLoading` และ `preview.plan.projectId !== projectId` → hydrate ด้วย `Promise.all([getProject(projectId, signal), getLatestPlan(projectId, signal)])` แล้วเรียก `preview.loadPlan(plan, project.referenceImages ?? [])` (พร้อม loading/error state + `AbortController` cleanup)
  - จัดการ Layer 2 QA state แยกตาม `(plan.projectId, plan.revision)` (reset เมื่อ revision เปลี่ยน)
  - อัปเดต `confirmGenerate()` เป็น **Single-CTA Flow (ADR-04)**:
    - เตรียม `references` จาก `preview.referenceImages` (product_image) + `preview.characterImageUrl` (character_image ถ้ามี)
    - เรียก `confirmAndGenerate(...)` ครั้งเดียว (backend auto-approve `draft` + reserve + submit)
    - `await refreshWallet()` (sync `WalletContext`!)
    - บันทึก `sessionStorage['affiliatevideo:last-run']` และ `navigate(\`/projects/${plan.projectId}/runs/${run.id}\`, { state: { run } })`

### 5.6 Generation Progress & Video Result URL Hydration
- `GenerationProgressScreen.tsx`:
  - อ่าน `const { projectId, runId } = useParams()`
  - **หากมี `runId` ใน URL:** ห้ามเรียก `confirmAndGenerate` ซ้ำ! ให้อ่านจาก `location.state?.run` (ถ้า `id === runId`) หรือ `getRun(runId)` แล้วเข้าสู่ auto-poll loop ทุก 4 วินาทีเมื่อ `!isRunTerminal(run.status)`
  - หากไม่มี `runId` (legacy `/progress`): คง flow เดิมไว้
  - เมื่อกด `"ดูวิดีโอและใบเสร็จ"`: บันทึก `sessionStorage` และ navigate ไป `projectId ? \`/projects/${projectId}/result\` : '/result'` พร้อม `{ state: { run } }`
- `VideoResultScreen.tsx`:
  - อ่าน `const { projectId } = useParams()`
  - ลำดับแหล่งข้อมูล `run`: `location.state?.run` → ถ้ามี `projectId` และไม่มี state ให้โหลด `getProject(projectId)` → `getRun(project.latestRunId)` → fallback `sessionStorage` (เฉพาะกรณีไม่มี `projectId`)
  - คง `<video controls playsInline>`, scene switcher, ปุ่มดาวน์โหลด และ Receipt จริงจาก integer satang (ไม่มี mock numbers)

### 5.7 Wallet Screen Polish (`web/src/features/wallet/WalletScreen.tsx`)
- ใช้ shared UI primitives (`Badge`, `Button`, `EmptyState`, `ErrorState`) และคลาส `tabular-nums`
- แปลง `tx.type` เป็น label ภาษาไทยชัดเจน (`topup` → `เติมเงิน`, `reserve` → `จองยอด`, `capture` → `ตัดจ่ายจริง`, `release` → `คืนยอดจอง`, `refund` → `คืนเงิน`)
- คง `?returnTo=` sanitization (ห้าม open redirect) และ sync `WalletContext` หลังเติมเงินสำเร็จ

---

## 6. Acceptance Criteria (Definition of Done)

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
- [x] ไม่มีไฟล์นอกรายการ `Allowed Files / Scope` ถูกแก้ไข

---

## 7. Required Verification Commands

```bash
cd web && npm test && npm run typecheck && npm run build
cd backend && CGO_ENABLED=0 go test ./... && go vet ./...
node --test worker/test/*.test.mjs
git status -s
git diff --stat web/package.json backend/go.mod
```

---

## 8. Handoff Report (Write to Repo)

เขียนรายงานฉบับเต็มลงไฟล์ **`docs/handoffs/reports/TASK-007-report.md`** (ใช้สถานะ `READY_FOR_TEST` หรือ `BLOCKED` — ห้ามใช้คำว่า "เสร็จแล้ว" ก่อนผ่าน QA จริง) และตอบสั้น ๆ ในแชทพร้อมยืนยัน path ของไฟล์รายงานครับ

---

## 9. QA Review Findings — Fix Round 1 (Must Fix Before DONE)

ผลการตรวจ QA รอบที่ 1: automated checks ผ่านครบ (Web 65/65 tests + typecheck + build, ไม่มี dependency ใหม่, และอนุมัติการเพิ่ม `api.delete` ใน `client.ts` กับ `signal` ใน `generationRepository.ts` เข้า Scope แล้ว) แต่พบ **3 P0 bugs และ 1 P1 issue** จากการตรวจโค้ดจริงที่ต้องแก้ก่อนปิด `DONE`:

### `QA-BUG-1` [P0 — `VideoResultScreen.tsx` แสดงวิดีโอ/ใบเสร็จผิดโปรเจกต์จาก `sessionStorage` เมื่อเปิด `/projects/:projectId/result`]
- **ไฟล์:** `web/src/features/result/VideoResultScreen.tsx`
- **สาเหตุ:** `useState` อ่าน `readRunFromSessionStorage()` เสมอแม้มี `projectId` ใน URL และ `useEffect` มี `if (!projectId || run) return;` ทำให้เมื่อผู้ใช้เปิดผลลัพธ์ของโปรเจกต์ B จากหน้า `/projects` จะเห็นวิดีโอและใบเสร็จเก่าของโปรเจกต์ A ที่ค้างอยู่ใน `sessionStorage` แทน
- **วิธีแก้:**
  1. เมื่อมี `projectId` ใน URL ห้าม fallback ไป `readRunFromSessionStorage()` (ใช้เฉพาะ `readRunFromLocation(location.state)` เท่านั้น; `sessionStorage` ใช้เฉพาะ route เดิม `/result` ที่ไม่มี `projectId`)
  2. Reset `run` และ re-hydrate จาก `getProject(projectId)` → `getRun(project.latestRunId)` เมื่อ `projectId` เปลี่ยน (พร้อม `AbortController` cleanup)

### `QA-BUG-2` [P0 — `GenerationProgressScreen.tsx` ข้าม `getRun(runId)` เมื่อ `stateRun` มี `scenes: []` → วิดีโอไม่ขึ้นและแสดง 0/0 Scenes]
- **ไฟล์:** `web/src/features/generation/GenerationProgressScreen.tsx`
- **สาเหตุ:**
  1. `POST /v1/projects/{id}/confirm-and-generate` คืนเฉพาะ `run` ไม่มี `scenes` (`generationRepository.ts` แปลงเป็น `scenes: []`) เมื่อ `CreativePreviewScreen` ส่ง `{ state: { run } }` มาที่ `/projects/:projectId/runs/:runId` แล้ว `GenerationProgressScreen` ตั้ง `setRun(stateRun)` แล้ว `return` ทันทีโดยไม่เรียก `getRun(urlRunId)` หาก run จบเร็ว (`succeeded` / `failed`) polling loop จะไม่ทำงาน ทำให้แสดง `0 จาก 0 Scenes` และส่ง `scenes: []` ไปหน้าผลลัพธ์ (ขึ้น "ยังไม่มีคลิปที่สำเร็จ")
  2. `urlRunId` ขาดจาก dependency array ของ `start` และ `startedRef` ไม่รองรับการสลับ `urlRunId`
- **วิธีแก้:**
  1. เมื่อมี `urlRunId`: ใช้ `stateRun` เป็นค่าเริ่มต้นก่อนได้ แต่ถ้าไม่มี `stateRun` หรือ `stateRun.scenes.length === 0` **ต้องเรียก `getRun(urlRunId, signal)`** เพื่อดึง scenes จริงเสมอ
  2. ใส่ `urlRunId` ใน dependency array ของ `start`, รองรับการสลับ `urlRunId` (ไม่ล็อกด้วย `startedRef` ถาวรข้าม `urlRunId`) และเพิ่ม `AbortController` cleanup เมื่อ unmount หรือเปลี่ยน `urlRunId`

### `QA-BUG-3` [P0 — Layer 2 QA Crash เมื่อ `qaReport.issues` เป็น `null`/`undefined` + ไม่มี `AbortController` ใน `runQACheck`]
- **ไฟล์:** `web/src/features/creative_preview/creativeRepository.ts`, `web/src/features/creative_preview/CreativePreviewScreen.tsx`, `web/src/features/creative_preview/components/PromptPreflightQaCard.tsx`
- **สาเหตุ:**
  1. Go struct `PromptQAReport.Issues` มี `omitempty` เมื่อผล QA ผ่านไม่มี issues backend จะส่ง `issues: null` หรือละ field → `qaReport.issues.length > 0` ใน `PromptPreflightQaCard.tsx` จะ throw `TypeError` crash ทั้งหน้า
  2. `runQACheck()` ใน `CreativePreviewScreen.tsx` ไม่มี `AbortController` และไม่ abort เมื่อเปลี่ยน revision หรือ unmount ทำให้ผล QA เก่าของ revision 1 อาจกลับมาเขียนทับ revision 2
- **วิธีแก้:**
  1. Normalize ใน `checkPromptQA`: `const issues = Array.isArray(data.issues) ? data.issues : []; return { ...data, issues };` (และ guard `Array.isArray(qaReport.issues)` ใน `PromptPreflightQaCard.tsx`)
  2. เพิ่ม `qaAbortRef` ใน `CreativePreviewScreen.tsx`, ส่ง `controller.signal` เข้า `checkPromptQA`, abort เมื่อเรียกซ้ำ / เปลี่ยน `[plan.projectId, plan.revision]` / unmount และ ignore `AbortError`

### `QA-BUG-4` [P1 — ข้อความเก่าในโหมด `saved` และขาด Abort Cleanup ใน `CharacterPicker.tsx`]
- **ไฟล์:** `web/src/features/product_input/components/CharacterPicker.tsx`
- **สาเหตุ:** `OPTIONS` โหมด `saved` ยังมีข้อความเก่า `'เลือกจากคลังตัวละครของคุณ (รองรับรายการจริงในเฟสถัดไป)'` และ `loadSaved` ไม่ส่ง `AbortSignal` / ไม่มี unmount cleanup
- **วิธีแก้:**
  1. แก้ข้อความเป็น `'เลือกจากคลังตัวละครที่คุณบันทึกไว้'`
  2. ใช้ `AbortController` ใน `useEffect` ส่ง `signal` เข้า `listCharacters(signal)`, ignore `AbortError`, และ cleanup เมื่อ unmount หรือเปลี่ยนโหมด

### การตรวจสอบและส่งรายงาน Fix Round 1
```bash
cd web && npm test && npm run typecheck && npm run build
```
หลังแก้ครบและรันผ่านแล้ว ให้เพิ่มหัวข้อ **Fix Round 1** ใน **`docs/handoffs/reports/TASK-007-report.md`** พร้อมผลรันจริงและคงสถานะ `READY_FOR_TEST` ครับ

---

## 10. QA Sign-Off (`DONE`)

- **วันที่ปิดงาน:** 2026-12-25
- **ผู้ตรวจรับ:** Antigravity (SA / QA)
- **ผลการตรวจ Fix Round 1:** ยืนยันจากโค้ดจริงว่า `QA-BUG-1`..`QA-BUG-4` ถูกแก้ครบถ้วน
  - `QA-BUG-1`: `VideoResultScreen.tsx` ใช้ `sessionStorage` เฉพาะ legacy `/result` และ re-hydrate จาก `getProject(projectId)` → `getRun(project.latestRunId)` ทุกครั้งที่ `projectId` หรือ `location.state` เปลี่ยน
  - `QA-BUG-2`: `GenerationProgressScreen.tsx` ใช้ `stateRun` เป็นค่าเริ่มต้นก่อนได้แต่เรียก `getRun(urlRunId, signal)` เสมอเพื่อดึง scenes จริง รองรับการสลับ `urlRunId` พร้อม `AbortController` cleanup
  - `QA-BUG-3`: `checkPromptQA` normalize `issues` เป็น array เสมอ, `PromptPreflightQaCard.tsx` guard `Array.isArray(qaReport.issues)`, และ `CreativePreviewScreen.tsx` เพิ่ม `qaAbortRef` abort เมื่อเรียกซ้ำ/เปลี่ยน revision/unmount
  - `QA-BUG-4`: `CharacterPicker.tsx` แก้ข้อความโหมด `saved` เป็น `'เลือกจากคลังตัวละครที่คุณบันทึกไว้'` และเพิ่ม `AbortController` cleanup ใน `useEffect`
- **ผลรันตรวจสอบซ้ำโดย QA:**
  - `cd web && npm test` → **65/65 PASS** (10 files)
  - `cd web && npm run typecheck && npm run build` → **PASS** (749ms)
  - `node --test worker/test/*.test.mjs` → **21/21 PASS**
  - `git diff --stat web/package.json web/package-lock.json backend/go.mod` → ว่าง (0 new deps)
  - *(Backend Go tests ไม่มีการแก้ไฟล์ใน `backend/` และ Copilot ยืนยันผ่านทุก package)*
