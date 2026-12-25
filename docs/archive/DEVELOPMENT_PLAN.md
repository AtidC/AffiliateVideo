# AffiliateVideo — Development Plan

Version 1.0 · Based on SPECIFICATION.md v1.3 · Working project name: AffiliateVideo

## 1. เป้าหมายของแผน

ส่งมอบ MVP ที่ผู้ใช้สามารถ:

1. วางลิงก์สินค้าจาก `shopee.co.th` (รวม `s.shopee.co.th`)
2. ได้ **Creative Preview** ที่ AI วิเคราะห์วิธีขายและวิธีทำวิดีโอให้ (idea/plan ไม่มี generated images)
3. แก้ไขแต่ละ component ได้โดยไม่กระทบส่วนอื่น
4. กด **“ยืนยันและเริ่ม Generate”** ครั้งเดียว
5. ระบบ reserve เงินจาก Wallet, สร้างวิดีโอด้วย R2V, reconcile ค่าใช้จ่ายจริง และคืนเงินส่วนต่าง
6. ได้วิดีโอพร้อม receipt

`prototype/index.html` ใช้เป็นแนวทาง UX/UI เท่านั้น ไม่ใช่ฐานโค้ด production

## 2. หลักการพัฒนา

- **Vertical slice ก่อน**: ทำเส้นทางหลักให้ครบ end-to-end ด้วย provider จริง 1 ราย และ 1 scene ก่อนขยาย
- **Backend authority**: wallet, payment, provider cost, generation state อยู่ฝั่ง server ทั้งหมด
- **Provider adapter**: ทุก provider อยู่หลัง interface เดียว เปลี่ยนเจ้าได้โดยไม่แก้ business logic
- **No image generation in v1**: ห้ามเรียก image-generation API ทุกกรณี
- **No T2V fallback**: ใช้ R2V เท่านั้น
- **Test financial invariants ก่อนเปิดใช้เงินจริง**
- **Prototype เป็น mock**: ห้าม copy ตัวเลข/ราคา/ข้อมูลจำลองเข้า production

## 3. ลำดับงานและ timeline (indicative)

สมมติทีม 2–3 คน (Web + Go + QA/part-time) ระยะเวลา MVP ประมาณ 10–14 สัปดาห์

| Phase | ระยะเวลา | เป้าหมาย |
|---|---|---|
| P0 — Spikes & decisions | 1 สัปดาห์ | พิสูจน์ provider, extraction, pricing |
| P1 — Foundation | 1–2 สัปดาห์ | repo, CI, auth, app shell, backend skeleton |
| P2 — Creative flow | 2–3 สัปดาห์ | Product Input → Creative Preview → edit/version |
| P3 — Character & consent | 1 สัปดาห์ | upload, consent, Character Library |
| P4 — R2V generation | 2–3 สัปดาห์ | scene jobs, progress, retry, result |
| P5 — Wallet & payment | 2 สัปดาห์ | ledger, top-up, reserve/capture/release |
| P6 — Cost engine & hardening | 1–2 สัปดาห์ | pricing config, reconciliation, monitoring |
| P7 — Launch readiness | 1 สัปดาห์ | E2E, security, performance, store release |

## 4. Phase รายละเอียด

### P0 — Spikes & decisions (1 สัปดาห์)

**เป้าหมาย:** ลดความเสี่ยงที่ใหญ่ที่สุดก่อนเขียนโค้ด production

**งาน:**
- **Provider decision — เสร็จแล้ว (2026-12-17): ใช้ Higgsfield อย่างเดียว**
  - v1 connect แค่ Higgsfield — ไม่ integrate HappyWan / Kling AI
  - ยังไม่มี API key: adapter เขียนตาม documented API + ทดสอบด้วย mock HTTP server, คืน `ErrNotConfigured` เมื่อไม่มี `HF_API_KEY_ID`/`HF_API_KEY_SECRET`
  - endpoint R2V ที่ตรวจจาก docs: `POST /wan/v2.7/reference-to-video`, `POST /alibaba/wan-3.0/reference-to-video`, `POST /bytedance/seedance-2.5/reference-to-video`, `POST /kling-video/omni/image-reference`, `POST /kling-video/o3/image-reference`
  - lifecycle: submit → `request_id`/`status_url`/`cancel_url`; poll `status_url` หรือ webhook; `Idempotency-Key`; statuses `queued`/`in_progress`/`completed`/`failed`/`nsfw`/`canceled`
  - billing: pay-as-you-go; `failed`/`nsfw` ไม่คิดเงิน; output เก็บ 7 วัน; estimate `POST /estimate/{model}` → `{"usd": "..."}`
  - provider capability: `alibaba/happy-wan/reference-to-video` (2–45 s, 480p/720p/1080p, 9:16, native audio); App v1 ส่ง 480p/720p และ 9:16 เท่านั้น
  - **ค้าง:** live spike ด้วย key จริงเมื่อได้ key (วัด actual cost, latency, reference fidelity, character consistency, audio quality)
- **Shopee extraction spike — เสร็จแล้ว (2026-12-17):**
  - ✅ Short link `s.shopee.co.th` resolve ได้ (extract `httpUrl` จาก inline script)
  - ✅ PDP endpoint `/api/v4/pdp/get_pc` ให้ข้อมูลครบ: title, price, rating, images, variants
  - ❌ Go HTTP client โดน block (TLS fingerprint, HTTP 403)
  - ❌ Anti-bot error 90309999 ตอบถาวรหลังเรียกหลายครั้ง แม้รอหลายนาที
  - **ข้อสรุป:** scraping ตรงไม่ reliable — ใช้ Product Feed → D1 เป็นหลัก
    โดย D1 มีเฉพาะ itemid ที่อยู่ใน CSV snapshot เท่านั้น
  - **ข้อจำกัดสิทธิ:** โครงการไม่มีสิทธิใช้ Shopee OpenPlatform/Affiliate API
    จึงไม่ใช้ API นี้เป็น fallback หรือ dependency
  - โค้ด spike: `backend/internal/adapter/product/shopee.go`, `backend/cmd/poc`
- **Shopee client-side extraction spike — เสร็จแล้ว (2026-12-19): ดึงตรงจาก client ได้ ไม่ต้อง login**
  - ทดสอบบนเครื่องจริง (RMX5106, Android 17) ผ่าน Flutter app โดยตรง
  - ✅ Anonymous GET หน้า PDP ด้วย mobile UA + `Accept`/`Accept-Language` มาตรฐาน → HTTP 200 พร้อมข้อมูลครบ
  - ✅ Short link → parse `{httpUrl:"..."}` → ได้ shopid/itemid → ต่อ canonical URL `/product/{shopid}/{itemid}` (URL จาก short link เป็น JS-only interstitial ที่ curl ตรงไม่ได้ข้อมูล)
  - ✅ Parse จาก HTML: `og:title`, `og:image`, `og:description` + image hashes จาก `srcSet` (ตัด resize variants ให้เหลือ base hash)
  - ✅ รูปโหลดจาก CDN ตรงได้ (`down-th.img.susercontent.com/file/<hash>@resize_w238_nl.webp`)
  - ⚠️ ข้อจำกัด: ราคาไม่มาใน SSR (Shopee โหลดราคาผ่าน API ฝั่ง client ภายหลัง); ห้ามใส่ header ปลอมอย่าง `X-API-SOURCE` (ทำให้โดน anti-bot)
  - **ข้อสรุป:** ทดแทน D1 lookup ได้สำหรับ title + images (reference inputs ตาม spec §5) — D1 feed ยังใช้เป็น fallback/เสริมข้อมูลราคา แต่มีเฉพาะ itemid จาก CSV ที่ import เท่านั้น
  - โค้ด: `app/lib/features/product_input/data/shopee_client_extractor.dart` + tests `app/test/unit/shopee_client_extractor_test.dart`
  - สิ่งที่ลองแล้วไม่ทำงาน: WebView ในแอป (ไม่แชร์ session กับ Chrome, โดนหน้า login), Chrome DevTools Protocol ผ่าน adb (ได้ผลแต่ต้อง debug mode), ดัก traffic ผ่าน proxy (Shopee ใช้ cert pinning)
- **Thaimart extraction spike — เสร็จแล้ว (2026-12-17): ตัดออกจาก v1**
  - `app.thaimart.com/p/{code}` เป็นหน้า app-launcher (ไม่มีข้อมูลสินค้า) — desktop UA ได้ 302 ไป `thaimart.com/p/{code}`
  - `thaimart.com/p/{code}` ตอบ 307 ไปหน้า `/products/{slug}` (Next.js) ซึ่งมีข้อมูลสินค้าฝังใน RSC flight payload (`self.__next_f.push`): title, description, images, variants, price, stock, shop
  - ดึงได้ทางเทคนิค แต่ผูกกับ internal payload ของ Next.js (fragile) และไม่จำเป็นต่อ vertical slice แรก
  - **ข้อสรุป:** เอา Thaimart ออกจาก scope v1 — กลับมาทำภายหลังพร้อม adapter แยกถ้าต้องการ
- **Shopee Product Feed import spike:** หาและดาวน์โหลด `Product Feed All Global Category` CSV, ทดลอง import เข้า D1 ตาม spec §10; ยืนยันว่า D1 ครอบคลุมเฉพาะ itemid ที่อยู่ใน CSV snapshot ไม่ใช่ทุก itemid ของ Shopee
- **Pricing decision — เสร็จแล้ว (2026-12-17): ไม่แปลง FX**
  - v1 ไม่ดึง/ไม่ใช้ exchange rate — ตั้งราคา THB ต่อวินาทีตรง ๆ ใน versioned pricing config (รวม buffer/markup แล้ว)
  - ยังต้องยืนยันราคา Higgsfield ปัจจุบันจาก estimate endpoint เมื่อมี key
- **Decision record:** เลือก provider แรก, กำหนด scene duration ที่รองรับ, กำหนด fallback เมื่อ provider ล่ม

**Deliverables:**
- Spike report พร้อมตัวเลขจริง
- Provider adapter interface ที่ผ่านการทดสอบกับ provider จริง 1 ราย
- Extraction feasibility report

**Exit criteria:**
- มี provider ที่เรียก R2V สำเร็จด้วย product image + Character photo
- Shopee: Product Feed → D1 import ทำงานได้ (scraping ตรงถูกตัดสินแล้วว่าไม่ reliable)
- Thaimart: มีข้อสรุปชัดเจนแล้ว (ตัดออกจาก v1 — ดูด้านบน)
- ราคาถูกบันทึกเป็น versioned config (THB ต่อวินาที, ไม่มี FX)

---

### P1 — Foundation (1–2 สัปดาห์)

**เป้าหมาย:** โครงสร้างโปรเจกต์ที่ build/test/deploy ได้

**งาน:**
- สร้าง monorepo structure: `web/` (React/TS primary), `backend/` (Go), `contracts/` (JSON schemas), `infra/`; `app/` (Flutter) เป็น Android port ภายหลัง
- ตั้ง CI: format, lint, unit test, build
- Firebase project: Auth, Firestore, Cloud Storage, Cloud Functions/Run
- Go backend skeleton: health check, auth middleware, error format, request ID, structured logging
- Web app shell: theme, navigation (Create, Projects, Wallet, Characters), routing และ responsive layout
- Design system: สี, typography ไทย, spacing, ปุ่ม, card, bottom sheet, loading/empty/error states
- Mock data layer สำหรับ UI development

**Deliverables:**
- Web build/test ได้บน desktop/mobile browser
- Backend deploy ได้ (Go API นอก Cloudflare + Worker data layer บน Cloudflare)
- CI ผ่านทั้ง Web และ Go

**Exit criteria:**
- `npm test`, `npm run build`, `go test ./...` ผ่าน
- แอปเปิดหน้า Product Input ได้
- Backend health endpoint ตอบ 200

---

### P2 — Creative flow (2–3 สัปดาห์)

**เป้าหมาย:** Product Input → Creative Preview → edit/version ทำงานครบด้วยข้อมูลจริง

**งาน backend:**
- `ProductExtractor` adapter สำหรับ Shopee TH
  - SSRF protection: HTTPS only, domain allowlist, block private IP, จำกัดขนาด/เวลา
  - แยก `facts` / `unknowns` / `confidence` / `source` / `extractedAt`
  - Prompt-injection defense: เนื้อหาหน้าเว็บเป็น untrusted data
- `CreativeLLM` adapter — OpenAI-compatible client (`openai_compat.go`) ชี้ไปที่ Deploy.com (`https://api.deploy.com/api/v1`, models `deepseek-ai/deepseek-v4.1-flash-1214` / `zai-org/glm-5.3-flash`); ยังไม่มี key → adapter ทดสอบด้วย mock HTTP server, คืน `ErrNotConfigured` เมื่อไม่มี `LLM_API_KEY` — **เสร็จแล้ว (2026-12-18, เดิมเป็น DeepSeek ตรง)**
- Versioned JSON Schema สำหรับ creative plan (`schemaVersion: "1.4"`) — **เสร็จแล้ว:** `contracts/creative-plan.schema.json` + `domain.CreativePlan.Validate()`
- `POST /v1/projects`, `POST /v1/projects/{id}/creative-preview` — **creative-preview เสร็จแล้ว (in-memory service + DeepSeek adapter)**
- Shopee D1 lookup Worker — **เสร็จแล้ว:** `worker/` (Cloudflare Worker + `wrangler.toml`), `shopee.go` เปลี่ยนเป็นเรียก Worker lookup แทน scrape
- Provider secrets บน Cloudflare — **เสร็จแล้ว (2026-12-23):** เก็บ `LLM_API_KEY` / `HF_API_KEY_ID` / `HF_API_KEY_SECRET` เป็น Wrangler secrets (ไม่ใช้ GCP Secret Manager) — Worker endpoint `GET /provider-config` (auth ด้วย `X-State-Token`) คืนค่าให้ Go API ดึงตอน startup (`statestore.FetchProviderConfig`); env vars ยัง override ได้สำหรับ dev บนเครื่อง
- Higgsfield presigned upload — **เสร็จแล้ว (2026-12-23):** `POST /v1/uploads/image` → backend ขอ upload URL จาก Higgsfield (`POST /files/generate-upload-url`) → client อัปโหลดไฟล์ตรงเข้า provider storage (server ไม่เก็บรูป) → ใช้ `publicUrl` เป็น `image_urls` ตอน call model; adapter: `video.Uploader` interface + `HiggsfieldGenerator.CreateUploadURL`
- Component versioning: `creative_components` เก็บ version, status, content — **เสร็จแล้ว (in-memory)**
- `PATCH /v1/projects/{id}/creative-components/{componentId}` — แก้เฉพาะ component ที่ระบุ — **เสร็จแล้ว** (expectedVersion → 409 ถ้า stale)
- Dependency diff: ถ้า component อื่นต้องเปลี่ยน ให้เสนอ diff แยกและรอผู้ใช้ยืนยัน — ยังไม่ทำ
- Undo/restore และ immutable approved revision — **undo ฝั่ง Web + approve ฝั่ง backend เสร็จแล้ว**

**งาน Web:**
- หน้า Product Input: URL field + paste, brief, fixed 9:16 indicator, character selector
- Auto-extract เมื่อวาง/พิมพ์ URL ถูกต้อง — **เสร็จแล้ว (2026-12-19):**
  - `setUrl` ตรวจ URL → debounce 600ms → เรียก `ShopeeClientExtractor` อัตโนมัติ (มี sequence guard กัน race เมื่อผู้ใช้แก้ URL ระหว่าง extract)
  - แสดง spinner "กำลังดึงข้อมูลสินค้า..." ระหว่างโหลด
  - การ์ด preview แสดง inline: title + description + grid รูปสินค้าทั้งหมด (4 คอลัมน์)
  - ผู้ใช้แตะรูปเพื่อเลือกเป็น R2V reference input (ไม่ auto-select; ว่างเริ่มต้น)
  - แตะรูปเปิด gallery เต็มจอ: pinch zoom 0.5x–5x, double-tap zoom 2.5x, ปัดเปลี่ยนรูป (ตอน zoom อยู่ การลาก pan รูปแทนการเปลี่ยนหน้า), ปุ่ม ✓ เลือก/ยกเลิก
  - Keyboard ปิดอัตโนมัติเมื่อ URL ถูกต้อง (unfocus เมื่อเริ่ม extract)
  - `productImages` (รูปที่เลือก) ส่งไปกับ `POST /creative-preview` → LLM ใช้ดูสินค้าจริง (cap 3 รูปฝั่ง backend)
- Validation: domain ที่รองรับ, URL format, loading/error states
- หน้า Creative Preview: concept, audience, character, visual direction, hook/script, storyboard, audio, rationale, planned reference inputs
- Per-component edit bottom sheet + before/after diff + undo/restore
- Cost Estimate card (mock ก่อน P6) + sticky CTA “ยืนยันและเริ่ม Generate”
- Projects list + resume

**Deliverables:**
- ผู้ใช้ paste ลิงก์จริงแล้วได้ Creative Preview จาก LLM จริง
- แก้ component หนึ่งแล้ว component อื่นไม่เปลี่ยน

**Exit criteria:**
- Extraction ทำงานกับ URL ตัวอย่างทั้ง 2 domain หรือแสดง error ที่ชัดเจน
- Creative plan ผ่าน schema validation
- Component isolation test ผ่าน
- ไม่มีการเรียก image-generation API

---

### P3 — Character & face consent (1 สัปดาห์)

**เป้าหมาย:** อัปโหลดใบหน้าและเก็บเป็น Character asset ได้อย่างปลอดภัย

**งาน backend:**
- Signed upload URL / upload endpoint
- Validate file type, size, ownership
- `character_assets` collection: source photos, owner, status, version
- `face_consents`: consent text version, timestamp, provider-sharing acknowledgement
- `GET/POST/DELETE /v1/characters`
- ลบ source photo และ derived asset ได้

**งาน Web:**
- Upload UI: local preview, image requirements, explicit face consent checkbox
- คำอธิบาย processing, provider sharing, retention, deletion ก่อน upload
- Character Library: list, preview, rename, reuse, delete
- เลือก reuse saved Character ใน Product Input

**Exit criteria:**
- ไม่มี consent → upload/process ไม่ได้
- เก็บเฉพาะ Character assets ไม่มี Scene/Style/Props library
- ลบ asset แล้วไม่เหลือไฟล์ต้นฉบับ

---

### P4 — R2V generation (2–3 สัปดาห์)

**เป้าหมาย:** สร้างวิดีโอจริงจาก Creative Preview ที่ยืนยันแล้ว

**งาน backend:**
- `VideoGenerator` interface + Higgsfield adapter (provider เดียวใน v1)
- `POST /v1/projects/{id}/confirm-and-generate` — validate estimate, reserve (P5), create run
- Scene job state machine: queued → submitted → processing → succeeded/failed/cancelled/reconciliation_required
- Persist provider job IDs, polling/callback state
- Idempotency keys สำหรับ run creation, provider submission, callbacks
- Retry เฉพาะ failed scene; reuse successful outputs
- Ambiguous timeout → reconcile provider status ก่อน resubmit
- Final assembly: รวม scene outputs เป็นวิดีโอเดียว (ถ้า provider ไม่ได้ทำต่อเนื่อง)
- `GET /v1/generation-runs/{id}`, `POST /v1/generation-runs/{id}/scenes/{sceneId}/retry` — **เสร็จแล้ว (in-memory generation service + HTTP endpoints + Web Generation Progress ต่อ API จริง)**
- เก็บ output ใน Cloud Storage; metadata ใน Firestore

**งาน Web:**
- Generation Progress: overall status, per-scene cards, retry failed scene
- แสดงค่าใช้จ่ายเพิ่มก่อน retry
- Restore progress หลัง app restart
- Video Result: player, download/share, scene outputs, receipt
- Error states: provider failure, timeout, invalid output

**Exit criteria:**
- R2V request ใช้ reference inputs ที่มี; ไม่มี T2V fallback; ไม่มี image-generation call
- Retry scene เดียวไม่ regenerate scene ที่สำเร็จ
- Duplicate submission/callback ไม่สร้างงานซ้ำ
- วิดีโอเล่นได้บน browser target

---

### P5 — Wallet & payment (2 สัปดาห์)

**เป้าหมาย:** ระบบเงินที่ตรวจสอบได้และปลอดภัย

**งาน backend:**
- `wallets`, `wallet_transactions` (append-only ledger), `payment_intents`
- Integer satang ทั้งหมด; ไม่มี floating point
- Top-up: ขั้นต่ำ ฿100, custom amount, quick amounts ฿100/200/500/1,000
- Payment gateway adapter (PromptPay QR + card ผ่าน Opn/Omise หรือเทียบเท่า)
- Webhook signature verification + idempotency
- Reserve → capture → release → refund ใน Firestore transaction
- Pending payment ไม่สามารถใช้จ่ายได้
- `GET /v1/wallet`, `GET /v1/wallet/transactions`, `POST /v1/wallet/topups` — **เสร็จแล้ว (in-memory ledger + HTTP endpoints + Web Wallet screen ต่อ API จริง)**
- Receipts: estimate, actual, ledger references, pricing version

**งาน Web:**
- Wallet overview: available, reserved, recent transactions
- Top-up flow: amount, payment method, pending/success/failed states
- Transaction history + detail/receipt
- Insufficient balance → top-up แล้วกลับมา project เดิม

**Exit criteria:**
- Concurrent reservation ไม่ overspend
- Duplicate webhook ไม่ double-credit
- Client แก้ balance/ledger ไม่ได้
- Ledger reconcile กับ cached balance ได้

---

### P6 — Cost engine & hardening (1–2 สัปดาห์)

**เป้าหมาย:** ราคาแม่นยำ ตรวจสอบได้ และระบบทนทาน

**งาน:**
- Versioned pricing config: provider/model, resolution, output seconds, audio, retries, effective dates — ราคา THB ต่อวินาทีตรง ๆ
- ไม่มี FX conversion ใน v1 (เลื่อนไป version หลัง)
- Estimate breakdown ต่อ scene + total + timestamp
- Actual-cost reconciliation จาก provider usage
- Estimate expiry → refresh และให้ผู้ใช้ยืนยันใหม่
- Rate limits, abuse prevention, duplicate submission protection
- Monitoring: provider latency, error rate, retry rate, cost variance, stuck reservations
- Scheduled reconciliation สำหรับ pending jobs/reservations
- Backups, data deletion workflows
- Runbooks: provider outage, payment issue, stuck job, reconciliation_required

**Exit criteria:**
- Estimate ตรงกับ pricing config version
- Actual charge ใช้ verified usage
- เปลี่ยนราคาได้โดยไม่ต้อง release app
- Stuck job/reservation ถูก reconcile อัตโนมัติ

---

### P7 — Launch readiness (1 สัปดาห์)

**งาน:**
- E2E tests: paste link → preview → edit → confirm → generate → result → receipt
- Load test: concurrent generation + wallet reservation
- Security review: auth, ownership, SSRF, prompt injection, upload validation, secret handling
- Performance: app startup, preview latency, progress update latency
- Accessibility: Thai font, contrast, touch targets, screen reader
- Store assets: screenshots, privacy labels, app description
- Beta release กับผู้ใช้กลุ่มเล็ก
- เก็บ feedback เรื่องคุณภาพ creative และความเร็ว

**Exit criteria:**
- E2E ผ่านบน device จริง
- ไม่มี blocker/P0 bug
- พร้อม soft launch

## 5. Critical path และ dependencies

```text
P0 Provider spike ─┬─> P4 R2V generation ─┐
                   │                       ├─> P7 Launch
P0 Extraction ─────┴─> P2 Creative flow ───┤
                                           │
P1 Foundation ──> P2 ──> P3 Character ─────┤
                       └─> P5 Wallet ──────┘
P5 Wallet ──> P6 Cost engine ──────────────┘
```

- **P0 ต้องเสร็จก่อน P4** เพราะต้องรู้ว่า provider ไหนรองรับ duration/reference/audio แค่ไหน
- **P2 ทำขนานกับ P5 ได้** เพราะ Creative flow ยังไม่ต้องใช้เงินจริง (ใช้ mock estimate)
- **P4 ต้องมี P5 reserve/capture พร้อม** ก่อนเปิดใช้จริง ระหว่างพัฒนาสามารถใช้ mock wallet ได้
- **P6 ต้องตามหลัง P4/P5** เพราะต้องมี actual usage และ ledger จริงให้ reconcile

## 6. Test strategy

| ระดับ | ขอบเขต |
|---|---|
| Unit (Go) | pricing, satang conversion, ledger invariants, schema validation, extraction parsing |
| Unit (Web) | pure logic, state, form validation, error states |
| Integration (Go) | Firestore transactions, webhook idempotency, provider adapter mock, reserve/capture/release |
| Contract | JSON schema ของ creative plan, provider request/response mapping |
| E2E | paste link → preview → edit → confirm → generate → result → receipt |
| Manual/QA | desktop/mobile browser matrix, Thai text, accessibility, payment sandbox |

**ต้องมีก่อน launch:**
- Concurrency test: 2 requests แย่งเงินก้อนเดียวกัน
- Duplicate webhook test
- Provider timeout/reconciliation test
- Component isolation test
- Extraction failure test
- Face consent enforcement test

## 7. ความเสี่ยงและแนวทางลด

| ความเสี่ยง | ผลกระทบ | แนวทาง |
|---|---|---|
| Shopee block scraping (ยืนยันแล้ว) | ต้องใช้ Product Feed → D1 | **อัปเดต (2026-12-19):** client-side anonymous GET หน้า PDP ทำงานได้จริงบนเครื่อง (mobile UA + header มาตรฐาน) — ใช้เป็นหลักสำหรับ title + images; D1 feed เป็น fallback/เสริมราคา แต่ D1 มีเฉพาะ itemid จาก CSV snapshot ไม่ใช่ทุก itemid; โครงการไม่มีสิทธิใช้ Shopee OpenPlatform/Affiliate API จึงไม่ใช้ API เป็น fallback |
| Shopee เปลี่ยน HTML/anti-bot ในอนาคต | extraction พัง | extractor แยกเป็น adapter เดียว + tests; มี D1 feed เป็น fallback; จับ error แล้วแสดง failure state ชัดเจน |
| Thaimart extraction (ตัดออกจาก v1) | ลด scope เหลือ Shopee อย่างเดียว | P0 spike ยืนยันว่าดึงได้แต่ fragile; เอา Thaimart ออกจาก v1 ก่อน |
| Provider R2V ไม่รองรับ duration/reference ที่ต้องการ | ต้องเปลี่ยน provider | v1 ใช้ Higgsfield เดียว; ออกแบบ adapter ให้สลับได้ |
| ราคา provider เปลี่ยน | estimate คลาดเคลื่อน | versioned pricing (THB/วินาที) + live estimate + buffer; ไม่มี FX ใน v1 |
| ยังไม่มี API key (Higgsfield / DeepSeek) | เรียก provider จริงไม่ได้ | adapter พร้อม + mock test; คืน `ErrNotConfigured`; live spike เมื่อได้ key |
| Provider ล่ม/timeout | งานค้าง เงินถูก reserve ค้าง | reconciliation job + states + runbook |
| ค่าใช้จ่ายจริงสูงกว่าประมาณ | ผู้ใช้ไม่พอใจ | แสดง estimate ชัดเจน, แจ้งเมื่อ retry มีค่าใช้จ่าย, คืนส่วนต่าง |
| LLM สร้าง content ขายตรงเกินไป | ผิดเป้าหมายสินค้า | prompt + schema fields (tone, hook, CTA) + ตรวจใน Creative Preview |
| Face photo ถูกใช้ผิด | ความเสี่ยงส่วนตัว | explicit consent, ลบได้, ไม่ train model, จำกัดการเข้าถึง |
| Prototype ถูกนำไปใช้เป็น production | ข้อมูล/ราคาผิด | ระบุชัดในเอกสารและ code comments ว่าเป็น mock |

## 8. Definition of Done (MVP)

- [ ] Product Input รองรับ Shopee TH (`shopee.co.th`, `s.shopee.co.th`) พร้อม error state
- [ ] Creative Preview แสดง idea/plan ครบ ไม่มี generated images
- [ ] แก้ component ได้โดยไม่กระทบ component อื่น + version history
- [ ] ปุ่ม “ยืนยันและเริ่ม Generate” เป็น action เดียว
- [ ] R2V ใช้ reference inputs ที่มี; ไม่มี T2V fallback; ไม่มี image-generation call
- [ ] Scene retry แยกอิสระ; successful scenes ถูก reuse
- [ ] Wallet: integer satang, ขั้นต่ำ ฿100, reserve/capture/release/refund ถูกต้อง
- [ ] Cost estimate แสดงก่อน confirm; actual charge reconcile ได้
- [ ] Face consent บังคับก่อน upload; Character Library เก็บเฉพาะ Character
- [ ] ไม่มี analytics/retention/conversion measurement
- [ ] E2E ผ่านบน device จริง; CI ผ่าน; runbook พร้อม
