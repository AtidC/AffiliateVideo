# TASK-001 Handoff Report — Phase 0: Stabilize Test Baseline, Build Config & State Store Bug

> **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
> **Reported By:** GitHub Copilot (Implementation Engineer)
> **Date:** 2026-12-25
> **Task File:** `docs/handoffs/TASK-001.md`

---

## 1. Task ID & Status

**`TASK-001` — `READY_FOR_TEST`**

ทำงานครบตาม Scope และ Acceptance Criteria ทั้ง 6 ข้อใน Section 5 ของ TASK-001.md โดยแก้บั๊กจริง 4 จุดที่ระบุใน Section 1 และไม่มีไฟล์นอก `Allowed Files / Scope` ถูกแก้ไขโดย Task นี้

---

## 2. Changed Files

| # | ไฟล์ | สถานะ | สรุปการเปลี่ยนแปลง |
|---|---|---|---|
| 1 | `backend/internal/usecase/generation/service.go` | Modified | `ConfirmAndGenerate`: เพิ่ม default `Resolution: ""` → `"720p"` ก่อน validate (สอดคล้องกับ `HiggsfieldGenerator.Submit` ที่ default `"720p"` อยู่แล้ว) — ค่าอื่นที่ไม่ใช่ `"480p"`/`"720p"` ยังคง reject ด้วย `ErrInvalidState` เหมือนเดิม ไม่ลดความเข้มงวดของ validation |
| 2 | `backend/internal/usecase/generation/service_test.go` | Modified | เพิ่ม `TestConfirmResolutionHandling` (5 subtests) ครอบข้อ 4.1: (a) `Resolution: ""` default เป็น `"720p"` และยืนยันค่าที่ส่งเข้า provider จริง, (b) `"480p"`/`"720p"` ผ่านและคิดราคาตาม config (15s × 700 satang/s = 10,500 satang), (c) `"1080p"`/`"invalid"` ถูก reject ด้วย `ErrInvalidState` พร้อมยืนยัน wallet ไม่ถูกหักเงินเมื่อ reject |
| 3 | `Makefile` | Modified | ลบ duplicate `test:` target (เดิมบรรทัด 30 `test: test-backend test-web` ถูกทับด้วยบรรทัด 39 `test: test-backend test-app`) เหลือจุดเดียว: `test: test-backend test-web test-worker` + เพิ่ม target `test-worker:` รัน `node --test worker/test/*.test.mjs` + อัปเดต `.PHONY` — คง `test-app` ไว้เป็น standalone target สำหรับ Flutter port ภายหลัง |
| 4 | `worker/src/state.js` | Modified | แก้ `await env.DB.batch(stmts)` → `await stateDB(env).batch(stmts)` ครบทั้ง 3 จุด: `mutateWallet`, `putPlan`, `putRun` — ทำงานถูกต้องเมื่อ `env.STATE_DB` ถูกกำหนดแยกจาก `env.DB` |
| 5 | `worker/test/state.test.mjs` | **Created (ใหม่)** | 12 unit tests สำหรับ `handleState` ด้วย in-memory D1 stub: STATE_DB-only env สำหรับ `POST /state/wallet/topup`, `/wallet/reserve`, `/wallet/capture`, `/state/plan`, `/state/plan/approve`, `/state/run`, `/state/run/by-key` ทำงานสำเร็จโดยไม่ throw TypeError + duplicate idempotency key → 409 `duplicate_key` + negative balance → 409 `insufficient_funds` + state token enforcement (401) + fallback ไป `env.DB` เมื่อไม่มี `STATE_DB` |
| 6 | `web/src/features/product_input/ProductInputScreen.tsx` | Modified | แก้เฉพาะข้อความใน `friendlyApiError` (`provider_not_configured`): `'ยังไม่ได้ตั้งค่า Creative AI (DeepSeek) กรุณาตั้งค่า DEEPSEEK_API_KEY'` → `'ยังไม่ได้ตั้งค่า Creative AI กรุณาตรวจสอบการตั้งค่า LLM_API_KEY ที่ฝั่งเซิร์ฟเวอร์'` — ไม่แตะส่วนอื่นของไฟล์ |

**รวม:** 5 ไฟล์แก้ไข + 1 ไฟล์สร้างใหม่ — ทั้งหมดอยู่ใน `Allowed Files / Scope` ของ TASK-001

---

## 3. Verification Results (ผลรันคำสั่งจริง)

รันครบทุกคำสั่งใน Section 6 ของ TASK-001.md เมื่อ 2026-12-25:

### 3.1 Backend (Go)

```bash
cd backend && CGO_ENABLED=0 go test ./... && go vet ./...
```

**ผลจริง: PASS ทั้งหมด**

```text
?   	github.com/AtidC/AffiliateVideo/backend/cmd/poc	[no test files]
?   	github.com/AtidC/AffiliateVideo/backend/cmd/worker	[no test files]
ok  	github.com/AtidC/AffiliateVideo/backend/cmd/api	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/product	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/statestore	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/video	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/domain	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/pricing	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/server	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/creative	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation	(cached)
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet	(cached)
BACKEND_OK
```

- `go vet ./...` ผ่านโดยไม่มี warning/error (exit code 0)
- ก่อนแก้: `internal/usecase/generation` FAIL 5 เทสต์ (`invalid state: resolution  is not supported`) → หลังแก้: **0 failures**

### 3.2 Web (React + TypeScript + Vite)

```bash
cd web && npm test && npm run typecheck && npm run build
```

**ผลจริง: PASS ทั้งหมด**

```text
> vitest run
 Test Files  2 passed (2)
      Tests  2 passed (2)

> affiliate-video-web@1.0.0 typecheck
> tsc --noEmit
(ไม่มี error)

> affiliate-video-web@1.0.0 build
✓ 62 modules transformed.
dist/index.html                   0.66 kB │ gzip:  0.37 kB
dist/assets/index-D2-z9lC-.css   12.50 kB │ gzip:  3.35 kB
dist/assets/index-BvtC5_b4.js   310.77 kB │ gzip: 96.36 kB
✓ built in 627ms
WEB_OK
```

### 3.3 Worker (Cloudflare Workers)

```bash
node --test worker/test/*.test.mjs
```

**ผลจริง: PASS ทั้งหมด (17/17)**

```text
✔ wallet topup works with STATE_DB only (env.DB undefined)
✔ wallet reserve then capture works with STATE_DB only
✔ duplicate wallet idempotency key returns 409
✔ negative wallet balance returns 409 insufficient_funds
✔ putPlan and getPlan work with STATE_DB only
✔ putPlan rejects component without integer version
✔ approvePlan flips draft to approved with STATE_DB only
✔ putRun and getRun work with STATE_DB only
✔ duplicate run idempotency key returns 409
✔ run by-key lookup works with STATE_DB only
✔ state token is enforced
✔ wallet falls back to env.DB when STATE_DB is absent
(lookup.test.mjs: 5 tests ผ่านทั้งหมด)
ℹ tests 17
ℹ pass 17
ℹ fail 0
```

### 3.4 Git Status & Diff Stat

```bash
git status -s
git diff --stat
```

**ผลจริง:**

```text
 M .github/copilot-instructions.md        ← pre-existing (นอก scope, ไม่ได้แตะโดย Task นี้)
 M Makefile                               ← TASK-001
 M backend/internal/usecase/generation/service.go        ← TASK-001
 M backend/internal/usecase/generation/service_test.go   ← TASK-001
 M contracts/provider/higgsfield.md       ← pre-existing (นอก scope, ไม่ได้แตะโดย Task นี้)
 M web/src/features/product_input/ProductInputScreen.tsx ← TASK-001
 M worker/src/state.js                    ← TASK-001
?? AGENTS.md                              ← pre-existing untracked (เอกสาร Antigravity)
?? docs/00-project-brief.md               ← pre-existing untracked
?? docs/01-requirements.md                ← pre-existing untracked
?? docs/02-ux-ui-spec.md                  ← pre-existing untracked
?? docs/03-architecture.md                ← pre-existing untracked
?? docs/04-qa-test-plan.md                ← pre-existing untracked
?? docs/handoffs/                         ← pre-existing untracked
?? worker/test/state.test.mjs             ← TASK-001 (สร้างใหม่)

 .github/copilot-instructions.md                    | 76 +++++++++++++++-------
 Makefile                                           |  9 +--
 backend/internal/usecase/generation/service.go     |  5 ++
 .../internal/usecase/generation/service_test.go    | 57 ++++++++++++++++
 .../features/product_input/ProductInputScreen.tsx  |  2 +-
 contracts/provider/higgsfield.md                   | 10 +++
 worker/src/state.js                                |  6 +-
 7 files changed, 132 insertions(+), 33 deletions(-)
```

### 3.5 Makefile Duplicate Check

```bash
make -n test
```

**ผลจริง (dry-run):**

```text
cd backend && CGO_ENABLED=0 go test ./...
cd web && npm test
node --test worker/test/*.test.mjs
```

- `grep -n "^test:" Makefile` → เหลือเพียง `32:test: test-backend test-web test-worker` (จุดเดียว)
- `make test` ตอนนี้รัน Backend + Web + Worker ครบ (เดิม `test-web` ถูกทับและไม่ถูกรัน)

---

## 4. Acceptance Criteria Checklist (Section 5 ของ TASK-001.md)

- [x] `cd backend && CGO_ENABLED=0 go test ./...` ผ่าน 100% ทุก package (0 failures)
- [x] `cd backend && go vet ./...` ผ่านโดยไม่มี warning/error
- [x] `cd web && npm test && npm run typecheck && npm run build` ผ่าน 100%
- [x] `node --test worker/test/lookup.test.mjs worker/test/state.test.mjs` ผ่าน 100% (17/17)
- [x] `Makefile` ไม่มี duplicate `test:` target และมี `test-worker` target
- [x] ไม่มีไฟล์ใดนอกรายการ `Allowed Files / Scope` ถูกแก้ไขโดย Task นี้

---

## 5. Notes / Risks

1. **Pre-existing changes นอก scope ใน working tree:** `.github/copilot-instructions.md` และ `contracts/provider/higgsfield.md` มี diff ค้างอยู่ก่อนเริ่ม TASK-001 และไฟล์เอกสาร (`AGENTS.md`, `docs/00–04`, `docs/handoffs/`) เป็น untracked อยู่แล้ว — ทั้งหมดเป็นงานของ Antigravity ผมไม่ได้แก้ไขเพิ่ม และไม่ได้ commit สิ่งใด
2. **Test stub ขอบเขต:** `worker/test/state.test.mjs` ใช้ in-memory D1 stub ที่จำลอง unique index (`idx_wallet_tx_idem`, `idx_runs_idem`) และ upsert semantics ตรงตาม `scripts/d1/app_schema.sql` — ไม่ได้รัน D1 จริง การทดสอบ integration กับ D1 จริงเป็นหน้าที่ของ QA ตาม test plan
3. **พฤติกรรมที่เปลี่ยน (intentional):** `ConfirmAndGenerate` รับ `Resolution: ""` ได้แล้ว (default `"720p"`) — แก้ที่ root cause ตามแนวทางที่ TASK-001 กำหนด ไม่ใช่การ skip/ลด test
4. **ยังไม่ได้รัน `make test` แบบเต็ม:** เพราะจะรัน `test-app` (Flutter) ด้วยซึ่งต้องใช้ Flutter toolchain และ `app/` เป็น frozen scope — ใช้คำสั่งตรวจสอบแยกชุดตาม Section 6 แทน (ครบทุกข้อแล้ว)
5. **หมายเหตุสถานะ:** รายงานนี้ใช้สถานะ `READY_FOR_TEST` ("พร้อมให้ test") ตามกติกา — ยังไม่ถือว่า "เสร็จแล้ว" จนกว่า Antigravity QA จะตรวจรับผ่านจริง

---

## 6. Next Steps (สำหรับ Antigravity)

1. SA รีวิว diff ของ 6 ไฟล์ใน Section 2 (โดยเฉพาะ default resolution ใน `service.go` และ `stateDB(env).batch` ใน `state.js`)
2. QA รันชุดคำสั่งตรวจสอบใน Section 3 ซ้ำเพื่อยืนยันผล
3. ทดสอบ manual ตาม `docs/04-qa-test-plan.md` (ถ้ามีข้อกำหนดเพิ่มเติมสำหรับ Phase 0)
4. ผ่าน QA แล้วอัปเดตสถานะ TASK-001 เป็น `DONE` และออกใบสั่งงาน `TASK-002`
