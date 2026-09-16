-- Demo seed: three made-up files and the reports this build produced for them,
-- so a first run, a screenshot and the explainer's worked example have
-- something to show.
--
-- Applied ONLY when the server is started with --seed=demo, after the reference
-- seed. With no --seed=demo these tables stay empty.
--
-- Every row is self-evidently fictional: the references start with DEMO-, the
-- titles say so, the names in the files are not names of anybody, and the
-- interface shows a SAMPLE marker while any of these rows are present. A demo
-- row presented as real is a false claim.
--
-- These rows are source = 'user'. They stand for somebody's own files, not for
-- shipped defaults, so the reference seed never treats them as its own.
--
-- NOT TYPED OUT BY HAND. This file is written by
--
--     go run ./backend/cmd/demoseed > db/seed/demo.sql
--
-- which runs the real engine over the three files below through the real
-- corpus. TestDemoSeed_FindingsAreRederivedFromTheStoredBytes in
-- backend/store re-derives every finding here from the bytes stored beside it
-- on every test run: if the engine changes and this file is not written again,
-- the suite goes red rather than the sample quietly becoming a fiction about
-- what the app does.
--
-- The file text is written as its lines joined with char(13) || char(10), so
-- that the CRLF terminators are in the data and cannot be rewritten by an
-- editor tidying up this file.
--
-- The title and the sentence about what a finding does not settle are joined
-- from divergence_rule rather than written out, so a sample report and the
-- corpus cannot say two different things about the same rule.

INSERT INTO read_report (profile_id, reference, title, filename, run_date, source_text,
                         delimiter_name, key_column, page_size, page_mode,
                         sort_consumer, cursor_consumer, row_count, finding_count, source)
VALUES (1, 'DEMO-0001', 'Sample: an order export whose ids are too long for a double', 'sample-orders.csv', '2026-02-03',
        'order_id,customer,amount' || char(13) || char(10) ||
       '9007199254740993,Sample Trading,1.005' || char(13) || char(10) ||
       '9007199254740992,SAMPLE TRADING,2.675' || char(13) || char(10) ||
       '1000000000000000001,Made Up Supplies,10.00' || char(13) || char(10) ||
       '1000000000000000002,made up supplies,0.1' || char(13) || char(10) ||
       '7,Not A Real Firm,0.2' || char(13) || char(10),
        'comma', 'order_id', 100, 'off', '', '', 5, 19, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 1, 'CR-KEY-DISTINCT-DROP', 'ieee754', '', 0, 0, 'order_id', 1, 4,
       'counting distinct "order_id" gives 5 byte for byte and 3 under "ieee754" — 2 fewer, 2 of them keys that merged into another and 0 keys it cannot read',
       'the same query run twice against two readers returns two counts; neither of them is wrong about its own reader',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-KEY-DISTINCT-DROP'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 2, 'CR-KEY-DISTINCT-DROP', 'sig15', '', 0, 0, 'order_id', 1, 4,
       'counting distinct "order_id" gives 5 byte for byte and 3 under "sig15" — 2 fewer, 2 of them keys that merged into another and 0 keys it cannot read',
       'the same query run twice against two readers returns two counts; neither of them is wrong about its own reader',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-KEY-DISTINCT-DROP'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 3, 'CR-KEY-MERGE', 'ieee754', '', 1, 2, 'order_id', 1, 4,
       'under "ieee754", 4 distinct keys collapse into 2 keys, so 4 rows end up sharing a key with a row that had a different one in the file',
       'row 1 (line 2): "9007199254740993" ×1 + "9007199254740992" ×1 become one key over 2 rows
row 3 (line 4): "1000000000000000001" ×1 + "1000000000000000002" ×1 become one key over 2 rows',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-KEY-MERGE'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 4, 'CR-KEY-MERGE', 'sig15', '', 1, 2, 'order_id', 1, 4,
       'under "sig15", 4 distinct keys collapse into 2 keys, so 4 rows end up sharing a key with a row that had a different one in the file',
       'row 1 (line 2): "9007199254740993" ×1 + "9007199254740992" ×1 become one key over 2 rows
row 3 (line 4): "1000000000000000001" ×1 + "1000000000000000002" ×1 become one key over 2 rows',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-KEY-MERGE'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 5, 'CR-KEY-DISTINCT-DROP', 'numeric2', '', 0, 0, 'order_id', 1, 2,
       'counting distinct "order_id" gives 5 byte for byte and 3 under "numeric2" — 2 fewer, 0 of them keys that merged into another and 2 keys it cannot read',
       'the same query run twice against two readers returns two counts; neither of them is wrong about its own reader',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-KEY-DISTINCT-DROP'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 6, 'CR-KEY-REJECTED', 'numeric2', '', 3, 4, 'order_id', 1, 2,
       '"numeric2" reads no value at all from 2 distinct keys in "order_id", so the 2 rows carrying them never arrive at it',
       'row 3 (line 4): "1000000000000000001" — more than 16 digits to the left of the point, which does not fit
row 4 (line 5): "1000000000000000002" — more than 16 digits to the left of the point, which does not fit',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-KEY-REJECTED'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 7, 'CR-CELL-REJECTED', 'int64', '', 1, 2, 'amount', 2, 5,
       '"int64" reads no value at all from 5 cells of the 5 numbers in "amount"',
       'row 1 (line 2): "1.005" — not a whole number
row 2 (line 3): "2.675" — not a whole number
row 3 (line 4): "10.00" — not a whole number
row 4 (line 5): "0.1" — not a whole number
row 5 (line 6): "0.2" — not a whole number',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-CELL-REJECTED'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 8, 'CR-TOTAL-DIVERGES', 'ieee754', '', 1, 2, 'amount', 2, 5,
       'adding up "amount" over 5 cells gives 3 different answers across the 3 consumers that can add it up',
       'ieee754: 13.979999999999999
numeric2: 13.99
sig15: 13.98',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-TOTAL-DIVERGES'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 9, 'CR-CELL-ROUNDED', 'sig15', '', 3, 4, 'order_id', 2, 4,
       '4 cells of the 5 numbers in "order_id" come back from "sig15" as a different number from the one the file spells',
       'row 3 (line 4): 1000000000000000001 comes back as 1000000000000000000 (they agree to the first 1 significant digit)
row 4 (line 5): 1000000000000000002 comes back as 1000000000000000000 (they agree to the first 1 significant digit)
row 1 (line 2): 9007199254740993 comes back as 9007199254740990 (they agree to the first 15 significant digits)
row 2 (line 3): 9007199254740992 comes back as 9007199254740990 (they agree to the first 15 significant digits)',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-CELL-ROUNDED'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 10, 'CR-CELL-ROUNDED', 'ieee754', '', 3, 4, 'order_id', 2, 3,
       '3 cells of the 5 numbers in "order_id" come back from "ieee754" as a different number from the one the file spells',
       'row 3 (line 4): 1000000000000000001 comes back as 1000000000000000000 (they agree to the first 1 significant digit)
row 4 (line 5): 1000000000000000002 comes back as 1000000000000000000 (they agree to the first 1 significant digit)
row 1 (line 2): 9007199254740993 comes back as 9007199254740992 (they agree to the first 15 significant digits)',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-CELL-ROUNDED'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 11, 'CR-CELL-ROUNDED', 'numeric2', '', 1, 2, 'amount', 2, 2,
       '2 cells of the 5 numbers in "amount" come back from "numeric2" as a different number from the one the file spells',
       'row 1 (line 2): 1.005 comes back as 1.01 (they agree to the first 2 significant digits)
row 2 (line 3): 2.675 comes back as 2.68 (they agree to the first 2 significant digits)',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-CELL-ROUNDED'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 12, 'CR-ORDER-DISCORDANT', 'ascii_ci', 'ieee754', 3, 4, '', 3, 5,
       '"ascii_ci" and "ieee754" put the same 5 keys in a different order: 6 of the 10 pairs of keys come out the other way round',
       'row 4: "1000000000000000002" comes before "7" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740992" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740993" under one rule and after it under the other',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-ORDER-DISCORDANT'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 13, 'CR-ORDER-DISCORDANT', 'ascii_ci', 'int64', 3, 4, '', 3, 5,
       '"ascii_ci" and "int64" put the same 5 keys in a different order: 6 of the 10 pairs of keys come out the other way round',
       'row 4: "1000000000000000002" comes before "7" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740992" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740993" under one rule and after it under the other',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-ORDER-DISCORDANT'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 14, 'CR-ORDER-DISCORDANT', 'ascii_ci', 'numeric2', 3, 4, '', 3, 5,
       '"ascii_ci" and "numeric2" put the same 5 keys in a different order: 6 of the 10 pairs of keys come out the other way round',
       'row 4: "1000000000000000002" comes before "7" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740992" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740993" under one rule and after it under the other',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-ORDER-DISCORDANT'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 15, 'CR-ORDER-DISCORDANT', 'ascii_ci', 'sig15', 3, 4, '', 3, 5,
       '"ascii_ci" and "sig15" put the same 5 keys in a different order: 6 of the 10 pairs of keys come out the other way round',
       'row 4: "1000000000000000002" comes before "7" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740992" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740993" under one rule and after it under the other',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-ORDER-DISCORDANT'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 16, 'CR-ORDER-DISCORDANT', 'bytes_exact', 'ieee754', 3, 4, '', 3, 5,
       '"bytes_exact" and "ieee754" put the same 5 keys in a different order: 6 of the 10 pairs of keys come out the other way round',
       'row 4: "1000000000000000002" comes before "7" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740992" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740993" under one rule and after it under the other',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-ORDER-DISCORDANT'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 17, 'CR-ORDER-DISCORDANT', 'bytes_exact', 'int64', 3, 4, '', 3, 5,
       '"bytes_exact" and "int64" put the same 5 keys in a different order: 6 of the 10 pairs of keys come out the other way round',
       'row 4: "1000000000000000002" comes before "7" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740992" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740993" under one rule and after it under the other',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-ORDER-DISCORDANT'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 18, 'CR-ORDER-DISCORDANT', 'bytes_exact', 'numeric2', 3, 4, '', 3, 5,
       '"bytes_exact" and "numeric2" put the same 5 keys in a different order: 6 of the 10 pairs of keys come out the other way round',
       'row 4: "1000000000000000002" comes before "7" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740992" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740993" under one rule and after it under the other',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-ORDER-DISCORDANT'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 19, 'CR-ORDER-DISCORDANT', 'bytes_exact', 'sig15', 3, 4, '', 3, 5,
       '"bytes_exact" and "sig15" put the same 5 keys in a different order: 6 of the 10 pairs of keys come out the other way round',
       'row 4: "1000000000000000002" comes before "7" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740992" under one rule and after it under the other
row 4: "1000000000000000002" comes before "9007199254740993" under one rule and after it under the other',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND dr.profile_id = 1 AND dr.code = 'CR-ORDER-DISCORDANT'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_report (profile_id, reference, title, filename, run_date, source_text,
                         delimiter_name, key_column, page_size, page_mode,
                         sort_consumer, cursor_consumer, row_count, finding_count, source)
VALUES (1, 'DEMO-0002', 'Sample: a file every consumer reads the same way', 'sample-agreed.csv', '2026-02-03',
        'id,amount' || char(13) || char(10) ||
       '1,10' || char(13) || char(10) ||
       '2,20' || char(13) || char(10) ||
       '3,30' || char(13) || char(10),
        'comma', 'id', 100, 'off', '', '', 3, 0, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

INSERT INTO read_report (profile_id, reference, title, filename, run_date, source_text,
                         delimiter_name, key_column, page_size, page_mode,
                         sort_consumer, cursor_consumer, row_count, finding_count, source)
VALUES (1, 'DEMO-0004', 'Sample: one of everything, so every sentence is read once in the singular', 'sample-singular.csv', '2026-02-05',
        'id,amount,note' || char(13) || char(10) ||
       'A-1,1.005,first' || char(13) || char(10) ||
       'a-1,2,second' || char(13) || char(10) ||
       'A-1,3,third' || char(13) || char(10) ||
       'B-2,4,fourth,extra' || char(13) || char(10),
        'comma', 'id', 100, 'off', '', '', 4, 8, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 1, 'CR-KEY-DISTINCT-DROP', 'ascii_ci', '', 0, 0, 'id', 1, 3,
       'counting distinct "id" gives 3 byte for byte and 2 under "ascii_ci" — 1 fewer, 1 of them keys that merged into another and 0 keys it cannot read',
       'the same query run twice against two readers returns two counts; neither of them is wrong about its own reader',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0004'
   AND dr.profile_id = 1 AND dr.code = 'CR-KEY-DISTINCT-DROP'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 2, 'CR-KEY-MERGE', 'ascii_ci', '', 1, 2, 'id', 1, 3,
       'under "ascii_ci", 2 distinct keys collapse into 1 key, so 3 rows end up sharing a key with a row that had a different one in the file',
       'row 1 (line 2): "A-1" ×2 + "a-1" ×1 become one key over 3 rows',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0004'
   AND dr.profile_id = 1 AND dr.code = 'CR-KEY-MERGE'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 3, 'CR-TOTAL-DIVERGES', 'ieee754', '', 1, 2, 'amount', 2, 4,
       'adding up "amount" over 4 cells gives 3 different answers across the 3 consumers that can add it up',
       'ieee754: 10.004999999999999
numeric2: 10.01
sig15: 10.005',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0004'
   AND dr.profile_id = 1 AND dr.code = 'CR-TOTAL-DIVERGES'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 4, 'CR-CELL-REJECTED', 'int64', '', 1, 2, 'amount', 2, 1,
       '"int64" reads no value at all from 1 cell of the 4 numbers in "amount"',
       'row 1 (line 2): "1.005" — not a whole number',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0004'
   AND dr.profile_id = 1 AND dr.code = 'CR-CELL-REJECTED'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 5, 'CR-CELL-ROUNDED', 'numeric2', '', 1, 2, 'amount', 2, 1,
       '1 cell of the 4 numbers in "amount" comes back from "numeric2" as a different number from the one the file spells',
       'row 1 (line 2): 1.005 comes back as 1.01 (they agree to the first 2 significant digits)',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0004'
   AND dr.profile_id = 1 AND dr.code = 'CR-CELL-ROUNDED'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 6, 'CR-ORDER-DISCORDANT', 'ascii_ci', 'bytes_exact', 2, 3, '', 3, 2,
       '"ascii_ci" and "bytes_exact" put the same 3 keys in a different order: 1 of the 3 pairs of keys come out the other way round',
       'row 2: "a-1" comes before "B-2" under one rule and after it under the other',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0004'
   AND dr.profile_id = 1 AND dr.code = 'CR-ORDER-DISCORDANT'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 7, 'CR-KEY-DUPLICATE-EXACT', NULL, '', 1, 2, 'id', 4, 2,
       '1 key in "id" already repeats before any consumer reads it, over 2 rows',
       'row 1 (line 2): "A-1" — appears in 2 rows',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0004'
   AND dr.profile_id = 1 AND dr.code = 'CR-KEY-DUPLICATE-EXACT'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 8, 'CR-ROW-RAGGED', NULL, '', 4, 5, '', 4, 1,
       '1 row of the 4 carries a different number of fields from the header''s 3',
       'row 4 (line 5): 4 fields, not 3',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0004'
   AND dr.profile_id = 1 AND dr.code = 'CR-ROW-RAGGED'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_report (profile_id, reference, title, filename, run_date, source_text,
                         delimiter_name, key_column, page_size, page_mode,
                         sort_consumer, cursor_consumer, row_count, finding_count, source)
VALUES (1, 'DEMO-0003', 'Sample: paging with the ORDER BY and the cursor under two rules', 'sample-paging.csv', '2026-02-04',
        'page_key' || char(13) || char(10) ||
       'apple' || char(13) || char(10) ||
       'Banana' || char(13) || char(10) ||
       'Cherry' || char(13) || char(10) ||
       'date' || char(13) || char(10) ||
       'Elder' || char(13) || char(10),
        'comma', 'page_key', 2, 'split', 'ascii_ci', 'bytes_exact', 5, 3, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 1, 'CR-PAGE-DUPLICATE', 'ascii_ci', 'bytes_exact', 1, 2, '', 1, 1,
       'paging 2 at a time, ordering by "ascii_ci" and comparing the cursor under "bytes_exact", 1 key is served on more than one page, covering 1 row',
       'row 1 (line 2): "apple" — served on 3 pages',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0003'
   AND dr.profile_id = 1 AND dr.code = 'CR-PAGE-DUPLICATE'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 2, 'CR-PAGE-SKIP', 'ascii_ci', 'bytes_exact', 5, 6, '', 1, 1,
       'paging 2 at a time, ordering by "ascii_ci" and comparing the cursor under "bytes_exact", 1 key is never served at all, covering 1 row',
       'row 5 (line 6): "Elder" — no page ever contains it',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0003'
   AND dr.profile_id = 1 AND dr.code = 'CR-PAGE-SKIP'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;

INSERT INTO read_finding (profile_id, report_id, finding_no, rule_code, consumer_code,
                          other_consumer, row_no, line_no, column_name, tier,
                          affected_rows, detail, evidence, rule_title, leaves_open)
SELECT 1, r.id, 3, 'CR-ORDER-DISCORDANT', 'ascii_ci', 'bytes_exact', 1, 2, '', 3, 5,
       '"ascii_ci" and "bytes_exact" put the same 5 keys in a different order: 4 of the 10 pairs of keys come out the other way round',
       'row 1: "apple" comes before "Banana" under one rule and after it under the other
row 1: "apple" comes before "Cherry" under one rule and after it under the other
row 4: "date" comes before "Elder" under one rule and after it under the other',
       dr.title, dr.leaves_open
  FROM read_report r, divergence_rule dr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0003'
   AND dr.profile_id = 1 AND dr.code = 'CR-ORDER-DISCORDANT'
ON CONFLICT (profile_id, report_id, finding_no) DO NOTHING;
