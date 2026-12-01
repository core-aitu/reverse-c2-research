import unittest

from audit import run


class ResearchAuditTest(unittest.TestCase):
    def test_research_corpus(self):
        result = run()
        self.assertEqual([], result.errors, "\n".join(result.errors))


if __name__ == "__main__":
    unittest.main()
