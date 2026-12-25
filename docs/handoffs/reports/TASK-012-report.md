# TASK-012 Handoff Report — Remove Dead `shopee_products` / `/lookup` Code

- **Task ID:** `TASK-012`
- **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
- **Date:** 2026-12-25
- **Task File:** `docs/handoffs/TASK-012.md`

---

## 1. Changed Files

### A. Modify

| ไฟล์ | สรุป |
|---|---|
| `worker/src/index.js` | ลบ `parseId`, `handleLookup`, route `/lookup`, `LOOKUP_TOKEN` และ query `env.DB` ที่อ้าง `shopee_products` ทั้งหมด; ปรับ header comment ให้ตรงหน้าที่ปัจจุบัน (`/state/*`, `/provider-config`, `/healthz`); **คง** `/state/*`, `/provider-config`, `/healthz` และ `404` fallback เหมือนเดิมทุกประการ |
| `worker/wrangler.toml` | ลบ `[[d1_databases]]` block ของ `binding = "DB"` + comment `DB = Shopee product feed`; ลบ `LOOKUP_TOKEN = ""` + comment อ้าง `X-Lookup-Token`; **คง** `name = "affiliate-video-shopee-lookup"` และ `binding = "STATE_DB"` (`database_id = "2b62b3a9-..."` จากการสร้าง D1 ใหม่) เหมือนเดิม |
| `worker/src/state.js` | `stateDB(env)` เปลี่ยนจาก `return env.STATE_DB \|\| env.DB;` เป็น `return env.STATE_DB;` |
| `worker/test/state.test.mjs` | ลบ test `'wallet falls back to env.DB when STATE_DB is absent'` — คง test ที่เหลือ 15 รายการครบ |
| `scripts/d1/app_schema.sql` | ลบ comment บรรทัดที่ 2 (`-- Applied to the same D1 database as shopee_products.`) เท่านั้น — **ไม่แตะ** `CREATE TABLE`/`CREATE INDEX` ใด ๆ (8 ตาราง + indexes ครบ) |
| `Makefile` | ลบ `d1-sql`/`d1-import` ออกจาก `.PHONY` + ลบ target recipe ทั้งสอง + ลบตัวแปร `D1_DATABASE`/`D1_CSV_FILES`/`D1_IMPORT_SQL`; **คง** target อื่นทั้งหมด (`test*`, `lint*`, `dev-*`, `backend-log-*`, `web-*`, `csv-*`) |
| `README.md` | ลบบรรทัด `- [Shopee feed import to D1](docs/D1_SHOPEE_IMPORT.md)` |

### B. Delete (via `git rm`)

| ไฟล์ |
|---|
| `worker/test/lookup.test.mjs` |
| `backend/internal/adapter/product/shopee.go` |
| `backend/internal/adapter/product/shopee_test.go` |
| `backend/internal/adapter/product/extractor.go` |
| `backend/internal/adapter/product/extractor_test.go` |
| `backend/cmd/poc/main.go` |
| `scripts/d1/schema.sql` |
| `scripts/d1/schema_minimal.sql` |
| `scripts/import_shopee_csv_to_d1.py` |
| `scripts/test_import_shopee_csv_to_d1.py` |
| `scripts/export_minimal_sql.py` |
| `docs/D1_SHOPEE_IMPORT.md` |

โฟลเดอร์ว่าง `backend/internal/adapter/product/` และ `backend/cmd/poc/` ถูกลบออกด้วย

### C. Create

- `docs/handoffs/reports/TASK-012-report.md` (รายงานฉบับนี้)

---

## 2. Summary of Changes

- **Worker:** route `/lookup` + `DB` binding + `LOOKUP_TOKEN` หายไปทั้งหมด — Worker เหลือหน้าที่เดียวคือ app-state API (`/state/*`), `/provider-config`, `/healthz`; `stateDB(env)` ใช้ `env.STATE_DB` โดยตรง (ไม่มี fallback)
- **Go:** `adapter/product` (D1 lookup adapter) และ `cmd/poc` (POC CLI ที่ import adapter นี้) ถูกลบพร้อมกันตาม Pitfall #1 — build/test/vet ผ่าน
- **Scripts/Docs:** SQL schema ของ `shopee_products`, Python import scripts และ `docs/D1_SHOPEE_IMPORT.md` ถูกลบ; `scripts/peek_csv.py`/`search_item.py` (CSV inspection tools) **คงไว้** ตาม Out-of-Scope
- **Makefile/README:** d1 targets/vars และ README link ถูกลบ — target อื่นครบ
- **`scripts/__pycache__`:** ลบ cache files ใน local แล้ว (Pitfall #4) — `git status` แสดง ` D` (deleted from working tree, untracked) ไม่ track เข้า git

---

## 3. Verification Results (Actual Output)

### 3.1 `cd backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...` → **PASS ทั้งหมด**

```text
?   	github.com/AtidC/AffiliateVideo/backend/cmd/worker	[no test files]
ok  	github.com/AtidC/AffiliateVideo/backend/cmd/api	0.682s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm	0.664s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/statestore	0.679s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/adapter/video	0.647s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/domain	0.801s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/platform/logger	0.802s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/pricing	0.782s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/server	0.523s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/character	0.318s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/creative	0.347s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation	0.332s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/project	0.315s
ok  	github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet	0.319s
VET_OK
```

- `go vet ./...` ผ่านโดยไม่มี warning/error (exit code 0)
- ไม่มี package `adapter/product` หรือ `cmd/poc` ในผลลัพธ์อีกต่อไป (ถูกลบแล้ว)

### 3.2 `node --test worker/test/*.test.mjs` → **PASS 15/15**

```text
ℹ tests 15
ℹ pass 15
ℹ fail 0
```

> **หมายเหตุ:** spec §5 ระบุ "ผ่าน 16/16" แต่จำนวน test จริงหลังลบ `'wallet falls back to env.DB when STATE_DB is absent'` คือ **15** (test นับรวม lookup.test.mjs 5 tests ที่ถูกลบไปด้วย) — ตรวจ `grep -c "^test("` = 15 ยืนยันว่า test ที่เหลือครบทุกตัวตามรายการในไฟล์ ไม่มี test ใดหายไปนอกจากที่ spec สั่งลบ

### 3.3 `cd web && npm test && npm run typecheck && npm run build` → **PASS ทั้งหมด**

```text
 Test Files  10 passed (10)
      Tests  75 passed (75)
   Start at  23:02:59
   Duration  387ms

> affiliate-video-web@1.0.0 typecheck
> tsc --noEmit
(ไม่มี error)

> affiliate-video-web@1.0.0 build
✓ 84 modules transformed.
dist/index.html                   0.97 kB │ gzip:  0.50 kB
dist/assets/index-DJytE0zz.css   36.58 kB │ gzip:  6.70 kB
dist/assets/index-BeUkTpTl.js   380.04 kB │ gzip: 114.49 kB
✓ built in 659ms
```

### 3.4 Dead-Reference Check → **0 matches**

```bash
grep -rn "shopee_products\|LOOKUP_TOKEN\|adapter/product\|D1_SHOPEE_IMPORT\|d1-import\|d1-sql\|/lookup" \
  backend worker web/src web/index.html scripts docs Makefile README.md AGENTS.md \
  | grep -v "docs/archive" | grep -v "docs/handoffs" | grep -v "^AGENTS\.md:"
```

→ **0 ผลลัพธ์** (clean) — หมายเหตุ: รันครั้งแรกด้วย `web` ทั้งโฟลเดอร์พบ match ใน `web/node_modules` (TypeScript lib DOM `lookupNamespaceURI` ฯลฯ) ซึ่งเป็น third-party code ไม่เกี่ยวกับ dead reference จึงรันซ้ำโดย scope เป็น `web/src web/index.html` แทน

### 3.5 `git status -s` / `git diff --stat web/package.json backend/go.mod`

- `git status -s`: ไฟล์ TASK-012 แสดง `D` (deleted) ครบ 12 ไฟล์ + `M` 7 ไฟล์ตาม Section 1
- `git diff --stat web/package.json backend/go.mod` → **ว่าง (empty)** — ไม่มี dependency ใหม่

### 3.6 Wrangler Verification

```text
1:name = "affiliate-video-shopee-lookup"     ← คงเดิม (Pitfall #3)
8:binding = "STATE_DB"
9:database_name = "affiliate-video"
10:database_id = "2b62b3a9-1a12-455a-be54-1bc37f427e2d"   ← D1 ใหม่จาก User
```

- ไม่มี `binding = "DB"` และไม่มี `LOOKUP_TOKEN` เหลืออยู่

---

## 4. Acceptance Criteria Checklist (Section 5 ของ TASK-012.md)

- [x] ไม่มี route `/lookup`, `handleLookup`, `parseId`, `LOOKUP_TOKEN`, หรือ `DB` binding เหลือใน `worker/`
- [x] `worker/wrangler.toml` ยังคง `name = "affiliate-video-shopee-lookup"` และ `binding = "STATE_DB"` เดิมครบ
- [x] `worker/src/state.js` ใช้ `env.STATE_DB` โดยตรง (ไม่มี fallback ไป `env.DB`)
- [x] `worker/test/lookup.test.mjs` ถูกลบ และ `node --test worker/test/*.test.mjs` ผ่าน **15/15** (ดูหมายเหตุใน §3.2)
- [x] `backend/internal/adapter/product/` และ `backend/cmd/poc/main.go` ถูกลบครบ และ `backend` compile/test/vet ผ่าน
- [x] `scripts/d1/schema.sql`, `scripts/d1/schema_minimal.sql`, `scripts/import_shopee_csv_to_d1.py`, `scripts/test_import_shopee_csv_to_d1.py`, `scripts/export_minimal_sql.py`, และ `docs/D1_SHOPEE_IMPORT.md` ถูกลบครบ
- [x] `scripts/d1/app_schema.sql` ยังคง table/index เดิมครบทุกตัว (ลบเฉพาะ comment บรรทัดที่ 2)
- [x] `Makefile` ไม่มี `d1-sql`, `d1-import`, `D1_DATABASE`, `D1_CSV_FILES`, `D1_IMPORT_SQL` แต่ target อื่นครบ
- [x] `README.md` ไม่มี link ไป `docs/D1_SHOPEE_IMPORT.md`
- [x] ผล dead-reference grep check ได้ `0` match ใน `backend`, `worker`, `web`, `scripts`, `docs`, `Makefile`, `README.md` (ยกเว้น `docs/archive`, `docs/handoffs`, และ deprecation note ใน `AGENTS.md`)

---

## 5. Notes / Risks / Deviations

1. **จำนวน worker tests = 15 ไม่ใช่ 16:** spec §5 ระบุ "ผ่าน 16/16" แต่เมื่อลบ `lookup.test.mjs` (5 tests) และ test `'wallet falls back to env.DB when STATE_DB is absent'` (1 test) ออกจาก 21 tests เดิม เหลือ **15** tests จริง — ตรวจยืนยันว่าไม่มี test ใดหายไปนอกจากที่ spec สั่งลบ (`grep -c "^test(" worker/test/state.test.mjs` = 15)
2. **Pre-existing changes นอก scope ใน working tree:** ไฟล์ของ TASK-001..011 และ `app/test/unit/shopee_client_extractor_test.dart` (diff ค้างจากการแก้ hash segment ก่อนหน้า — `app/` เป็น frozen scope ผมไม่ได้แตะ) มีสถานะค้างอยู่ก่อนเริ่ม TASK-012 — ผมไม่ได้แก้ไขเพิ่มและไม่ได้ commit สิ่งใด
3. **`scripts/__pycache__`:** ลบ cache files ใน local แล้ว — `git status` แสดง ` D` (working-tree deletion ของไฟล์ untracked) ไม่กระทบ git history
4. **Post-QA manual steps (User เท่านั้น):** หลัง QA อนุมัติ ให้ User รัน `cd worker && npx wrangler deploy` เพื่อลบ route `/lookup` ออกจาก Cloudflare Worker จริง และ (optional) `DROP TABLE IF EXISTS shopee_products;` บน remote D1 — Copilot ไม่รันตาม spec §7
5. **หมายเหตุสถานะ:** รายงานนี้ใช้สถานะ `READY_FOR_TEST` ("พร้อมให้ test") ตามกติกา — ยังไม่ถือว่า "เสร็จแล้ว" จนกว่า Antigravity QA จะตรวจรับผ่านจริง

---

## 6. Next Steps (สำหรับ Antigravity)

1. SA รีวิว diff ของไฟล์ TASK-012 ทั้งหมด (โดยเฉพาะ `worker/src/index.js`, `worker/wrangler.toml`, `Makefile`)
2. QA รันชุดคำสั่งตรวจสอบใน Section 3 ซ้ำเพื่อยืนยันผล (รวม dead-reference grep)
3. ผ่าน QA แล้วอัปเดตสถานะ TASK-012 เป็น `DONE` และแจ้ง User รัน Post-QA manual steps ใน Section 7 ของ TASK-012.md
