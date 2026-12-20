# Shopee feed import to Cloudflare D1

This process converts Shopee product-feed CSV files into SQL for a D1 database.
It keeps only fields used by AI Creative Preview and does not import all 47 CSV
columns.

> **Coverage limitation:** the D1 table contains only the item IDs present in
> the imported CSV files. It is not a complete index of Shopee products and
> does not contain every Shopee item ID. A lookup miss may be a product that
> is absent from the feed snapshot, not a product that does not exist.

## Fields imported

- IDs: `shopid`, `itemid`
- Product: `title`, `description`, `sale_price`, `price`,
  `discount_percentage`, `item_rating`, `global_brand`,
  `global_category1`
- Variations: `model_names`, `model_prices`
- Product images: all non-empty `image_link` fields combined into
  `images_json`
- Source: `product_link`

The table uses `(shopid, itemid)` as its primary key and stores the selected
fields in compact `payload_json`. An index on `itemid` supports lookup when
the short link resolver provides only an item ID. This index only searches the
partial feed snapshot stored in D1.

The default import keeps the first 500 description characters and first 5
product images. A payload flag (`description_truncated` or
`images_truncated`) is added when a value was shortened. Use
`--description-limit 0` or `--image-limit 0` to disable either limit.

## Generate SQL

Run from the repository root:

```bash
python3 scripts/import_shopee_csv_to_d1.py \
  data/shopee/1006_200101.csv \
  data/shopee/1006_200189.csv \
  --replace \
  --output data/shopee/d1_import.sql
```

The script streams the CSV files, validates required columns, escapes SQL
strings, de-duplicates image URLs and writes transactions in batches.

To validate a small sample before generating the full SQL:

```bash
python3 scripts/import_shopee_csv_to_d1.py \
  data/shopee/1006_200101.csv \
  --limit 10 \
  --output /tmp/shopee_d1_sample.sql
```

## Import to D1

Authenticate Wrangler first, then set the database name:

```bash
export D1_DATABASE=affiliate-video
npx -y wrangler@latest d1 execute "$D1_DATABASE" \
  --remote \
  --file=data/shopee/d1_import.sql
```

The equivalent Makefile command is:

```bash
make d1-import D1_DATABASE=affiliate-video
```

`make d1-import` generates `data/shopee/d1_import.sql` and imports it with
Wrangler. The generated SQL file is ignored by Git because it is large.

`--replace` deletes all existing rows in `shopee_products` before inserting
the new CSV snapshot. It is intentionally a full-snapshot replacement, not an
incremental update. `make d1-import` always uses `--replace`. The replacement
is complete only for the CSV files supplied to that import; it still does not
cover every Shopee item ID.

The generated SQL does not contain `BEGIN TRANSACTION` or `COMMIT`.
Cloudflare D1 bulk import manages the import transaction itself.

## Verify

```bash
npx -y wrangler@latest d1 execute "$D1_DATABASE" \
  --remote \
  --command "SELECT COUNT(*) AS products FROM shopee_products;"

npx -y wrangler@latest d1 execute "$D1_DATABASE" \
  --remote \
  --command "SELECT itemid, payload_json FROM shopee_products WHERE itemid = 24045639264;"
```


## Lookup Worker

The Go backend never queries D1 directly. It calls a Cloudflare Worker that
reads the `shopee_products` table and returns the compact payload.

```bash
cd worker
npx wrangler d1 create affiliate-video   # paste database_id into wrangler.toml
npx wrangler secret put LOOKUP_TOKEN     # shared secret with the Go backend
npx wrangler deploy
```

Worker endpoint:

```text
GET /lookup?shopid=123&itemid=456
GET /lookup?itemid=456
Header: X-Lookup-Token: <LOOKUP_TOKEN>
```

Response: `{ "source": "shopee_product_feed", "shopid": ..., "itemid": ..., "payload": {...} }`
or `404` when the product is not in the feed snapshot.

The Worker lookup is not a Shopee API call. It only searches the partial CSV
snapshot stored in D1. This project does not have permission to use Shopee
OpenPlatform / Affiliate API.

Go backend environment:

```bash
SHOPEE_LOOKUP_URL=https://affiliate-video-shopee-lookup.<account>.workers.dev/lookup
SHOPEE_LOOKUP_TOKEN=<same secret>
```
