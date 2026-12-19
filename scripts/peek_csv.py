#!/usr/bin/env python3
"""Read a huge CSV N rows at a time (handles multiline quoted fields).

Usage:
  python3 peek_csv.py FILE                 # rows 1-10
  python3 peek_csv.py FILE --start 100     # rows 101-110
  python3 peek_csv.py FILE --count 20      # 20 rows at a time
  python3 peek_csv.py FILE --cols title,itemid,sale_price
  python3 peek_csv.py FILE --count 0       # count total rows only
"""
import argparse
import csv
import sys

csv.field_size_limit(sys.maxsize)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("file")
    ap.add_argument("--start", type=int, default=0, help="row offset to start from (0-based)")
    ap.add_argument("--count", type=int, default=10, help="rows to show (0 = count only)")
    ap.add_argument("--cols", help="comma-separated columns to show (default: all)")
    args = ap.parse_args()

    with open(args.file, newline="", encoding="utf-8-sig") as f:
        reader = csv.reader(f)
        header = next(reader)
        total = 0
        shown = 0
        wanted = None
        if args.cols:
            names = [c.strip() for c in args.cols.split(",")]
            wanted = [header.index(n) for n in names if n in header]

        for row in reader:
            total += 1
            if total <= args.start:
                continue
            if shown >= args.count:
                continue
            shown += 1
            cells = row if wanted is None else [row[i] for i in wanted if i < len(row)]
            preview = [c[:80].replace("\n", "\\n") for c in cells]
            print(f"--- row {total} ---")
            for name, val in zip(header if wanted is None else [header[i] for i in wanted], preview):
                print(f"  {name}: {val}")

    print(f"\nTotal data rows: {total:,}")


if __name__ == "__main__":
    main()
