DROP TABLE rental_accounts;
ALTER TABLE boost_orders DROP KEY idx_boost_orders_deadline, DROP KEY idx_boost_orders_item, DROP COLUMN deposit_claim_cents, DROP COLUMN deposit_cents;
ALTER TABLE boost_items DROP COLUMN deposit_cents;
