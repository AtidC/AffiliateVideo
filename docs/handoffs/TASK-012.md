# TASK-012 — Remove Dead `shopee_products` / `/lookup` Code

| Field | Value |
|---|---|
| **Status** | `DONE` (QA passed 2026-12-25: Worker 15/15, Backend go test+vet, Web 75/75+typecheck+build, 0 dead refs) |
| **Owner (Implementer)** | GitHub Copilot |
| **Reviewer (SA / QA)** | Antigravity |
| **Depends on** | `TASK-010` (`DONE`) — independent of `TASK-011` (`web/` only) |
| **Report Output** | `docs/handoffs/reports/TASK-012-report.md` |

---

## 1. Objective

ลบ dead code และเอกสารเก่าทั้งหมดที่อ้างถึง table `shopee_products` ใน D1 ซึ่งเลิกใช้งานแล้ว (ระบบปัจจุบันดึงข้อมูลสินค้าผ่าน Chrome Extension zero-paste auto-sync เท่านั้น):

- Route `/lookup`, `handleLookup`, `parseId`, `LOOKUP_TOKEN`, และ `env.DB` binding ใน `worker/`
- Go D1 lookup adapter (`backend/internal/adapter/product/`) และ POC CLI ที่เรียกใช้ (`backend/cmd/poc/main.go`)
- SQL schema และ Python scripts สำหรับ import Shopee CSV ลง `shopee_products`
- `docs/D1_SHOPEE_IMPORT.md`, `Makefile` targets `d1-sql` / `d1-import`, และ link ใน `README.md`

> เอกสารหลัก (`AGENTS.md`, `docs/01-requirements.md`, `docs/03-architecture.md`, `docs/04-qa-test-plan.md`) ถูกอัปเดตโดย Antigravity แล้ว ไม่ต้องแก้ไขใน Task นี้

---

## 2. Allowed Files / Scope

### A. Modify

1. **`worker/src/index.js`**
   - ลบ `parseId`, `handleLookup`, `/lookup` route, `LOOKUP_TOKEN`, และ query `env.DB` ที่อ้าง `shopee_products`
   - ปรับ header comment ให้ตรงกับหน้าที่ปัจจุบัน (Cloudflare Worker สำหรับ `/state/*`, `/provider-config`, และ `/healthz`)
   - **คง** `/state/*`, `/provider-config`, `/healthz`, และ `404` fallback ไว้เหมือนเดิมทุกประการ
2. **`worker/wrangler.toml`**
   - ลบ `[[d1_databases]]` block ของ `binding = "DB"` และ comment ที่อ้างถึง `DB = Shopee product feed`
   - ลบ `LOOKUP_TOKEN = ""` และ comment ที่อ้าง `X-Lookup-Token` / `npx wrangler secret put LOOKUP_TOKEN`
   - **CRITICAL:** **ห้าม** เปลี่ยน `name = "affiliate-video-shopee-lookup"` และ **คง** `[[d1_databases]]` ของ `binding = "STATE_DB"` (`database_name = "affiliate-video"`, `database_id = "2b62b3a9-1a12-455a-be54-1bc37f427e2d"`) ไว้เหมือนเดิม เพื่อไม่ให้ live `workers.dev` URL และ `.env` พัง
3. **`worker/src/state.js`**
   - ปรับ `stateDB(env)` จาก `return env.STATE_DB || env.DB;` เป็น `return env.STATE_DB;`
4. **`worker/test/state.test.mjs`**
   - ลบ test ที่เลิกใช้แล้วชื่อ `'wallet falls back to env.DB when STATE_DB is absent'`
   - คง test ที่เหลือทั้ง 16 รายการไว้และต้องผ่านครบ
5. **`scripts/d1/app_schema.sql`**
   - ลบ comment บรรทัดที่ 2 (`-- Applied to the same D1 database as shopee_products.`) เท่านั้น
   - **ห้าม** แก้ไข statement `CREATE TABLE` หรือ `CREATE INDEX` ใด ๆ
6. **`Makefile`**
   - ลบ `d1-sql` และ `d1-import` ออกจาก `.PHONY` และลบ target recipe ของทั้งสองออก
   - ลบตัวแปร `D1_DATABASE`, `D1_CSV_FILES`, และ `D1_IMPORT_SQL`
   - **คง** target อื่นทั้งหมด (`test*`, `lint*`, `dev-*`, `backend-log-*`, `web-*`, `csv-*`) ไว้เหมือนเดิม
7. **`README.md`**
   - ลบบรรทัด `- [Shopee feed import to D1](docs/D1_SHOPEE_IMPORT.md)`

### B. Delete (via `git rm`)

- `worker/test/lookup.test.mjs`
- `backend/internal/adapter/product/shopee.go`
- `backend/internal/adapter/product/shopee_test.go`
- `backend/internal/adapter/product/extractor.go`
- `backend/internal/adapter/product/extractor_test.go`
- `backend/cmd/poc/main.go`
- `scripts/d1/schema.sql`
- `scripts/d1/schema_minimal.sql`
- `scripts/import_shopee_csv_to_d1.py`
- `scripts/test_import_shopee_csv_to_d1.py`
- `scripts/export_minimal_sql.py`
- `docs/D1_SHOPEE_IMPORT.md`

### C. Create

- `docs/handoffs/reports/TASK-012-report.md` (status `READY_FOR_TEST` หรือ `BLOCKED` พร้อมผล command จริง)

---

## 3. Out-of-Scope / Do NOT Touch

- **ห้าม** เปลี่ยนชื่อ `name = "affiliate-video-shopee-lookup"` ใน `worker/wrangler.toml`
- **ห้าม** แก้ไข `web/`, `extension/`, `app/`, `scripts/peek_csv.py`, `scripts/search_item.py`, `docs/archive/`, หรือ `docs/handoffs/TASK-001`–`TASK-011`
- **ห้าม** รัน `wrangler deploy` หรือ `DROP TABLE` บน remote Cloudflare D1 (ให้ User เป็นผู้รันเองหลัง QA ผ่าน)
- **ห้าม** เพิ่ม dependency ใหม่

---

## 4. Pitfalls to Avoid

1. **Compile break ใน Go:** ถ้าลบ `backend/internal/adapter/product/shopee.go` โดยไม่ลบ `backend/cmd/poc/main.go` จะทำให้ `go test ./...` และ `go vet ./...` compile ไม่ผ่าน เพราะ `cmd/poc/main.go` import `adapter/product` อยู่
2. **Worker test fail:** การลบ fallback `env.DB` ใน `worker/src/state.js` จะทำให้ test `'wallet falls back to env.DB when STATE_DB is absent'` ใน `worker/test/state.test.mjs` fail หากไม่ลบออกพร้อมกัน
3. **Live Worker URL break:** การเปลี่ยน `name` ใน `worker/wrangler.toml` จะเปลี่ยน hostname ของ `workers.dev` และทำให้ `STATE_API_URL` / `PROVIDER_CONFIG_URL` ใน `.env` ใช้ไม่ได้
4. **`scripts/__pycache__`:** หากมี `scripts/__pycache__` จากการรัน Python เก่า ให้ตรวจ `git status` ให้สะอาด (ไม่ track เข้า git) และลบ cache file ใน local ได้ตามเหมาะสม

---

## 5. Acceptance Criteria

- [ ] ไม่มี route `/lookup`, `handleLookup`, `parseId`, `LOOKUP_TOKEN`, หรือ `DB` binding เหลือใน `worker/`
- [ ] `worker/wrangler.toml` ยังคง `name = "affiliate-video-shopee-lookup"` และ `binding = "STATE_DB"` เดิมครบ
- [ ] `worker/src/state.js` ใช้ `env.STATE_DB` โดยตรง (ไม่มี fallback ไป `env.DB`)
- [ ] `worker/test/lookup.test.mjs` ถูกลบ และ `node --test worker/test/*.test.mjs` ผ่าน `15/15`
- [ ] `backend/internal/adapter/product/` และ `backend/cmd/poc/main.go` ถูกลบครบ และ `backend` compile/test/vet ผ่าน
- [ ] `scripts/d1/schema.sql`, `scripts/d1/schema_minimal.sql`, `scripts/import_shopee_csv_to_d1.py`, `scripts/test_import_shopee_csv_to_d1.py`, `scripts/export_minimal_sql.py`, และ `docs/D1_SHOPEE_IMPORT.md` ถูกลบครบ
- [ ] `scripts/d1/app_schema.sql` ยังคง table/index เดิมครบทุกตัว (ลบเฉพาะ comment บรรทัดที่ 2)
- [ ] `Makefile` ไม่มี `d1-sql`, `d1-import`, `D1_DATABASE`, `D1_CSV_FILES`, `D1_IMPORT_SQL` แต่ target อื่นครบ
- [ ] `README.md` ไม่มี link ไป `docs/D1_SHOPEE_IMPORT.md`
- [ ] ผล dead-reference grep check ได้ `0` match ใน `backend`, `worker`, `web`, `scripts`, `docs` (ยกเว้น `docs/archive` และ `docs/handoffs`), `Makefile`, และ `README.md` (ส่วน `AGENTS.md` เหลือเฉพาะข้อความระบุว่าเลิกใช้ `shopee_products` ใน §3.1 บรรทัด 40)

---

## 6. Mandatory Verification Commands

รันคำสั่งต่อไปนี้และแนบผลลัพธ์จริงลงใน `docs/handoffs/reports/TASK-012-report.md`:

```bash
# 1. Backend
cd backend && CGO_ENABLED=0 go test -count=1 ./... && go vet ./...

# 2. Worker (expect 15/15 pass)
node --test worker/test/*.test.mjs

# 3. Web regression check
cd web && npm test && npm run typecheck && npm run build

# 4. Dead-reference check (must return 0 matches outside docs/archive, docs/handoffs, and the deprecation note in AGENTS.md:40)
grep -rn "shopee_products\|LOOKUP_TOKEN\|adapter/product\|D1_SHOPEE_IMPORT\|d1-import\|d1-sql\|/lookup" backend worker web scripts docs Makefile README.md AGENTS.md | grep -v "docs/archive" | grep -v "docs/handoffs" | grep -v "^AGENTS\.md:"
```

---

## 7. Post-QA Manual Steps (สำหรับ User เท่านั้น — Copilot ไม่ต้องรัน)

หลัง QA อนุมัติ `TASK-012` เป็น `DONE`:

1. Deploy Worker เพื่อลบ route `/lookup` และ `DB` binding ออกจาก Cloudflare Worker จริง:
   ```bash
   cd worker && npx wrangler deploy
   ```
2. (Optional) ลบ table `shopee_products` ออกจาก remote D1 เพื่อคืนพื้นที่:
   ```bash
   npx -y wrangler@latest d1 execute affiliate-video --remote --command "DROP TABLE IF EXISTS shopee_products;"
   ```
