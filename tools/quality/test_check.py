"""Unit checks for the regression baseline, separate from real analyzer runs."""
import json
from pathlib import Path
import subprocess
import unittest
from unittest.mock import patch

import check


class BaselineTests(unittest.TestCase):
    def test_counted_occurrences(self):
        self.assertEqual(check.compare(["a", "b"], ["a", "a", "c"]), (["a", "c"], ["b"]))

    def test_resolved_debt_does_not_fail(self):
        self.assertEqual(check.compare(["a", "b"], ["a"]), ([], ["b"]))

    def test_static_fingerprint_ignores_line_changes(self):
        def result(line):
            finding = {"code": "U1000", "location": {"file": str(check.ROOT / "solver/probe.go"), "line": line},
                       "message": "func probe is unused"}
            return subprocess.CompletedProcess([], 1, json.dumps(finding) + "\n", "")
        with patch("check.find_tool", return_value="staticcheck"), patch("check.run", side_effect=[result(12), result(22)]):
            self.assertEqual(check.static_findings(), check.static_findings())

    def test_analyzer_crash_cannot_become_debt(self):
        result = subprocess.CompletedProcess([], 1, json.dumps({"code": "compile", "message": "internal error"})+"\n", "")
        with patch("check.find_tool", return_value="staticcheck"), patch("check.run", return_value=result):
            with self.assertRaises(SystemExit):
                check.static_findings()


if __name__ == "__main__":
    unittest.main()
