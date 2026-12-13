import json
import math
import os
import subprocess
import tempfile
import unittest
from pathlib import Path

from reference.risk import calculate_risk
from test_risk import fixture

ENGINE = os.environ.get("QF_TEST_ENGINE")


@unittest.skipUnless(ENGINE, "Set QF_TEST_ENGINE or run make test")
class RiskCLITest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory(prefix="quantforge risk ")
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        self.input = self.root / "input.json"
        self.output = self.root / "output.json"

    def invoke(self, output=None):
        return subprocess.run(
            [ENGINE, "risk", "--input", str(self.input), "--output", str(output or self.output)],
            capture_output=True, text=True, timeout=10, check=False,
        )

    def compare(self, actual, expected, path=""):
        if isinstance(expected, dict):
            self.assertEqual(actual.keys(), expected.keys())
            for key, value in expected.items():
                self.compare(actual[key], value, key)
        elif isinstance(expected, (list, tuple)):
            self.assertEqual(len(actual), len(expected), path)
            for lhs, rhs in zip(actual, expected):
                self.compare(lhs, rhs, path)
        elif isinstance(expected, float):
            self.assertIsInstance(actual, (int, float), path)
            scaled = path in {"annualized_volatility", "annualized_sharpe",
                              "annualized_risk_contributions"}
            self.assertTrue(math.isclose(actual, expected, rel_tol=1e-9 if scaled else 1e-10,
                                         abs_tol=1e-10 if scaled else 1e-12),
                            (path, actual, expected))
        else:
            self.assertEqual(actual, expected, path)

    def test_reference_equivalence(self):
        for data in (
            fixture(), fixture("two-assets"),
            fixture() | {"prices": [[2**53], [2**53 + 1], [2**53 + 3]]},
            fixture() | {"prices": [[10**20], [12 * 10**19], [10**20]]},
            fixture() | {"instrument_ids": ["A", "B", "C"], "weights": [0.33, 0.01, 0.66],
                         "prices": [[1, 1, 2], [2, 1.0000000000000002, 1],
                                    [2, 1.0000000000000002, 1]]},
            fixture() | {"prices": [[100], [100], [100]], "instrument_ids": ["A\t\"é"]},
            fixture("two-assets") | {"weights": [0.75, 0.25], "annual_risk_free_rate": 0.03},
        ):
            self.input.write_text(json.dumps(data), encoding="utf-8")
            process = self.invoke()
            self.assertEqual(process.returncode, 0, process.stderr)
            self.compare(json.loads(self.output.read_bytes()), calculate_risk(data))

    def test_invalid_input_preserves_output(self):
        self.output.write_text("previous report")
        duplicate = json.dumps(fixture())[:-1] + ', "schema_version": 1}'
        bad_inputs = [
            b"{", duplicate.encode(), (json.dumps(fixture()) + " {}").encode(), b" " * (8 * 1024 * 1024 + 1),
            json.dumps(fixture() | {"schema_version": 1.0}).encode(),
            json.dumps(fixture() | {"weights": [True]}).encode(),
            json.dumps(fixture() | {"instrument_ids": ["A", "B", "C"],
                                    "weights": [0.4081288991834647, 0.5417926378002833,
                                                0.05007846311625193],
                                    "prices": [[1, 1, 1], [2, 2, 2], [3, 3, 3]]}).encode(),
            json.dumps(fixture() | {"unexpected": 1}).encode(),
            json.dumps(fixture() | {"prices": [[100], [math.nan], [100]]}).encode(),
            json.dumps(fixture() | {"prices": [[100], [None], [100]]}).encode(),
        ]
        for data in bad_inputs:
            self.input.write_bytes(data)
            result = self.invoke()
            self.assertEqual(result.returncode, 3, result.stderr)
            self.assertEqual(json.loads(result.stderr)["code"], "invalid_input")
            self.assertEqual(self.output.read_text(), "previous report")
        self.input.unlink()
        self.assertEqual(self.invoke().returncode, 3)

    def test_calculation_error_and_unwritable_output(self):
        self.input.write_text(json.dumps(fixture() | {"prices": [[1e-300], [1e300], [1e300]]}))
        result = self.invoke()
        self.assertEqual(result.returncode, 4, result.stderr)
        self.assertEqual(json.loads(result.stderr)["code"], "calculation_error")
        self.assertFalse(self.output.exists())
        self.input.write_text(json.dumps(fixture()))
        result = self.invoke(self.root / "missing" / "output.json")
        self.assertEqual(result.returncode, 5, result.stderr)
        self.assertEqual(json.loads(result.stderr)["code"], "output_error")

    def test_usage_and_alias(self):
        result = subprocess.run([ENGINE, "risk", "--input", str(self.input)],
                                text=True, capture_output=True, timeout=10, check=False)
        self.assertEqual(result.returncode, 2)
        self.assertEqual(json.loads(result.stderr)["code"], "usage")
        raw = json.dumps(fixture())
        self.input.write_text(raw)
        self.output.symlink_to(self.input)
        result = self.invoke()
        self.assertEqual(result.returncode, 5, result.stderr)
        self.assertEqual(self.input.read_text(), raw)
        self.assertTrue(self.output.is_symlink())
