#!/usr/bin/env python3
"""Export a minimal Shopee product feed SQL file.

Schema: shopee_products(itemid, title, cdn_images_hash)
- title is cleaned: emoji and promo spam words removed, whitespace collapsed.
- cdn_images_hash holds space-separated image file hashes (CDN prefix stripped).
- shopid is dropped: itemid alone is the lookup key (Worker falls back to
  itemid-only lookup).

Usage:
  python3 export_minimal_sql.py CSV --output OUT.sql
  python3 export_minimal_sql.py CSV --limit 100000
"""
import argparse
import csv
import re
import sys

csv.field_size_limit(sys.maxsize)

IMAGE_FIELDS = (
    "image_link",
    "additional_image_link",
    "image_link_3",
    "image_link_4",
    "image_link_5",
    "image_link_6",
    "image_link_7",
    "image_link_8",
    "image_link_9",
    "image_link_10",
)

CDN_PREFIX = "https://cf.shopee.co.th/file/"

EMOJI_PATTERN = re.compile(
    "["
    "\U0001F300-\U0001F9FF\U0001FA00-\U0001FAFF"
    "\U00002600-\U000027BF\U0001F000-\U0001F02F"
    "\U00002190-\U000021FF\U00002B00-\U00002BFF"
    "\U0000FE00-\U0000FE0F\U0001F1E6-\U0001F1FF"
    "]+",
    flags=re.UNICODE,
)

SPAM_WORDS = (
    "สินค้าขายดี", "ขายดี", "มาแรง", "พร้อมส่ง", "ส่งไว", "ส่งเร็ว",
    "ถูกที่สุด", "ราคาถูก", "โปรโมชั่น", "ฟรีส่ง", "ส่งฟรี", "ของแท้",
    "ลดกระหน่ำ", "พร้อมส่งจากไทย", "สินค้ามาใหม่",
)


def clean_title(t):
    t = EMOJI_PATTERN.sub("", t)
    for w in SPAM_WORDS:
        t = t.replace(w, "")
    t = re.sub(r"\s+", " ", t)
    t = re.sub(r"^[\s\[\]\(\)\|!\-–—·•,]+|[\s\[\]\(\)\|!\-–—·•,]+$", "", t)
    return t.strip()


def sql_str(value):
    return "'" + value.replace("'", "''") + "'"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("csv_file")
    ap.add_argument("--output", default="data/shopee/d1_import_minimal.sql")
    ap.add_argument("--limit", type=int, default=0, help="max rows (0 = all)")
    args = ap.parse_args()

    with open(args.csv_file, newline="", encoding="utf-8-sig") as f:
        reader = csv.reader(f)
        header = next(reader)
        idx = {name: i for i, name in enumerate(header)}

        def cell(row, name):
            i = idx.get(name)
            if i is None or i >= len(row):
                return None
            v = row[i].strip()
            return v or None

        written = 0
        with open(args.output, "w", encoding="utf-8") as out:
            out.write("-- Minimal Shopee feed: itemid, cleaned title, image hashes\n")
            out.write("DELETE FROM shopee_products;\n")
            batch = []
            for row in reader:
                if args.limit and written >= args.limit:
                    break
                itemid = cell(row, "itemid")
                title = cell(row, "title")
                if not itemid or not title:
                    continue
                title = clean_title(title)
                if not title:
                    continue
                hashes = []
                for field in IMAGE_FIELDS:
                    u = cell(row, field)
                    if not u:
                        continue
                    if u.startswith(CDN_PREFIX):
                        u = u[len(CDN_PREFIX):]
                    if u and u not in hashes:
                        hashes.append(u)
                batch.append(
                    f"INSERT OR REPLACE INTO shopee_products (itemid, title, cdn_images_hash) "
                    f"VALUES ({sql_str(itemid)}, {sql_str(title)}, {sql_str(' '.join(hashes))});"
                )
                written += 1
                if len(batch) >= 1000:
                    out.write("BEGIN TRANSACTION;\n")
                    out.write("\n".join(batch) + "\n")
                    out.write("COMMIT;\n")
                    batch = []
            if batch:
                out.write("BEGIN TRANSACTION;\n")
                out.write("\n".join(batch) + "\n")
                out.write("COMMIT;\n")

    print(f"rows written: {written:,}")


if __name__ == "__main__":
    main()
