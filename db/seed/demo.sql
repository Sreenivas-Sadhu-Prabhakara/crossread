-- Demo seed: sample jobs so a first run, a screenshot and the explainer's
-- worked example have something to show.
--
-- Applied ONLY when the server is started with --seed=demo, after the reference
-- seed. With no --seed=demo these tables stay empty.
--
-- Every row is self-evidently fictional: the references start with DEMO- and
-- the customer names say so. The UI shows a SAMPLE banner while any of these
-- rows are present. A demo row presented as real is a false claim.
--
-- These rows are source = 'user'. They stand for the shopkeeper's own entries,
-- not for shipped defaults, so the reference seed must never treat them as its
-- own.
--
-- The stored totals are the pricing calculation's output for these inputs, so
-- the seed and backend/domain agree by construction:
--
--   DEMO-0001  3.000 sheet x 1200.00        =  3600.00
--              4.500 hour  x  250.00        =  1125.00
--             18.000 ft    x   40.00        =   720.00
--                                    subtotal  5445.00  -> total 5445.00
--   DEMO-0002  1.000 hour  x  250.00        =   250.00
--                                    subtotal   250.00  -> minimum charge 500.00
--   DEMO-0003  2.200 hour billed as 2.500   =   625.00   (rounded up to the 0.5 step)
--              1.000 trip  x  300.00        =   300.00
--                                    subtotal   925.00  -> total  925.00

INSERT INTO jobs (profile_id, reference, title, customer, job_date, valid_until, notes,
                  subtotal_paise, minimum_charge_paise, minimum_applied, total_paise, source)
VALUES (1, 'DEMO-0001', 'Sample job: three-line quote', 'Demo Customer A (sample data)',
        '2026-01-06', '2026-02-05', 'Sample data, not a real job.',
        544500, 50000, 0, 544500, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

INSERT INTO job_lines (profile_id, job_id, line_no, rate_code, description, unit,
                       quantity_milli, billed_quantity_milli, unit_rate_paise, amount_paise,
                       minimum_applied, rounded_up_to_step, clamped_at_maximum)
SELECT 1, j.id, 1, 'material_sheet', 'Sample line', 'sheet', 3000, 3000, 120000, 360000, 0, 0, 0
  FROM jobs j WHERE j.profile_id = 1 AND j.reference = 'DEMO-0001'
ON CONFLICT (profile_id, job_id, line_no) DO NOTHING;

INSERT INTO job_lines (profile_id, job_id, line_no, rate_code, description, unit,
                       quantity_milli, billed_quantity_milli, unit_rate_paise, amount_paise,
                       minimum_applied, rounded_up_to_step, clamped_at_maximum)
SELECT 1, j.id, 2, 'labour_hour', 'Sample line', 'hour', 4500, 4500, 25000, 112500, 0, 0, 0
  FROM jobs j WHERE j.profile_id = 1 AND j.reference = 'DEMO-0001'
ON CONFLICT (profile_id, job_id, line_no) DO NOTHING;

INSERT INTO job_lines (profile_id, job_id, line_no, rate_code, description, unit,
                       quantity_milli, billed_quantity_milli, unit_rate_paise, amount_paise,
                       minimum_applied, rounded_up_to_step, clamped_at_maximum)
SELECT 1, j.id, 3, 'edge_finish_ft', 'Sample line', 'running ft', 18000, 18000, 4000, 72000, 0, 0, 0
  FROM jobs j WHERE j.profile_id = 1 AND j.reference = 'DEMO-0001'
ON CONFLICT (profile_id, job_id, line_no) DO NOTHING;

INSERT INTO jobs (profile_id, reference, title, customer, job_date, valid_until, notes,
                  subtotal_paise, minimum_charge_paise, minimum_applied, total_paise, source)
VALUES (1, 'DEMO-0002', 'Sample job: under the minimum charge', 'Demo Customer B (sample data)',
        '2026-01-09', '2026-02-08', 'Sample data, not a real job.',
        25000, 50000, 1, 50000, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

INSERT INTO job_lines (profile_id, job_id, line_no, rate_code, description, unit,
                       quantity_milli, billed_quantity_milli, unit_rate_paise, amount_paise,
                       minimum_applied, rounded_up_to_step, clamped_at_maximum)
SELECT 1, j.id, 1, 'labour_hour', 'Sample line', 'hour', 1000, 1000, 25000, 25000, 0, 0, 0
  FROM jobs j WHERE j.profile_id = 1 AND j.reference = 'DEMO-0002'
ON CONFLICT (profile_id, job_id, line_no) DO NOTHING;

INSERT INTO jobs (profile_id, reference, title, customer, job_date, valid_until, notes,
                  subtotal_paise, minimum_charge_paise, minimum_applied, total_paise, source)
VALUES (1, 'DEMO-0003', 'Sample job: quantity rounded up to the billing step', 'Demo Customer C (sample data)',
        '2026-01-13', '2026-02-12', 'Sample data, not a real job.',
        92500, 50000, 0, 92500, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

INSERT INTO job_lines (profile_id, job_id, line_no, rate_code, description, unit,
                       quantity_milli, billed_quantity_milli, unit_rate_paise, amount_paise,
                       minimum_applied, rounded_up_to_step, clamped_at_maximum)
SELECT 1, j.id, 1, 'labour_hour', 'Sample line', 'hour', 2200, 2500, 25000, 62500, 0, 1, 0
  FROM jobs j WHERE j.profile_id = 1 AND j.reference = 'DEMO-0003'
ON CONFLICT (profile_id, job_id, line_no) DO NOTHING;

INSERT INTO job_lines (profile_id, job_id, line_no, rate_code, description, unit,
                       quantity_milli, billed_quantity_milli, unit_rate_paise, amount_paise,
                       minimum_applied, rounded_up_to_step, clamped_at_maximum)
SELECT 1, j.id, 2, 'delivery_local', 'Sample line', 'trip', 1000, 1000, 30000, 30000, 0, 0, 0
  FROM jobs j WHERE j.profile_id = 1 AND j.reference = 'DEMO-0003'
ON CONFLICT (profile_id, job_id, line_no) DO NOTHING;
