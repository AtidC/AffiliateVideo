# Log Format Report — เปลี่ยน `msg` เป็นภาษามนุษย์ + แทน `event` ด้วย `source` (package/function)

- **Status:** `READY_FOR_TEST` (พร้อมให้ test — รอ Antigravity SA/QA รีวิวโค้ดและตรวจรับตาม `docs/04-qa-test-plan.md`)
- **Date:** 2026-12-26
- **Origin:** คำขอตรงจาก Product Owner (นอกลำดับ TASK-XXX) — อ้างอิง log จริงจาก `/tmp/affiliate-video-backend.log`

---

## 1. สิ่งที่เปลี่ยน (ตามโจทย์)

1. **`msg` สั้น เป็นภาษามนุษย์** — บอกว่า "ทำอะไร" เท่านั้น เลิกฝัง method/URL ซ้ำใน msg (มี field `method`/`url` แยกอยู่แล้ว)
   - เดิม: `"I/O worker_state: POST https://…/state/project"`
   - ใหม่: `"Save project to state store"`
2. **ลบ field `event`** (`"io.call"` / `"http.request"`) แล้วแทนด้วย **`source`** — ระบุตำแหน่งโค้ดที่ emit log จริง ในรูป `package.(*Type).Function`:
   - HTTP summary: `"server.(*Server).handleCreateProject"`, `"server.(*Server).handleGetWallet"`, …
   - Outbound I/O: `"statestore.(*D1Ledger).do"`, `"statestore.FetchProviderConfig"`, `"llm.(*OpenAICompatClient).GenerateCreativePlan"`, `"llm.(*OpenAICompatClient).CheckPromptQA"`, `"video.(*HiggsfieldGenerator).Submit|Poll|CreateUploadURL"`
   - Path ที่ไม่ลงทะเบียน → fallback `"server.requestLoggingMiddleware"`
3. **ลำดับ key ใน JSONL** (`ordered_json_handler`): `time, level, requestID, source, msg` แล้วตามด้วย field อื่นแบบ alphabetical เหมือนเดิม
4. **timestamp เพิ่ม millisecond 3 หลัก** (คำขอติดตาม): `replaceLogTime` ใน `backend/cmd/api/main.go` ใช้ layout `2006-01-02T15:04:05.000` → `2026-12-26T10:52:07.123` (เวลา local, ms ตายตัว 3 หลัก) — อัปเดต `TestNewLoggerUsesTimestampFormat` และ `docs/LOGGING.md` ให้ตรง

## 2. ไฟล์ที่แก้ไข

| ไฟล์ | สรุป |
|---|---|
| `backend/internal/platform/logger/logger.go` | `IOEvent` เพิ่ม `Source`, `Msg`; `LogIO` ลบ `"event"` attr, ใช้ `ev.Msg` (fallback `"Outbound service call"`), แนบ `source`; ลบ `fmt` import |
| `backend/internal/platform/logger/logger_test.go` | assert `source`/`msg` ใหม่ + assert ไม่มี `event` กลับมา; event ตัวอย่างส่ง `Source`/`Msg` ครบ |
| `backend/internal/server/request_logging.go` | ลบ `"event", "http.request"`; เพิ่ม `routeSource()` (ตาราง 25 routes → handler), `routeLogInfo` struct + `routeLogInfoFor()`; แนบ `source` ทุกบรรทัด |
| `backend/internal/server/request_logging_test.go` | อัปเดต assertion (`event == nil`, `source` fallback), เพิ่ม `TestRequestLoggingSourcePerRoute` (24 routes) และเช็ค `source` ของทุก route ใน `TestRequestLoggingDescribesRoutes` |
| `backend/internal/adapter/statestore/d1_ledger.go` | เพิ่ม `ioMsg(method, path)` แปลง path → ข้อความภาษามนุษย์ (wallet reserve/capture/release, project, plan, run, …); call site ทั้ง 3 ส่ง `Source`/`Msg` |
| `backend/internal/adapter/statestore/provider_config.go` | call site ทั้ง 3 ส่ง `Source: "statestore.FetchProviderConfig"`, `Msg: "Read provider config from worker"` (คง redaction เดิม) |
| `backend/internal/adapter/llm/openai_compat.go` | `doChat` รับ `source, msg` จาก caller; `GenerateCreativePlan` / `CheckPromptQA` ส่งต่างกัน |
| `backend/internal/adapter/video/higgsfield.go` | `doCall` รับ `source, msg`; `Submit` / `Poll` ส่งต่างกัน |
| `backend/internal/adapter/video/higgsfield_upload.go` | `CreateUploadURL` ส่ง `Source`/`Msg` |
| `backend/cmd/api/main.go` | `replaceLogTime` เปลี่ยน layout เป็น `2006-01-02T15:04:05.000` (ms 3 หลัก) |
| `backend/cmd/api/main_test.go` | `TestNewLoggerUsesTimestampFormat` assert format `YYYY-MM-DDTHH:MM:SS.mmm` |
| `backend/cmd/api/ordered_json_handler.go` | เพิ่ม `"source"` ในลำดับ key ต้นบรรทัด |
| `docs/LOGGING.md` | อัปเดต spec: ลบ `event`, เพิ่ม `source`, ตัวอย่าง log line ใหม่, flow diagram ใหม่ |

## 3. คำสั่งที่รันและผลจริง

```text
$ go build ./...                                  → ผ่าน
$ go vet ./...                                    → ผ่าน
$ CGO_ENABLED=0 go test ./...                     → ok ทุก package
  (cmd/api, adapter/llm, adapter/statestore, adapter/video, domain,
   platform/logger, pricing, server, usecase/* — รวม 14 packages)
$ gofmt -l บนไฟล์ที่แก้ทั้งหมด                    → สะอาด
```

**Live smoke test** (รัน backend จริงบนพอร์ต 8090 แล้วยิง request):

```json
{"time":"2026-12-26T10:28:30","level":"INFO","requestID":"123e4567-…","source":"server.(*Server).handleCreateProject","msg":"Create project","input":{…},"method":"POST","output":{…},"path":"/v1/projects","status":201,"user_id":"demo-user"}
{"time":"2026-12-26T10:28:30","level":"INFO","requestID":"d456b568-…","source":"server.(*Server).handleGetWallet","msg":"Read wallet balance","method":"GET","output":{…},"path":"/v1/wallet","status":200,"user_id":"demo-user"}
```

(ทดสอบแล้วล้าง process/ไฟล์ชั่วคราวเรียบร้อย — ไม่แตะ instance ของผู้ใช้บนพอร์ต 8080)

## 4. ข้อจำกัด / ความเสี่ยง / ติดตามผล

1. **`io.call` ฝั่ง live ยังไม่ได้เห็นจริงใน smoke test** — instance ทดสอบไม่มี D1/worker env จึง fallback ไป in-memory store (ไม่มี outbound call) ครอบด้วย unit test ที่ assert `source`/`msg`/redaction/truncation ครบแล้ว ควรยืนยันอีกครั้งตอน QA ด้วย `make dev-backend` จริง
2. **ใคร grep ด้วย `"event":"io.call"` / `"event":"http.request"` เดิม ต้องเปลี่ยนมาใช้ `source`** — `docs/LOGGING.md` อัปเดตแล้ว
3. **gofmt drift ทั้ง repo เป็นของเดิม** (alignment ตาม gofmt คนละเวอร์ชัน) — ไม่แตะเพราะนอก scope ไฟล์ที่แก้ใน task นี้ gofmt สะอาดทั้งหมด
4. `source` เป็น static string ต่อ call site (ไม่ใช้ runtime reflection) — ถ้าย้าย/เปลี่ยนชื่อ function ต้องแก้ string ด้วย (มี test ครอบ route table แล้ว)
