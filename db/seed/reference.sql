-- Reference seed: the defaults the app is useless without.
--
-- Applied on EVERY start, inside its own transaction, after all migrations.
--
-- The provenance rule, which every statement below follows exactly:
--
--   INSERT ... VALUES (..., 'seed')
--   ON CONFLICT (<natural key>) DO UPDATE
--      SET <value columns>
--    WHERE <table>.source = 'seed';
--
-- The WHERE clause is on the TARGET TABLE's source, not EXCLUDED.source. That
-- is what makes a row the shopkeeper edited untouchable: any write through the
-- app sets source = 'user', and this statement then never reaches it again.
--
-- The DO UPDATE SET list never assigns source, and never assigns updated_at or
-- active:
--   * source, because a 'seed' row must stay 'seed' and a 'user' row is not
--     reached at all;
--   * updated_at, because it records the shopkeeper's edits, and re-applying an
--     unchanged seed must leave every value identical (the idempotency gate
--     compares values row by row, not just counts);
--   * active, because a retired row must stay retired -- the seed must not
--     resurrect something the shopkeeper switched off.
--
-- Every figure below is a round placeholder, not a researched rate. They are
-- editable defaults and the UI must say so.

INSERT INTO rate_card (profile_id, code, label, unit, rate_paise, min_qty_milli, step_qty_milli, max_qty_milli, source)
VALUES (1, 'labour_hour', 'Labour, per hour', 'hour', 25000, 1000, 500, 12000, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET label          = EXCLUDED.label,
       unit           = EXCLUDED.unit,
       rate_paise     = EXCLUDED.rate_paise,
       min_qty_milli  = EXCLUDED.min_qty_milli,
       step_qty_milli = EXCLUDED.step_qty_milli,
       max_qty_milli  = EXCLUDED.max_qty_milli
 WHERE rate_card.source = 'seed';

INSERT INTO rate_card (profile_id, code, label, unit, rate_paise, min_qty_milli, step_qty_milli, max_qty_milli, source)
VALUES (1, 'material_sheet', 'Sheet material', 'sheet', 120000, 1000, 1000, 100000, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET label          = EXCLUDED.label,
       unit           = EXCLUDED.unit,
       rate_paise     = EXCLUDED.rate_paise,
       min_qty_milli  = EXCLUDED.min_qty_milli,
       step_qty_milli = EXCLUDED.step_qty_milli,
       max_qty_milli  = EXCLUDED.max_qty_milli
 WHERE rate_card.source = 'seed';

INSERT INTO rate_card (profile_id, code, label, unit, rate_paise, min_qty_milli, step_qty_milli, max_qty_milli, source)
VALUES (1, 'edge_finish_ft', 'Edge finishing, per running foot', 'running ft', 4000, 1000, 1000, 500000, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET label          = EXCLUDED.label,
       unit           = EXCLUDED.unit,
       rate_paise     = EXCLUDED.rate_paise,
       min_qty_milli  = EXCLUDED.min_qty_milli,
       step_qty_milli = EXCLUDED.step_qty_milli,
       max_qty_milli  = EXCLUDED.max_qty_milli
 WHERE rate_card.source = 'seed';

INSERT INTO rate_card (profile_id, code, label, unit, rate_paise, min_qty_milli, step_qty_milli, max_qty_milli, source)
VALUES (1, 'delivery_local', 'Local delivery, per trip', 'trip', 30000, 1000, 1000, 10000, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET label          = EXCLUDED.label,
       unit           = EXCLUDED.unit,
       rate_paise     = EXCLUDED.rate_paise,
       min_qty_milli  = EXCLUDED.min_qty_milli,
       step_qty_milli = EXCLUDED.step_qty_milli,
       max_qty_milli  = EXCLUDED.max_qty_milli
 WHERE rate_card.source = 'seed';

INSERT INTO rate_card (profile_id, code, label, unit, rate_paise, min_qty_milli, step_qty_milli, max_qty_milli, source)
VALUES (1, 'job_setup', 'Job setup', 'job', 50000, 1000, 1000, 1000, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET label          = EXCLUDED.label,
       unit           = EXCLUDED.unit,
       rate_paise     = EXCLUDED.rate_paise,
       min_qty_milli  = EXCLUDED.min_qty_milli,
       step_qty_milli = EXCLUDED.step_qty_milli,
       max_qty_milli  = EXCLUDED.max_qty_milli
 WHERE rate_card.source = 'seed';

INSERT INTO pricing_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'minimum_job_charge_paise', 'Minimum charge for any job', 'paise', 50000, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE pricing_setting.source = 'seed';

INSERT INTO pricing_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'quote_validity_days', 'Days a quoted price stays valid', 'days', 30, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE pricing_setting.source = 'seed';
