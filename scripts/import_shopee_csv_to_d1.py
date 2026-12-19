#!/usr/bin/env python3
"""Convert Shopee product-feed CSV files into a D1-compatible SQL import.

Only fields needed by AI Creative Preview are written to the SQL file.
"""
import argparse
import csv
import json
import os
import sys
import tempfile
from decimal import Decimal, InvalidOperation
from pathlib import Path

csv.field_size_limit(sys.maxsize)

DEFAULT_SCHEMA = Path(__file__).parent / "d1" / "schema.sql"
DEFAULT_OUTPUT = Path("data/shopee/d1_import.sql")
DEFAULT_DESCRIPTION_LIMIT = 500
DEFAULT_IMAGE_LIMIT = 5

REQUIRED_FIELDS = {
    "itemid",
    "shopid",
    "title",
    "description",
    "sale_price",
    "price",
    "discount_percentage",
    "item_rating",
    "global_brand",
    "global_category1",
    "model_names",
    "model_prices",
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
    "product_link",
}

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

INSERT_COLUMNS = (
    "shopid",
    "itemid",
    "payload_json",
)


class CsvValidationError(ValueError):
    pass


class NullWriter:
    def write(self, text):
        return len(text)


def text_value(row, field):
    value = row.get(field)
    return value if value not in (None, "") else None


def integer_value(row, field, source, row_number):
    value = text_value(row, field)
    if value is None:
        return None
    try:
        return int(value)
    except ValueError as exc:
        raise CsvValidationError(
            f"{source}: row {row_number}: invalid integer in {field}: {value!r}"
        ) from exc


def decimal_value(row, field, source, row_number):
    value = text_value(row, field)
    if value is None:
        return None
    try:
        number = Decimal(value)
    except InvalidOperation as exc:
        raise CsvValidationError(
            f"{source}: row {row_number}: invalid number in {field}: {value!r}"
        ) from exc
    if not number.is_finite():
        raise CsvValidationError(
            f"{source}: row {row_number}: non-finite number in {field}: {value!r}"
        )
    return str(number)


def decimal_json_value(row, field, source, row_number):
    value = decimal_value(row, field, source, row_number)
    if value is None:
        return None
    number = Decimal(value)
    if number == number.to_integral():
        return int(number)
    return float(number)


def sql_quote(value):
    if value is None:
        return "NULL"
    if not isinstance(value, str):
        raise TypeError("SQL string values must be text")
    if "\x00" in value:
        raise ValueError("SQL string values cannot contain NUL")
    return "'" + value.replace("'", "''") + "'"


def build_images(row, limit):
    images = []
    seen = set()
    for field in IMAGE_FIELDS:
        value = text_value(row, field)
        if value is None:
            continue
        for url in value.split("|"):
            url = url.strip()
            if url and url not in seen:
                seen.add(url)
                images.append(url)
    if limit and len(images) > limit:
        return images[:limit], True
    return images, False


def split_pipe(value):
    if value is None:
        return []
    return [part for part in value.split("|") if part]


def build_payload(
    row,
    source,
    row_number,
    description_limit,
    image_limit,
):
    description = text_value(row, "description")
    description_truncated = (
        description_limit
        and description is not None
        and len(description) > description_limit
    )
    if description_truncated:
        description = description[:description_limit]

    images, images_truncated = build_images(row, image_limit)
    payload = {
        "title": text_value(row, "title"),
        "description": description,
        "sale_price": decimal_json_value(
            row, "sale_price", source, row_number
        ),
        "price": decimal_json_value(row, "price", source, row_number),
        "discount_percentage": decimal_json_value(
            row, "discount_percentage", source, row_number
        ),
        "item_rating": decimal_json_value(
            row, "item_rating", source, row_number
        ),
        "brand": text_value(row, "global_brand"),
        "category": text_value(row, "global_category1"),
        "models": {
            "names": split_pipe(text_value(row, "model_names")),
            "prices": split_pipe(text_value(row, "model_prices")),
        },
        "images": images,
        "product_link": text_value(row, "product_link"),
    }
    if description_truncated:
        payload["description_truncated"] = True
    if images_truncated:
        payload["images_truncated"] = True
    return json.dumps(payload, ensure_ascii=False, separators=(",", ":"))


def row_values(
    row,
    source,
    row_number,
    description_limit,
    image_limit,
):
    itemid = integer_value(row, "itemid", source, row_number)
    shopid = integer_value(row, "shopid", source, row_number)
    title = text_value(row, "title")
    if itemid is None or shopid is None or title is None:
        raise CsvValidationError(
            f"{source}: row {row_number}: itemid, shopid and title are required"
        )

    return (
        shopid,
        itemid,
        build_payload(
            row,
            source,
            row_number,
            description_limit,
            image_limit,
        ),
    )


def sql_values(values, source, row_number):
    quoted = []
    for field, value in zip(INSERT_COLUMNS, values):
        if isinstance(value, str):
            if "\x00" in value:
                print(
                    f"WARNING: {source}: row {row_number}: "
                    f"replaced NUL with U+FFFD in {field}",
                    file=sys.stderr,
                )
                value = value.replace("\x00", "\uFFFD")
            quoted.append(sql_quote(value))
        elif value is None:
            quoted.append("NULL")
        else:
            quoted.append(str(value))
    return ", ".join(quoted)


def generate_sql(
    csv_paths,
    output,
    schema_path,
    batch_size,
    limit=0,
    description_limit=DEFAULT_DESCRIPTION_LIMIT,
    image_limit=DEFAULT_IMAGE_LIMIT,
    replace=False,
):
    if batch_size < 1:
        raise ValueError("--batch-size must be at least 1")
    if limit < 0:
        raise ValueError("--limit must be 0 or greater")
    if description_limit < 0:
        raise ValueError("--description-limit must be 0 or greater")
    if image_limit < 0:
        raise ValueError("--image-limit must be 0 or greater")

    schema = schema_path.read_text(encoding="utf-8").strip()
    if schema:
        output.write(schema + "\n")

    if replace:
        output.write("DELETE FROM shopee_products;\n")

    rows_written = 0
    insert_columns = ", ".join(INSERT_COLUMNS)

    for csv_path in csv_paths:
        with csv_path.open(newline="", encoding="utf-8-sig") as csv_file:
            reader = csv.DictReader(csv_file)
            if reader.fieldnames is None:
                raise CsvValidationError(f"{csv_path}: CSV has no header")
            missing = REQUIRED_FIELDS - set(reader.fieldnames)
            if missing:
                raise CsvValidationError(
                    f"{csv_path}: missing required column(s): "
                    + ", ".join(sorted(missing))
                )

            for row_number, row in enumerate(reader, 1):
                if limit and rows_written >= limit:
                    break
                values = row_values(
                    row,
                    str(csv_path),
                    row_number,
                    description_limit,
                    image_limit,
                )

                output.write(
                    "INSERT OR REPLACE INTO shopee_products "
                    f"({insert_columns}) VALUES "
                    f"({sql_values(values, str(csv_path), row_number)});\n"
                )
                rows_written += 1

                if rows_written % 100000 == 0:
                    print(f"Converted {rows_written:,} rows", file=sys.stderr)

            if limit and rows_written >= limit:
                break

    return rows_written


def parse_args():
    parser = argparse.ArgumentParser()
    parser.add_argument("csv_files", nargs="+", type=Path)
    parser.add_argument(
        "--output",
        type=Path,
        default=DEFAULT_OUTPUT,
        help="SQL output path (default: data/shopee/d1_import.sql)",
    )
    parser.add_argument(
        "--schema",
        type=Path,
        default=DEFAULT_SCHEMA,
        help="D1 schema SQL path",
    )
    parser.add_argument(
        "--batch-size",
        type=int,
        default=500,
        help="rows per SQL transaction",
    )
    parser.add_argument(
        "--limit",
        type=int,
        default=0,
        help="maximum rows to convert (0 = all)",
    )
    parser.add_argument(
        "--description-limit",
        type=int,
        default=DEFAULT_DESCRIPTION_LIMIT,
        help="maximum description characters (0 = no limit)",
    )
    parser.add_argument(
        "--image-limit",
        type=int,
        default=DEFAULT_IMAGE_LIMIT,
        help="maximum product images (0 = no limit)",
    )
    parser.add_argument(
        "--no-schema",
        action="store_true",
        help="write data only; assume the table already exists",
    )
    parser.add_argument(
        "--replace",
        action="store_true",
        help="delete existing products before importing the new snapshot",
    )
    parser.add_argument(
        "--dry-run",
        action="store_true",
        help="validate and count rows without writing SQL",
    )
    return parser.parse_args()


def main():
    args = parse_args()
    schema_path = Path("/dev/null") if args.no_schema else args.schema
    output = NullWriter() if args.dry_run else None

    try:
        if args.dry_run:
            rows = generate_sql(
                args.csv_files,
                output,
                schema_path,
                args.batch_size,
                args.limit,
                args.description_limit,
                args.image_limit,
                args.replace,
            )
        else:
            args.output.parent.mkdir(parents=True, exist_ok=True)
            temp_file = tempfile.NamedTemporaryFile(
                mode="w",
                encoding="utf-8",
                dir=args.output.parent,
                prefix=args.output.name + ".",
                suffix=".tmp",
                delete=False,
            )
            temp_path = Path(temp_file.name)
            try:
                with temp_file:
                    rows = generate_sql(
                        args.csv_files,
                        temp_file,
                        schema_path,
                        args.batch_size,
                        args.limit,
                        args.description_limit,
                        args.image_limit,
                        args.replace,
                    )
                os.replace(temp_path, args.output)
            finally:
                temp_path.unlink(missing_ok=True)
    except (OSError, CsvValidationError, csv.Error, ValueError) as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 2

    print(f"Converted {rows:,} rows")
    if not args.dry_run:
        print(f"Wrote {args.output}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
