# TASK-LLM-LOGGING-TIMEOUT — Compact Structured Logging, `httptrace` Diagnostics & Root-Cause Plan for `blur_face` LLM Timeout

- **Status:** `DONE` (**Phase 1 verified by Product Owner: Compact Structured Logging + `httptrace` Diagnostics + opt-in `LOG_DUMP_DIR`**)
- **Core Non-Negotiable Principle:** **ห้ามเพิ่ม `DefaultTotalTimeout` (`180s`), `DefaultIdleTimeout` (`45s`), `LLM_TIMEOUT_SECONDS`, หรือ `LLM_IDLE_TIMEOUT_SECONDS`** เพื่อกลบอาการ — งานนี้แก้ blind spot ของ logging/observability เพื่อจับ root cause จริงของ pre-header 45s stall โดยคง timeout เดิมทุกค่า
- **Target Apps (Phase 1):** `backend/`, `docs/LOGGING.md`
- **Forbidden:** `web/`, `web-v2/`, `worker/`, `app/`, `extension/` และห้ามเพิ่ม timeout หรือแก้ behavior การเรียก LLM/image upload ใน Phase 1
- **Related Docs & Files:**
  - [LOGGING.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/LOGGING.md)
  - [logger.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/platform/logger/logger.go)
  - [logger_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/platform/logger/logger_test.go)
  - [openai_compat.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/openai_compat.go)
  - [openai_compat_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/llm/openai_compat_test.go)
  - [request_logging.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/server/request_logging.go)
  - [request_logging_test.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/server/request_logging_test.go)
  - [d1_ledger.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/statestore/d1_ledger.go)
  - [provider_config.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/statestore/provider_config.go)
  - [higgsfield.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/video/higgsfield.go)
  - [omise.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/internal/adapter/payment/omise.go)
  - [main.go](file:///Users/atidc/Works/App/AffiliateVideo/backend/cmd/api/main.go)

---

## 1. Forensic Evidence & A/B Probe Findings

### 1.1 Log Bloat & Truncation Bug (จาก `/tmp/affiliate-video-backend.log`)
- ขนาด **1,161,167 bytes (~1.16 MB)** จาก **278 lines**:
  1. `statestore.(*D1Ledger).do`: 120 lines — **381.2 KB** (`390,394` bytes)
  2. `server.(*Server).handleGetPrompt`: 14 lines — **343.0 KB** (`351,231` bytes)
  3. `server.(*Server).handleListVideos`: 19 lines — **93.9 KB** (`96,167` bytes)
  4. `server.(*Server).handleGeneratePrompt`: 4 lines — **74.8 KB** (`76,577` bytes)
  5. `llm.(*OpenAICompatClient).GenerateVideoPromptPlan`: 4 lines — **51.9 KB** (`53,161` bytes)
- `logger.go` (`maxIOBodyBytes = 8 << 10`) ตัด LLM `input` ที่ `8192` bytes กลาง `system` prompt ทำให้ `json.Valid(truncated)` เป็น `false` → หลุดเป็น unparseable string และทำ `user`, `image_urls`, `model`, `stream`, `reasoning_effort`, `body_bytes` หายหมด
- แม้แต่ `output` (`llmStreamSummary`) บน call ที่สำเร็จก็ถูกตัดที่ 8 KB และ slice ด้วย byte (`body[:8192]`) ทำให้ตัดกลาง multi-byte UTF-8 rune ภาษาไทย (พบจริงที่ `L49`: `out_str_bytes: 8196` หลัง JSON escaping แทน byte ท้ายที่เสียด้วย U+FFFD)

### 1.2 CloudFront Image Inspection (4 LLM calls วันที่ `2026-12-31`)
ทั้ง 4 calls ใช้ `productImageEdits: ["blur_face"]`, model `deepseek-ai/deepseek-v4.1-flash-1214`, endpoint `https://api-cdn.deploy.com/api/v1/chat/completions`:

| Line | Time | Request ID | Product JPEG (CloudFront) | Size & SHA-256 | Character PNG | Preset | Result |
|---|---|---|---|---|---|---|---|
| L49 | `10:14:13` | `56e76270` | `27520571-...jpeg` | `479,491 B` (`4351866c...`) | `1e7ad13e...png` (3.4 MB) | `allure-dance` | **`200 OK`** (`ttft: 2.9s`, `26.5s`) |
| L105 | `15:54:04` | `53495775` | `f1940ecc-...jpeg` | **`479,491 B` (`4351866c...` — byte-for-byte identical)** | `1e7ad13e...png` (3.4 MB) | `relatable-comedy` | **`ERROR` 45.002s** (`status: null`) |
| L122 | `15:57:01` | `175e29fe` | `f159d5af-...jpeg` | **`479,491 B` (`4351866c...` — byte-for-byte identical)** | `1e7ad13e...png` (3.4 MB) | `tryon-fit` | **`200 OK`** (`ttft: 2.2s`, `27.0s`) |
| L239 | `16:52:51` | `8e85c3b3` | `22249cb9-...jpeg` | **`110,919 B` (`9a3375ad...` — 4.3× smaller)** | `d237a558...png` (1.5 MB, ใหม่) | `allure-dance` | **`ERROR` 45.000s** (`status: null`) |

### 1.3 Live A/B Diagnostic Probe Results (Read-only, `max-time = 45s`, `stream: true`, `sys_bytes = 10,828`)
ทดสอบยิงตรงด้วย `curl -K -` (หยุดอ่านหลังได้ headers + 3 non-empty SSE `data:` chunks) เทียบ 5 Arms รวม **13 trials**:

| Arm | Endpoint | `@Image1` | `blur_face` prompt text | Trials | HTTP | `ttft_ms` (range) | Sample `x-request-id` |
|---|---|---|---|---:|---|---|---|
| `A_shopee_ctrl` | `api-cdn.deploy.com` | `cf.shopee.co.th/...webp` | No | 2 | **2/2 `200`** | `1439–1865 ms` | `7538d4d0-...` |
| `B_cf_5349_noblu` | `api-cdn.deploy.com` | `cloudfront/f1940ecc...jpeg` | No | 3 | **3/3 `200`** | `1521–2787 ms` | `a252d4aa-...` |
| `C_cf_8e85_exact` | `api-cdn.deploy.com` | `cloudfront/22249cb9...jpeg` + `d237a558...png` | Yes | 3 | **3/3 `200`** | `1648–2723 ms` | `176cc536-...` |
| `D_b64_8e85` | `api-cdn.deploy.com` | `data:image/jpeg;base64,...` (`147,915` chars) | Yes | 2 | **2/2 `200`** | `2333–2631 ms` | `97908446-...` |
| `E_direct_8e85` | `api.deploy.com` | `cloudfront/22249cb9...jpeg` + `d237a558...png` | Yes | 3 | **3/3 `200`** | `1743–3018 ms` | `63d8b8f0-...` |

*(หมายเหตุ: `dns_ms`/`connect_ms`/`tls_ms`/`ttfb_ms` จาก `curl -w` เป็น `null` ในรอบ probe นี้เพราะปิด stdout หลังได้รับ 3 SSE chunks เร็วเกินไป; `ttft_ms` และ `total_ms` วัดจาก wall-clock `time.monotonic()` และ `content_type: text/event-stream` ยืนยัน headers มาถึงก่อน 3s ทุก trial)*

**ข้อสรุป Root-Cause จากหลักฐานทั้งหมด:**
1. **พิสูจน์ตัดทิ้งได้แล้ว:** `blur_face` JPEG encoding, ขนาด image (`479 KB` / `110 KB`), character PNG (`d237a558`), product title (`ชุดนอนรัดรูปเซ็กซี่...`), และข้อความ `blur_face` ใน prompt **ไม่ได้ทำให้ Deploy.com hang/reject แบบ deterministic** (`13/13` ได้ `200 OK`, `ttft_ms: 1.4–3.0s`).
2. **สิ่งที่ยังแยกไม่ได้จนกว่าจะมี Go `httptrace` บน backend จริง:**
   - **H1 (Cold CloudFront fetch):** ใน A/B probe ข้างต้น รูปทั้ง 4 URL **warm อยู่ใน CloudFront cache แล้ว** (`x-cache: Hit from cloudfront`) แต่ตอน fail จริงใน production รูป `blur_face` เป็น **UUID ใหม่ที่เพิ่ง PUT ลง S3 `eu-north-1` แค่ 2–4 วินาทีก่อนหน้า**
   - **H2 (Intermittent upstream / `api-cdn.deploy.com` pre-header stall):** model หรือ CDN proxy อาจ stall เป็นระยะ (2/4 fail ในวันที่ 31 มี `blur_face` ทั้งหมดเพราะ auto face-hide เปิดเป็น default จึงอาจเป็น correlation หลอก หรือเกิดเป็น burst)
   - **H3 (Go `http.DefaultTransport` stale keep-alive / HTTP/2 reuse):** `curl` ทุก trial เปิด connection ใหม่ แต่ backend Go reuse connection ใน pool (เช่น `53495775` เกิดหลัง `56e76270` 5 ชม. 39 นาที)

---

## 2. Phase 1 Implementation Spec — Compact Structured Logging & `httptrace`

### 2.1 `backend/internal/platform/logger/logger.go` + `dump.go` (+ tests)
- **เลิกใช้** `maxIOBodyBytes = 8 << 10` และเลิก emit raw `input`/`output` body ลง main JSONL log
- ขยาย `IOEvent` ให้เป็น compact structured diagnostics:
  - คง `Source`, `Msg`, `Target`, `Method`, `URL`, `Status`, `ElapsedMs`, `RedactOutput`, `Err`, `Level`
  - เพิ่ม `ReqBytes int`, `RespBytes int` (omit เมื่อ 0 หรือ emit เสมอตามที่ชัดเจน — แนะนำ emit เมื่อ `> 0`)
  - เพิ่ม `Phase string` (เช่น `"dns"`, `"connect"`, `"tls"`, `"write_req"`, `"await_headers"`, `"stream_read"`, `"json_read"`, `"done"`)
  - เพิ่ม `ErrorKind string` (เช่น `"idle_timeout"`, `"total_timeout"`, `"parent_canceled"`, `"dial_error"`, `"tls_error"`, `"http_error"`, `"stream_error"`, `"decode_error"`)
  - เพิ่ม `Meta map[string]any` (compact structured object เฉพาะ adapter)
  - เพิ่ม `ErrorSnippet string` (optional; ผ่าน `TruncateUTF8(s, 512)` เท่านั้น — ห้ามตัดกลาง multi-byte UTF-8 rune)
  - เพิ่ม helper `TruncateUTF8(s string, maxBytes int) string` ที่ walk ถอยหลังจนถึง UTF-8 rune boundary (`utf8.RuneStart`) และ export ให้ adapter ใช้ร่วมกันได้
  - คง `Input []byte` / `Output []byte` บน `IOEvent` **เฉพาะ** เพื่อส่งต่อให้ opt-in dump writer (`dump.go`) เมื่อ `LOG_DUMP_DIR` ถูกตั้งค่า (ห้าม serialize ลง main JSONL line เด็ดขาด!)
- สร้าง `backend/internal/platform/logger/dump.go`:
  - Configure ผ่าน `SetDumpDir(dir string)` (default `""` = ปิดการใช้งาน)
  - เมื่อเปิดใช้งาน:
    - สร้าง dir ด้วย mode `0o700`
    - Sanitize `requestID` และ `target` ด้วย strict allowlist (`[a-zA-Z0-9_-]`) กัน path traversal
    - ชื่อ file: `<YYYYMMDDTHHMMSS.mmm>-<sanitizedRequestID>-<sanitizedTarget>-req.bin` / `-resp.bin` (write mode `0o600`)
    - **Security Redaction:** ห้ามเขียน `Authorization`, `X-State-Token`, API key และ **ห้าม dump** call ที่ตั้ง `RedactOutput: true` (เช่น `/provider-config` และ Omise) เด็ดขาด
    - ไม่ fail business request หากเขียน dump file ไม่สำเร็จ — แนบ field `dump_error` สั้น ๆ แทน `dump_path`
- Unit tests (`logger_test.go`, `dump_test.go`):
  - ยืนยันว่า main JSONL line **ไม่มี** raw `input`/`output` แม้ส่ง payload 20 KB ที่มีภาษาไทย
  - ยืนยัน `TruncateUTF8` ไม่ผลิต invalid UTF-8 (`utf8.ValidString == true`)
  - ยืนยัน `dump.go`: default ไม่สร้าง file; เมื่อเปิด `LOG_DUMP_DIR` สร้าง file mode `0o600`, block path traversal, และไม่เขียน dump เมื่อ `RedactOutput: true`

### 2.2 `backend/internal/adapter/llm/openai_compat.go` (+ `openai_compat_test.go`)
- **ห้ามเปลี่ยน** `DefaultTotalTimeout` (`180s`), `DefaultIdleTimeout` (`45s`), หรือเพิ่ม retry behavior ใน Phase 1
- เพิ่ม thread-safe `httpTraceTracker` (ใช้ `atomic` หรือ `sync.Mutex`) ผูกกับ `httptrace.WithClientTrace(reqCtx, ...)` ต่อ 1 call:
  - เก็บ: `dns_ms`, `connect_ms`, `tls_ms`, `reused_conn`, `wrote_req_ms`, `ttfb_ms`, `phase`
  - Phase transition ชัดเจน: `"dns"` (`DNSStart`) -> `"connect"` (`ConnectStart`) -> `"tls"` (`TLSHandshakeStart`) -> `"write_req"` (`GotConn`) -> `"await_headers"` (`WroteRequest`) -> `"stream_read"` / `"json_read"` (หลัง `Do()` คืน headers) -> `"done"`
  - เก็บ `parent_ctx_err` (`ctx.Err()` ณ จุด error, ถ้าไม่ nil), `idle_fired` (`bool`), `total_timeout_fired` (`bool`)
- Map `error_kind` อย่างเป็นระบบ:
  - `idleFired` -> `"idle_timeout"`
  - `errors.Is(totalCtx.Err(), context.DeadlineExceeded)` -> `"total_timeout"`
  - `ctx.Err() != nil` -> `"parent_canceled"`
  - `net.OpError` ตอน dial/DNS -> `"dial_error"`
  - TLS error -> `"tls_error"`
  - HTTP `!= 200` -> `"http_error"`
  - SSE stream / scanner error -> `"stream_error"`
  - JSON decode error -> `"decode_error"`
- สร้าง `llmRequestMeta` (ส่งผ่าน `IOEvent.Meta`) โดยไม่ dump prompt text:
  - `model`, `stream`, `json_mode`, `reasoning_effort`, `max_thinking_tokens`, `max_completion_tokens`, `temperature`
  - `system_bytes`, `user_text_bytes`, `image_count`, `image_hosts` (unique hosts เรียงตามลำดับที่พบ เช่น `["d3snorpfx4xhv8.cloudfront.net"]`)
  - เมื่อ HTTP headers มาถึง: `cf_ray`, `x_request_id` (อ่านจาก `cf-ray`, `x-request-id`, `x-amzn-requestid` เมื่อไม่ว่าง)
  - เมื่อ consume SSE stream (`consumeStream`): `ttft_ms`, `chunks`, `reasoning_chars`, `content_chars`, `finish_reason` และแนบ `content_tail` (UTF-8-safe max 200 runes) **เฉพาะตอน error หรือ `finish_reason != "stop"`**
  - ส่ง `ReqBytes: len(body)` และ `RespBytes` (bytes จริงที่อ่านได้จาก SSE/JSON)
  - ส่ง `Input: body` / `Output: raw` เฉพาะเพื่อให้ `logger.LogIO` ส่งต่อเข้า `LOG_DUMP_DIR` (เมื่อปิดอยู่จะไม่ถูกเขียนลง JSONL log)
- Unit tests (`openai_compat_test.go`):
  - Mock server ค้างไม่ส่ง response headers -> verify log line เป็น valid JSON, `phase == "await_headers"`, `error_kind == "idle_timeout"`, `idle_fired == true`, มี `dns_ms`/`connect_ms`/`wrote_req_ms`, `req_bytes > 0`, `meta.model`, `meta.image_count`, `meta.image_hosts`, และ **ไม่มี** raw system prompt ใน log
  - Mock server ตอบ `200 OK` + SSE stream -> verify `meta.ttft_ms`, `meta.chunks`, `meta.finish_reason == "stop"`, `meta.cf_ray` / `meta.x_request_id` (เมื่อส่ง header), `phase == "done"`, และ UTF-8 valid แม้ content ภาษาไทยยาว > 20 KB
  - Mock server ค้างกลาง SSE stream -> verify `phase == "stream_read"`, `error_kind == "idle_timeout"`, `content_tail` ถูกต้องเป็น UTF-8
  - Parent context canceled -> verify `error_kind == "parent_canceled"` และ `parent_ctx_err == "context canceled"`

### 2.3 Align Existing `LogIO` Callers (Compact Only)
- `backend/internal/adapter/statestore/d1_ledger.go`:
  - แนบ `ReqBytes: len(reqBytes)`, `RespBytes: len(raw)`, `Phase` (`"await_headers"` / `"json_read"` / `"done"`), `ErrorKind` เมื่อ fail, และ `ErrorSnippet: logger.TruncateUTF8(errorText, 512)` เฉพาะตอน `status >= 400` (ลบการ dump raw `Input`/`Output` ลง main JSONL)
- `backend/internal/adapter/statestore/provider_config.go`:
  - คง `RedactOutput: true` และห้ามเขียน dump ลง `LOG_DUMP_DIR`; ส่ง `RespBytes: len(raw)` / `ErrorKind` เมื่อ fail
- `backend/internal/adapter/video/higgsfield.go`:
  - ส่ง `ReqBytes`, `RespBytes`, `Phase`, `ErrorKind`, และ `Meta` compact (`request_id`, `job_status` เมื่อ parse ได้)
- `backend/internal/adapter/payment/omise.go`:
  - คง `RedactOutput: true` และห้ามเขียน dump ลง `LOG_DUMP_DIR`; ส่ง `ReqBytes`, `RespBytes`, `ErrorKind`

### 2.4 `backend/internal/server/request_logging.go` (+ `request_logging_test.go`)
- คงกติกาเดิมจาก [LOGGING.md](file:///Users/atidc/Works/App/AffiliateVideo/docs/LOGGING.md):
  - 1 line summary ต่อ request, skip CORS `OPTIONS` เมื่อ `status < 400`
  - **ไม่ emit `elapsed_ms`** บน HTTP wrapper line
  - คง `error` root cause จาก `logger.RecordedError(ctx)`
- เปลี่ยนจากการ dump raw `input`/`output` สูงสุด 64 KB บนทุก route เป็น:
  - Always emit `req_bytes`, `resp_bytes` (เมื่อ `> 0`)
  - Extract compact `meta` object เฉพาะ route ที่มีข้อมูลช่วย debug (เช่น `projectId`, `revision`, `presetId`, `archetype`, `durationSeconds`, `productImageEdits`, `product_image_count`, `has_character_image`, `video_count`, `error_code`) แทน dump plan JSON ทั้งก้อน
  - หาก `LOG_DUMP_DIR` เปิดใช้งาน และ path ไม่ใช่ endpoint ที่มี secret/token (เช่น skip `/v1/webhooks/`, `/v1/payments/`) สามารถเขียน dump ลง `LOG_DUMP_DIR` ได้โดยผ่าน helper เดียวกับ `logger`
- อัปเดต `request_logging_test.go` ให้ตรวจ schema ใหม่ (`req_bytes`, `resp_bytes`, `meta`, ไม่มี raw prompt/plan JSON 64 KB, คง `elapsed_ms` absent และ `error` present)

### 2.5 `backend/cmd/api/main.go`
- อ่าน env `LOG_DUMP_DIR` -> เรียก `logger.SetDumpDir(dumpDir)` (ไม่ fail startup ถ้าว่าง)
- Log ใน startup config line เฉพาะ boolean `log_dump_enabled: dumpDir != ""` (ไม่ log secret หรือ full local path ถ้าไม่จำเป็น)

### 2.6 `docs/LOGGING.md` Update (ทำพร้อม Phase 1)
- อัปเดตหัวข้อ Backend JSONL log ให้ตรงกับ schema ใหม่: compact metadata + `req_bytes`, `resp_bytes`, `phase`, `error_kind`, `meta` (`dns_ms`, `connect_ms`, `tls_ms`, `reused_conn`, `wrote_req_ms`, `ttfb_ms`, `ttft_ms`, `parent_ctx_err`, `idle_fired`, `total_timeout_fired`, `cf_ray`, `x_request_id`, ฯลฯ)
- เพิ่มหัวข้อ **Optional raw payload dumps (`LOG_DUMP_DIR`)** พร้อมวิธีใช้งาน dev, mode `0o600`, และกฎ security redaction
- อัปเดตตัวอย่าง JSONL lines ของ `worker_state` และ `llm` (ทั้ง `200 OK` และ pre-header `idle_timeout`)

---

## 3. Phase 2 — Targeted Root-Cause Investigation & Fix (รอผล `httptrace` จาก Phase 1)

*(แยกออกจาก Phase 1 เพื่อไม่แก้ behavior แบบเดา — และยังคงหลักการไม่เพิ่ม `max_timeout`)*

1. **ทดสอบ H1 (Cold CloudFront fetch ทันทีหลัง `blur_face` upload):**
   - เมื่อ Phase 1 deploy/รัน dev แล้ว ให้ user กดสร้าง project ที่ใช้ `blur_face` รูปใหม่ (เกิด fresh UUID บน `d3snorpfx4xhv8.cloudfront.net`)
   - หากเกิด 45s timeout อีกครั้ง ให้เปิด JSONL log ด้วย `requestID` จะเห็นทันทีว่าค้างที่ `phase: "await_headers"` หรือ `dns`/`connect`/`tls`/`write_req`, `reused_conn` เป็น `true`/`false`, และเทียบ `x_request_id`/`cf_ray`
2. **แนวทางแก้ตามผลจริงที่พิสูจน์ได้:**
   - **ถ้าพิสูจน์ว่า H1 (Deploy.com fetch fresh CloudFront URL ค้าง):** เปลี่ยนวิธีส่ง image เข้า LLM vision call เป็น `data:image/jpeg;base64,...` หรือ verify/prefetch เฉพาะตอนเรียก LLM (โดยไม่กระทบ Higgsfield R2V `image_urls`)
   - **ถ้าพิสูจน์ว่า H2 (`api-cdn.deploy.com` stall แต่ `api.deploy.com` ไม่ stall):** เปลี่ยน `LLM_BASE_URL` ใน `worker/wrangler.toml` เป็น `https://api.deploy.com/api/v1`
   - **ถ้าพิสูจน์ว่า H3 (Go `http.DefaultTransport` stale connection / HTTP/2 hang):** ตั้งค่า dedicated `http.Transport` พร้อม explicit idle/keepalive/health checks (โดยไม่เพิ่ม `IdleTimeout`)

---

## 4. Allowed Files / Scope (Phase 1)

- `backend/internal/platform/logger/logger.go`
- `backend/internal/platform/logger/logger_test.go`
- `backend/internal/platform/logger/dump.go` (new)
- `backend/internal/platform/logger/dump_test.go` (new)
- `backend/internal/adapter/llm/openai_compat.go`
- `backend/internal/adapter/llm/openai_compat_test.go`
- `backend/internal/adapter/statestore/d1_ledger.go`
- `backend/internal/adapter/statestore/provider_config.go`
- `backend/internal/adapter/video/higgsfield.go`
- `backend/internal/adapter/payment/omise.go`
- `backend/internal/server/request_logging.go`
- `backend/internal/server/request_logging_test.go`
- `backend/cmd/api/main.go`
- `docs/LOGGING.md`

---

## 5. Acceptance Criteria & Mandatory Verification

1. ทุก JSONL line ใน backend log เป็น valid JSON เสมอ (ไม่มี raw `input`/`output` ถูกตัดกลาง JSON หรือกลาง UTF-8 rune)
2. LLM timeout ก่อน headers แสดง `phase: "await_headers"`, `error_kind: "idle_timeout"`, `idle_fired: true`, `dns_ms`, `connect_ms`, `tls_ms`, `reused_conn`, `wrote_req_ms`, `parent_ctx_err`, `req_bytes`, `meta.model`, `meta.stream`, `meta.image_count`, `meta.image_hosts`
3. LLM `200 OK` SSE response แสดง `phase: "done"`, `ttfb_ms`, `meta.ttft_ms`, `meta.chunks`, `meta.reasoning_chars`, `meta.content_chars`, `meta.finish_reason`, `cf_ray`/`x_request_id` (เมื่อ upstream ส่งมา)
4. `DefaultTotalTimeout` (`180s`) และ `DefaultIdleTimeout` (`45s`) **ไม่ถูกเพิ่มค่า**
5. `LOG_DUMP_DIR` default ปิด; เมื่อเปิดสร้าง file mode `0o600`, กัน path traversal, และไม่ dump secrets หรือ `RedactOutput: true`
6. Log size สำหรับ flow สร้าง project + generate prompt + get prompt ลดลง >80% เทียบ baseline `1.16 MB / 278 lines`
7. รันคำสั่งตรวจสอบจริงครบทุกคำสั่งและแนบรายงานที่ `docs/handoffs/reports/TASK-LLM-LOGGING-TIMEOUT-report.md`:
   ```bash
   cd backend && CGO_ENABLED=0 go test ./...
   cd backend && go vet ./...
   ```
