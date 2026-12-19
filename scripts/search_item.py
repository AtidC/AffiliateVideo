#!/usr/bin/env python3
"""Search a product-feed CSV for an exact itemid.

Usage:
  python3 search_item.py FILE ITEMID
  python3 search_item.py FILE ITEMID --shopid SHOPID
  python3 search_item.py FILE ITEMID --cols title,sale_price,stock
  python3 search_item.py FILE ITEMID --max-results 0
"""
import argparse
import csv
import sys

csv.field_size_limit(sys.maxsize)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("file", help="product-feed CSV file")
    ap.add_argument("itemid", help="exact itemid to search")
    ap.add_argument("--shopid", help="optional exact shopid filter")
    ap.add_argument("--cols", help="comma-separated columns to display")
    ap.add_argument(
        "--max-results",
        type=int,
        default=10,
        help="maximum matching rows to display (0 = all)",
    )
    args = ap.parse_args()

    if args.max_results < 0:
        ap.error("--max-results must be 0 or greater")

    with open(args.file, newline="", encoding="utf-8-sig") as f:
        reader = csv.DictReader(f)
        if reader.fieldnames is None:
            ap.error("CSV has no header")

        required = {"itemid"}
        if args.shopid is not None:
            required.add("shopid")
        missing = required - set(reader.fieldnames)
        if missing:
            ap.error(f"CSV is missing column(s): {', '.join(sorted(missing))}")

        selected = None
        if args.cols:
            selected = [name.strip() for name in args.cols.split(",")]
            missing_cols = set(selected) - set(reader.fieldnames)
            if missing_cols:
                ap.error(
                    f"CSV is missing column(s): {', '.join(sorted(missing_cols))}"
                )

        matches = 0
        for row_number, row in enumerate(reader, 1):
            if row.get("itemid") != args.itemid:
                continue
            if args.shopid is not None and row.get("shopid") != args.shopid:
                continue

            matches += 1
            print(f"--- match {matches}, CSV row {row_number} ---")
            names = selected if selected is not None else reader.fieldnames
            for name in names:
                value = row.get(name, "")
                clean_value = value.replace(chr(10), r"\n")
                print(f"{name}: {clean_value}")

            if args.max_results and matches >= args.max_results:
                break

    if matches == 0:
        print("NOT FOUND", file=sys.stderr)
        return 1

    print(f"\nFound {matches} matching row(s)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
