import unittest

import moves


STEPS = ((17078, 17080, 17073), (17070, 17072, 17064), (18721,), (17123,), (17118,))
TABLES = ("stock_daily_metric", "daily_price", "sector_member")
EXPECTED = {t: "1:-8" for t in TABLES}


def locations(prefix):
    return {oid: 25822 if i < prefix else 1663 for i, group in enumerate(STEPS) for oid in group}


class Moves(unittest.TestCase):
    def test_prefix(self):
        for step in range(6):
            self.assertEqual(moves.position(locations(step)), step)
        for faulty in (locations(1) | {17078: 1663}, locations(0) | {17118: 25822},
                       locations(4) | {18721: 1663}, locations(0) | {17123: 0},
                       locations(5) | {99: 1663}, {}):
            with self.assertRaises(ValueError):
                moves.position(faulty)

    def test_fixed_input(self):
        for step in (1, 2, 3, 4, 5):
            code = moves.sql(step, False, EXPECTED)
            self.assertIn("ACCESS EXCLUSIVE MODE NOWAIT", code)
            self.assertIn("quantlab_market_data", code)
            self.assertIn("pg_relation_filepath", code)
            self.assertEqual(code.count(" SET TABLESPACE ql_market;"), len(STEPS[step - 1]))
        for step in (0, True, 6, "1"):
            with self.assertRaises(ValueError):
                moves.sql(step, False, EXPECTED)
        for sample in ({}, EXPECTED | {"a": "1:2"},
                       EXPECTED | {"daily_price": "2:3'; ROLLBACK; --"}):
            with self.assertRaises(ValueError):
                moves.sql(2, False, sample)

    def test_increment(self):
        before = "\n".join(f"{t}|12:-900|2026-01-01|2026-01-02" for t in TABLES)
        after = before.replace("12:-900", "13:125").replace("01-02", "01-03")
        self.assertTrue(moves.increment(before, after))
        self.assertFalse(moves.increment(before, before))
        self.assertFalse(moves.increment(before, after.replace("13:125", "12:125", 1)))
        self.assertFalse(moves.increment(before, after.replace("01-03", "01-02", 1)))
        self.assertFalse(moves.increment(before, after.replace("01-01", "01-02", 1)))
        for bad in ("", "2026-02-31", "2026-01-01'; SELECT 1;--"):
            with self.assertRaises(ValueError):
                moves.verify_sql(5, {t: bad for t in TABLES})

    def test_reverse(self):
        for step in range(1, 6):
            try:
                code = moves.sql(step, True, EXPECTED)
            except ValueError:
                self.fail("valid reverse step rejected")
            self.assertEqual(code.count(" SET TABLESPACE pg_default;"), len(STEPS[step - 1]))
            self.assertNotIn(" SET TABLESPACE ql_market;", code)
        for direction in (None, 1, "yes"):
            with self.assertRaises(ValueError):
                moves.sql(1, direction, EXPECTED)

    def test_unknown(self):
        for k in range(512):
            placed = {oid: 25822 if k & (1 << n) else 1663
                      for n, oid in enumerate(locations(0))}
            legal = [locations(step) for step in range(6)]
            if placed in legal:
                self.assertEqual(moves.position(placed), legal.index(placed))
            else:
                with self.assertRaises(ValueError):
                    moves.position(placed)
