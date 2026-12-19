#!/usr/bin/env python3
import csv
import io
import json
import sys
import tempfile
import unittest
from contextlib import redirect_stderr
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import import_shopee_csv_to_d1 as importer


class ImportShopeeCsvToD1Test(unittest.TestCase):
    def setUp(self):
        self.temp_dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp_dir.cleanup)
        self.csv_path = Path(self.temp_dir.name) / "feed.csv"
        self.output_path = Path(self.temp_dir.name) / "import.sql"

        fields = sorted(importer.REQUIRED_FIELDS)
        row = {field: "" for field in fields}
        row.update(
            {
                "itemid": "123",
                "shopid": "456",
                "title": "Product's title",
                "description": "line 1\nline 2",
                "sale_price": "20.0",
                "price": "25",
                "discount_percentage": "20",
                "item_rating": "4.8",
                "global_brand": "Brand",
                "global_category1": "Category",
                "model_names": "Red|Blue",
                "model_prices": "20|21",
                "image_link": "https://example.com/1.jpg",
                "additional_image_link": "https://example.com/2.jpg",
                "image_link_3": "https://example.com/1.jpg",
                "product_link": "https://example.com/product",
            }
        )
        self.row = row
        with self.csv_path.open("w", newline="", encoding="utf-8") as csv_file:
            writer = csv.DictWriter(csv_file, fieldnames=fields)
            writer.writeheader()
            writer.writerow(row)

    def test_generates_d1_sql_with_selected_fields(self):
        with self.output_path.open("w", encoding="utf-8") as output:
            rows = importer.generate_sql(
                [self.csv_path],
                output,
                importer.DEFAULT_SCHEMA,
                batch_size=500,
            )
        self.assertEqual(rows, 1)

        sql = self.output_path.read_text(encoding="utf-8")
        self.assertIn("CREATE TABLE IF NOT EXISTS shopee_products", sql)
        self.assertIn("itemid INTEGER NOT NULL", sql)
        self.assertNotIn("BEGIN TRANSACTION", sql)
        self.assertNotIn("COMMIT;", sql)
        self.assertIn("INSERT OR REPLACE INTO shopee_products", sql)
        self.assertIn("Product''s title", sql)
        self.assertNotIn("seller_name", sql)
        self.assertIn(
            '"images":["https://example.com/1.jpg","https://example.com/2.jpg"]',
            sql,
        )

    def test_missing_required_field_is_rejected(self):
        bad_path = Path(self.temp_dir.name) / "bad.csv"
        bad_path.write_text("itemid,shopid,title\n123,456,Test\n", encoding="utf-8")
        with self.assertRaises(importer.CsvValidationError):
            importer.generate_sql(
                [bad_path],
                importer.NullWriter(),
                importer.DEFAULT_SCHEMA,
                batch_size=500,
            )

    def test_replace_deletes_old_products_before_insert(self):
        with self.output_path.open("w", encoding="utf-8") as output:
            importer.generate_sql(
                [self.csv_path],
                output,
                importer.DEFAULT_SCHEMA,
                batch_size=500,
                replace=True,
            )

        sql = self.output_path.read_text(encoding="utf-8")
        delete_position = sql.index("DELETE FROM shopee_products;")
        insert_position = sql.index("INSERT OR REPLACE INTO shopee_products")
        self.assertLess(delete_position, insert_position)
        self.assertNotIn("BEGIN TRANSACTION", sql)

    def test_nul_is_replaced_with_visible_warning(self):
        warning = io.StringIO()
        with redirect_stderr(warning):
            sql = importer.sql_values(
                ("text\x00value",),
                "feed.csv",
                1,
            )
        self.assertIn("text\uFFFDvalue", sql)
        self.assertIn("replaced NUL", warning.getvalue())

    def test_payload_limits_are_marked(self):
        payload = json.loads(
            importer.build_payload(
                self.row,
                "feed.csv",
                1,
                description_limit=5,
                image_limit=1,
            )
        )
        self.assertEqual(payload["description"], "line ")
        self.assertTrue(payload["description_truncated"])
        self.assertEqual(payload["images"], ["https://example.com/1.jpg"])
        self.assertTrue(payload["images_truncated"])


if __name__ == "__main__":
    unittest.main()
