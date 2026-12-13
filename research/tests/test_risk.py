import json
import math
import unittest
from pathlib import Path

from reference.risk import RiskError, calculate_risk


def fixture(name="one-asset"):
    root = Path(__file__).resolve().parents[2]
    return json.loads((root / "testdata" / "risk" / f"{name}.json").read_text())


class RiskTest(unittest.TestCase):
    def test_one_asset(self):
        result = calculate_risk(fixture())
        self.assertAlmostEqual(result["covariance"][0][0], 0.005)
        self.assertAlmostEqual(result["annualized_volatility"], math.sqrt(1.26))
        self.assertAlmostEqual(result["annualized_sharpe"], math.sqrt(126))
        self.assertAlmostEqual(result["correlation"][0][0], 1)
        self.assertEqual((result["historical_var"], result["historical_es"]), (0, 0))
        self.assertAlmostEqual(sum(result["annualized_risk_contributions"]),
                               result["annualized_volatility"])

    def test_constant_portfolio_with_moving_assets(self):
        result = calculate_risk(fixture("two-assets"))
        self.assertAlmostEqual(result["covariance"][0][1], -0.005)
        self.assertAlmostEqual(result["correlation"][0][1], -1)
        self.assertEqual(result["annualized_volatility"], 0)
        self.assertIsNone(result["annualized_sharpe"])

    def test_constant_asset(self):
        result = calculate_risk(fixture() | {"prices": [[100], [100], [100]]})
        self.assertEqual(result["correlation"], [[None]])

    def test_drawdown_and_fractional_tail(self):
        data = fixture() | {"prices": [[100], [110], [99]]}
        self.assertAlmostEqual(calculate_risk(data)["max_drawdown"], 0.1)
        data |= {"prices": [[100], [100], [90], [72], [50.4]],
                 "dates": [f"2026-01-0{day}" for day in range(1, 6)],
                 "confidence": 0.625}
        result = calculate_risk(data)
        self.assertAlmostEqual(result["historical_var"], 0.2)
        self.assertAlmostEqual(result["historical_es"], 4 / 15)

    def test_signed_tail_and_risk_free_rate(self):
        data = fixture() | {"prices": [[100], [110], [132]],
                            "annual_risk_free_rate": 0.05}
        result = calculate_risk(data)
        self.assertAlmostEqual(result["historical_var"], -0.1)
        self.assertAlmostEqual(result["historical_es"], -0.1)
        daily_rate = math.expm1(math.log1p(0.05) / 252)
        self.assertAlmostEqual(result["annualized_sharpe"],
                               (0.15 - daily_rate) * math.sqrt(252 / 0.005))

    def test_invalid_requests(self):
        for change in (
            {"dates": ["2026-01-01", "2026-01-01", "2026-01-03"]},
            {"dates": ["2026-02-30", "2026-03-01", "2026-03-02"]},
            {"instrument_ids": ["A", "A"]}, {"weights": [-1]}, {"weights": [0.9]},
            {"prices": [[100], [None], [100]]}, {"prices": [[100], [math.nan], [100]]},
            {"prices": [[100], [math.inf], [100]]}, {"confidence": True},
            {"unexpected": 1},
        ):
            with self.subTest(change=change), self.assertRaises(RiskError) as error:
                calculate_risk(fixture() | change)
            self.assertEqual(error.exception.code, "invalid_input")

    def test_derived_overflow(self):
        with self.assertRaises(RiskError) as error:
            calculate_risk(fixture() | {"prices": [[1e-300], [1e300], [1e300]]})
        self.assertEqual(error.exception.code, "calculation_error")
