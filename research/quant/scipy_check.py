"""Optional independent SciPy verification with an explicit turnover epigraph."""

import json
from pathlib import Path
import sys
import time

import numpy as np
from scipy.optimize import Bounds, LinearConstraint, minimize

from .allocation import optimize


def check(request):
    current = np.asarray(request["current"])
    returns = np.asarray(request["returns"])
    sigma = np.asarray(request["covariance"])
    aversion = request["risk_aversion"]
    cost = request["turnover_cost"]
    n = len(current)
    lower, upper = request.get("lower", [0] * n), request.get("upper", [1] * n)
    start = time.perf_counter()
    local = optimize(request)
    local_ms = 1000 * (time.perf_counter() - start)

    def objective(point):
        w, aux = point[:n], point[n:]
        return aversion / 2 * w @ sigma @ w - returns @ w + cost * aux.sum()

    def gradient(point):
        return np.r_[aversion * sigma @ point[:n] - returns, np.full(n, cost)]

    eq = LinearConstraint(np.r_[np.ones(n), np.zeros(n)], 1, 1)
    groups, group_low, group_high = [], [], []
    for sector, (lo, hi) in request.get("sector_bounds", {}).items():
        groups.append(np.r_[[value == sector for value in request.get("sectors", ["all"] * n)], np.zeros(n)])
        group_low.append(lo)
        group_high.append(hi)
    eye = np.eye(n)
    turnover = LinearConstraint(np.block([[eye, -eye], [-eye, -eye]]),
                                -np.inf, np.r_[current, -current])
    constraints = [eq, turnover]
    if groups:
        constraints.append(LinearConstraint(groups, group_low, group_high))
    start = time.perf_counter()
    reference = minimize(objective, np.r_[current, np.zeros(n)], jac=gradient, method="SLSQP",
                         bounds=Bounds(np.r_[lower, np.zeros(n)], np.r_[upper, np.ones(n)]),
                         constraints=constraints, options={"ftol": 1e-13, "maxiter": 1000})
    scipy_ms = 1000 * (time.perf_counter() - start)
    error = abs(local["optimal"]["objective"] - reference.fun)
    if not reference.success or error > 2e-8:
        raise RuntimeError(f"independent optimizer disagrees: {reference.message}, error {error}")
    return {"assets": n, "objective_error": error, "local_ms": local_ms, "scipy_ms": scipy_ms,
            "max_weight_error": float(np.max(np.abs(reference.x[:n]-local["optimal"]["weights"])))}


if __name__ == "__main__":
    stored = json.loads(Path(sys.argv[1]).read_text())
    rng = np.random.default_rng(413)
    a = rng.normal(size=(8, 8))
    random = {"returns": rng.normal(.05,.02,size=8).tolist(),
              "covariance": ((a @ a.T + np.eye(8))/100).tolist(),
              "current": [1/8]*8, "risk_aversion": 5, "turnover_cost": .01,
              "sectors":["a"]*4+["b"]*4,"sector_bounds":{"a":[.35,.7],"b":[.3,.65]}}
    print(json.dumps([check(stored), check(random)], indent=2))
