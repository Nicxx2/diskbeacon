"""Consistency check for spec examples. No client calls or application code."""
import json
from pathlib import Path
import unittest

CASES = json.loads((Path(__file__).parent / "fixtures/admission.json").read_text())


class Examples(unittest.TestCase):
    def test_unique_examples(self):
        ids = {case["id"] for case in CASES}
        self.assertEqual(len(ids), len(CASES))
        self.assertTrue({"Q03-shared-100", "Q03-exact-fit", "Q04-atomic-unpack",
                         "Q04-already-committed", "Q05-unknown", "Q05-at-reserve",
                         "Q06-recovered-still-too-large", "Q06-recovered-enough"} <= ids)

    def test_example_arithmetic(self):
        for case in CASES:
            with self.subTest(case=case["id"]):
                left = {}
                for pool, (free, reserve, buffer, committed) in case["pools"].items():
                    for number in (free, reserve, buffer, committed):
                        if number is not None:
                            self.assertIs(type(number), int)
                            self.assertGreaterEqual(number, 0)
                    left[pool] = None if free is None else max(0, free-reserve-buffer-committed)
                seen = set()
                for job, needs, expected in case["jobs"]:
                    self.assertNotIn(job, seen)
                    seen.add(job)
                    self.assertTrue(needs)
                    for pool, amount in needs.items():
                        self.assertIn(pool, left)
                        if amount is not None:
                            self.assertIs(type(amount), int)
                            self.assertGreater(amount, 0)
                    if any(n is None or left[k] is None for k, n in needs.items()):
                        actual = "review"
                    elif any(n > left[k] for k, n in needs.items()):
                        actual = "hold"
                    else:
                        actual = "fit"
                        for pool, amount in needs.items():
                            left[pool] -= amount
                    self.assertEqual(expected, actual, job)
                self.assertTrue(seen)
                self.assertEqual(case["remaining"], left)
