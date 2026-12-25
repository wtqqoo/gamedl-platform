ALTER TABLE boost_orders DROP COLUMN started_at, DROP COLUMN kind;
ALTER TABLE boost_items DROP COLUMN max_hours, DROP COLUMN min_hours, DROP COLUMN hour_price_cents, DROP COLUMN kind;
