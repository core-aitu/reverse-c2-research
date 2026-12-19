import json
import unittest
from pathlib import Path

from .summary import LIMIT, summarize


class SummaryTests(unittest.TestCase):
    def test_contract(self) -> None:
        raw = Path(__file__).with_name("example.json").read_bytes()
        r = summarize(raw)
        self.assertEqual((r["sessions"], r["events"], r["network_score"]), (1, 2, None))
        d = json.loads(raw)
        d["events"] *= 2
        for bad in (
            json.dumps(d).encode(),
            b"x" * (LIMIT + 1),
            raw.replace(b"opened", b"unknown"),
            raw.replace(b"14:20", b"41:20"),
            raw.replace(b'"id":', b'"id":"a","id":'),
            b"[]",
        ):
            with self.assertRaises(ValueError):
                summarize(bad)
