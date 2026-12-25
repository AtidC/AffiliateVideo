# Legacy Reference Archive

> **ไฟล์ทั้งหมดในโฟลเดอร์นี้เป็นเอกสารอ้างอิงประวัติเดิม (Legacy Reference) — ไม่ใช่ Single Source of Truth**

เอกสารเหล่านี้ถูกเก็บไว้เพื่อประวัติศาสตร์ของโปรเจกต์เท่านั้น หากเนื้อหาขัดแย้งกับเอกสารปัจจุบัน ให้ยึดตามลำดับความสำคัญต่อไปนี้เสมอ (ดูรายละเอียดใน `AGENTS.md` §2):

1. `AGENTS.md` — กติกาหลักและขอบเขตที่ห้ามละเมิด
2. `docs/handoffs/TASK-XXX.md` — ใบสั่งงานปัจจุบัน
3. `docs/03-architecture.md` — สถาปัตยกรรม, โครงสร้างโฟลเดอร์, API & State contracts
4. `docs/02-ux-ui-spec.md` — UX flow, Design System, Component & Screen specs
5. `docs/01-requirements.md` — Functional & Non-Functional Requirements
6. `docs/00-project-brief.md` — เป้าหมายธุรกิจ, Scope, Roadmap
7. `docs/04-qa-test-plan.md` — มาตรฐานการทดสอบ, Test matrix, Exit criteria
8. `contracts/` — `creative-plan.schema.json`, `provider/*.md`

## ไฟล์ในโฟลเดอร์นี้

| ไฟล์ | สถานะเดิม | หมายเหตุ |
|---|---|---|
| `SPECIFICATION.md` | `docs/SPECIFICATION.md` | Master spec ฉบับเก่า — ถูกแทนด้วย `docs/00`–`docs/04` |
| `UI_DESIGN.md` | `docs/UI_DESIGN.md` | UI spec ฉบับเก่า — ถูกแทนด้วย `docs/02-ux-ui-spec.md` |
| `DEVELOPMENT_GUIDE.md` | `docs/DEVELOPMENT_GUIDE.md` | คู่มือ dev ฉบับเก่า — ถูกแทนด้วย `AGENTS.md` |
| `DEVELOPMENT_PLAN.md` | `docs/DEVELOPMENT_PLAN.md` | แผน dev ฉบับเก่า — ถูกแทนด้วย `docs/00-project-brief.md` |
| `FOLDER_STRUCTURE.md` | `docs/FOLDER_STRUCTURE.md` | โครงสร้างโฟลเดอร์ฉบับเก่า — ถูกแทนด้วย `docs/03-architecture.md` §2 |
| `sample-input.json` | `input.json` (root) | ตัวอย่าง input ที่วางค้างบน root — ย้ายมาเก็บไว้ที่นี่ |
| `SYSTEM-PROMPT-v2-happywan-reference.txt` | `SYSTEM PROMPT v2 — ...txt` (root) | System Prompt v2 อ้างอิงสำหรับ Happy Wan — ย้ายมาเก็บไว้ที่นี่ |

`prototype/index.html` ยังคงอยู่ที่เดิมและเป็น illustrative example เท่านั้น — ไม่ใช่ production app
