import unittest
from quant.allocation import optimize
from quant.dcf import dcf


class OptimizationTest(unittest.TestCase):
    def test_diagonal_closed_form(self):
        result = optimize({
            "returns": [0, 0], "covariance": [[1, 0], [0, 4]],
            "current": [0.5, 0.5], "risk_aversion": 1, "turnover_cost": 0,
        })
        self.assertAlmostEqual(result["optimal"]["weights"][0], 0.8, places=7)
        self.assertLess(result["optimal"]["objective"], result["equal_weight"]["objective"])

    def test_group_and_turnover(self):
        base = {"returns": [0.2, 0.1, 0], "covariance": [[0,0,0],[0,0,0],[0,0,0]],
                "current": [0.3,0.3,0.4], "risk_aversion": 1, "turnover_cost": 0,
                "lower": [0,0.1,0], "upper": [1,1,1],
                "sectors": ["a","a","b"], "sector_bounds": {"a":[0.4,0.55]}}
        result=optimize(base)
        for got,want in zip(result["optimal"]["weights"],[0.45,0.1,0.45]):
            self.assertAlmostEqual(got,want,places=7)
        self.assertFalse(result["current"]["feasible"])
        no_group={key:value for key,value in base.items() if key not in {"sectors","sector_bounds"}}
        for got,want in zip(optimize(no_group|{"turnover_cost":1})["optimal"]["weights"],base["current"]):
            self.assertAlmostEqual(got,want,places=12)
        with self.assertRaises(ValueError):
            optimize(base|{"sector_bounds":{"a":[0.4,0.55],"b":[0.61,1]}})
        with self.assertRaises(ValueError):
            optimize(base|{"covariance":[[1,2,0],[2,1,0],[0,0,1]]})


class ValuationTest(unittest.TestCase):
    def test_level_perpetuity_and_grid(self):
        request={"revenue":1000,"growth":[0,0],"fcf_margin":[0.2,0.2],
                 "discount_rate":0.1,"terminal_growth":0,"net_debt":200,"shares":10,
                 "sensitivity_discount_rates":[0.05,0.1],"sensitivity_terminal_growth":[0,0.06]}
        out=dcf(request)
        self.assertAlmostEqual(out["enterprise_value"],2000)
        self.assertAlmostEqual(out["equity_per_share"],180)
        self.assertIsNone(out["sensitivity"][0]["cells"][1]["equity_per_share"])
        self.assertGreater(out["sensitivity"][1]["cells"][1]["equity_per_share"],180)
        with self.assertRaises(ValueError):
            dcf(request|{"terminal_growth":0.1})
