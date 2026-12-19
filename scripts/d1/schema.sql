CREATE TABLE IF NOT EXISTS shopee_products (
  shopid INTEGER NOT NULL,
  itemid INTEGER NOT NULL,
  payload_json TEXT NOT NULL,
  PRIMARY KEY (shopid, itemid)
);

CREATE INDEX IF NOT EXISTS idx_shopee_products_itemid
ON shopee_products(itemid);
