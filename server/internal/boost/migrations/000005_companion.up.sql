-- 陪玩和代练共用商品表、订单表和整套流转（托管、接单、交付验收、申诉、分账），用 kind 区分。
-- kind: boost 代练（按段位差计价） / companion 陪玩（按小时计价）
-- 陪玩商品：hour_price_cents 每小时价格（分），min_hours..max_hours 是买家一次能买的小时数；step_prices 为空对象。
-- 陪玩订单：steps 存购买的小时数，from_rank/to_rank 为空；promised_hours = 小时数 + 约时间的宽限（见 companion.go）。
-- started_at 是陪玩师点“开始陪玩”的时间，代练不用。
ALTER TABLE boost_items
  ADD COLUMN kind             VARCHAR(16)  NOT NULL DEFAULT 'boost' AFTER game_id,
  ADD COLUMN hour_price_cents INT UNSIGNED NOT NULL DEFAULT 0 AFTER step_prices,
  ADD COLUMN min_hours        INT UNSIGNED NOT NULL DEFAULT 0 AFTER hour_price_cents,
  ADD COLUMN max_hours        INT UNSIGNED NOT NULL DEFAULT 0 AFTER min_hours;

ALTER TABLE boost_orders
  ADD COLUMN kind       VARCHAR(16) NOT NULL DEFAULT 'boost' AFTER item_id,
  ADD COLUMN started_at DATETIME(3) NULL AFTER accepted_at;
