-- Shopee product feed: minimal 3-column schema.
-- cdn_images_hash holds space-separated image file hashes; the CDN prefix
-- (https://cf.shopee.co.th/file/) is constant and re-attached at read time.
CREATE TABLE IF NOT EXISTS shopee_products (
  itemid          INTEGER NOT NULL PRIMARY KEY,
  title           TEXT NOT NULL,
  cdn_images_hash TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_shopee_products_title
ON shopee_products(title);
