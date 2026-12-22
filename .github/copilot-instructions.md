# Copilot instructions

กฎการทำงานสำหรับ AI agent ใน repo นี้ — อ่านก่อนทำงานทุกครั้ง

## ขั้นตอนเริ่มงาน (ทำทุกครั้ง)

1. อ่านเอกสารหลักก่อนแก้โค้ด:
   - `docs/SPECIFICATION.md` — ขอบเขตและกฎ non-negotiable
   - `docs/DEVELOPMENT_PLAN.md` — สถานะปัจจุบันและ spike ที่ทำแล้ว
   - `docs/DEVELOPMENT_GUIDE.md` — ลำดับ milestone
2. ตรวจ `git status` และ diff ล่าสุดเพื่อเข้าใจงานที่ค้างอยู่
3. ถ้างานเกี่ยวกับ Shopee/Web/extension ให้อ่าน `docs/SPECIFICATION.md` §10 และ §18 ด้วย

## กฎการสื่อสาร

- **อธิบายแนวทางและข้อจำกัดก่อนแก้โค้ดเสมอ** โดยเฉพาะเรื่องที่ "ทำได้จริงหรือไม่" — อย่าลงมือแก้แล้วค่อยมาบอกว่าทำไม่ได้
- อย่ารายงาน "เสร็จแล้ว" ก่อนผู้ใช้ test ผ่านจริง — ใช้คำว่า "พร้อมให้ test" แทน
- ตอบเป็นภาษาไทย กระชับ ตรงประเด็น
- ถ้าคำขอขัดกับเอกสารหรือข้อจำกัดทางเทคนิค ให้ชี้ให้เห็นทันที ไม่เดาไปเอง

## ข้อเท็จจริงของโปรเจกต์ (ห้ามขัด)

- **ลำดับความสำคัญปัจจุบัน: ทำ Web (`web/`) ให้เสร็จก่อน** — ห้ามแตะ Flutter (`app/`) จนกว่าผู้ใช้จะสั่งให้กลับไปทำ Flutter หรืองานนั้นจำเป็นต่อความถูกต้องของ flow เดียวกันที่ Web ใช้อยู่ (เช่น extension/contract ที่แชร์กัน) ถ้าจำเป็นต้องแตะ ให้แจ้งเหตุผลก่อนแก้
- Project รองรับ **ทั้ง Web และ Android** — Web ใช้ Chrome Extension เป็นสถาปัตยกรรมหลักฝั่ง extraction ห้ามเสนอถอน extension ออก
- โครงการ**ไม่มีสิทธิใช้ Shopee OpenPlatform/Affiliate API** — ห้ามใช้เป็น fallback หรือ dependency
- D1 feed มีเฉพาะ itemid จาก CSV snapshot ที่ import ไม่ใช่ทุก itemid ของ Shopee
- Server-side scraping Shopee โดน anti-bot block (POC ยืนยันแล้ว) — extraction ทำที่ client (Android: ตรง, Web: ผ่าน extension)
- ไม่ใช้ video preview ใน v1 — media ที่ดึงมาเป็น image เท่านั้น

## การทำงานกับโค้ด

- แก้แบบ surgical: เฉพาะส่วนที่เกี่ยวข้อง ไม่แตะงานอื่น
- หลังแก้ทุกครั้ง: `cd app && flutter analyze` และ build ตาม platform ที่เกี่ยวข้อง
- ไม่รัน `flutter test` เว้นแต่ผู้ใช้สั่ง — ผู้ใช้ test เอง
- ใช้ `make dev-web` สำหรับรัน Web (Brave), `make dev-backend` สำหรับ backend
