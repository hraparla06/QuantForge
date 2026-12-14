"""Long-only convex allocation with turnover and disjoint sector constraints."""

import math

TOLERANCE = 1e-10
MAX_ITERATIONS = 5000


def number(value, low, high):
    if type(value) not in (int, float) or not low <= value <= high:
        raise ValueError("numeric value outside permitted range")
    return float(value)


def vector(values, n, low, high):
    if not isinstance(values, list) or len(values) != n:
        raise ValueError("misaligned numeric vector")
    return [number(value, low, high) for value in values]


def covariance_matrix(values, n):
    if not isinstance(values, list) or len(values) != n:
        raise ValueError("misaligned covariance matrix")
    matrix = [vector(row, n, -100, 100) for row in values]
    scale = max(abs(value) for row in matrix for value in row)
    tolerance = scale * 1e-12
    for i in range(n):
        for j in range(i):
            if abs(matrix[i][j] - matrix[j][i]) > tolerance:
                raise ValueError("covariance must be symmetric")
            matrix[i][j] = matrix[j][i] = (matrix[i][j] + matrix[j][i]) / 2

    residual = [row.copy() for row in matrix]
    factors = []
    for _ in range(n):
        pivot = max(range(n), key=lambda i: residual[i][i])
        diagonal = residual[pivot][pivot]
        if diagonal <= tolerance:
            break
        root = math.sqrt(diagonal)
        col = [row[pivot] / root for row in residual]
        factors.append(col)
        for i in range(n):
            for j in range(i + 1):
                value = 0 if pivot in (i, j) else residual[i][j] - col[i] * col[j]
                residual[i][j] = residual[j][i] = value
    if max(abs(value) for row in residual for value in row) > tolerance:
        raise ValueError("covariance is materially indefinite")
    canonical = [[math.fsum(column[i] * column[j] for column in factors)
                  for j in range(n)] for i in range(n)]
    adjustment = max(abs(canonical[i][j]-float(values[i][j]))
                     for i in range(n) for j in range(n))
    if adjustment > 2*tolerance:
        raise ValueError("covariance factor reconstruction exceeds tolerance")
    return canonical, adjustment


def find_multiplier(total, target, bound):
    low, high = -bound, bound
    for _ in range(52):
        mid = (low + high) / 2
        if total(mid) > target:
            low = mid
        else:
            high = mid
    return (low + high) / 2


class Constraints:
    def __init__(self, lower, upper, sectors, caps):
        groups = {}
        for i, sector in enumerate(sectors):
            groups.setdefault(sector, []).append(i)
        if not isinstance(caps, dict) or set(caps).difference(groups):
            raise ValueError("sector bounds reference an unknown sector")
        self.lower, self.upper = lower, upper
        self.groups = []
        for name, indices in sorted(groups.items()):
            sector_min, sector_max = vector(caps.get(name, [0, 1]), 2, 0, 1)
            minimum = max(sector_min, math.fsum(lower[i] for i in indices))
            maximum = min(sector_max, math.fsum(upper[i] for i in indices))
            if minimum > maximum + 1e-14:
                raise ValueError("infeasible sector bounds")
            self.groups.append((indices, minimum, max(minimum, maximum)))
        if math.fsum(group[1] for group in self.groups) > 1 + 1e-14 or math.fsum(
                group[2] for group in self.groups) < 1 - 1e-14:
            raise ValueError("infeasible simplex, asset or sector bounds")

    def feasible(self, weights):
        return (abs(math.fsum(weights) - 1) <= TOLERANCE
                and all(lo - TOLERANCE <= w <= hi + TOLERANCE
                        for w, lo, hi in zip(weights, self.lower, self.upper))
                and all(low - TOLERANCE <= math.fsum(weights[i] for i in indices) <= high + TOLERANCE
                        for indices, low, high in self.groups))

    def proximal(self, target, current, penalty):
        bound = max(abs(value) for value in target) + penalty + 2

        def weight(i, multiplier):
            delta = target[i] - multiplier - current[i]
            soft = max(0.0, delta - penalty) - max(0.0, -delta - penalty)
            return max(self.lower[i], min(self.upper[i], current[i] + soft))

        def total(indices, multiplier):
            return math.fsum(weight(i, multiplier) for i in indices)

        if len(self.groups) == 1:
            indices = self.groups[0][0]
            multiplier = find_multiplier(lambda value: total(indices, value), 1, bound)
            return [weight(i, multiplier) for i in indices]

        intervals = []
        for indices, minimum, maximum in self.groups:
            # Each group's weight is monotone in its multiplier. Clamp the
            # shared multiplier at the two values imposing its sector bounds.
            lower = find_multiplier(lambda value: total(indices, value), maximum, bound)
            upper = find_multiplier(lambda value: total(indices, value), minimum, bound)
            intervals.append((indices, lower, upper))

        def grouped_total(multiplier):
            return math.fsum(total(indices, min(hi, max(lo, multiplier)))
                             for indices, lo, hi in intervals)

        multiplier = find_multiplier(grouped_total, 1, bound)
        result = [0.0] * len(current)
        for indices, lo, hi in intervals:
            for i in indices:
                result[i] = weight(i, min(hi, max(lo, multiplier)))
        return result


def optimize(request):
    required = {"returns", "covariance", "current", "risk_aversion", "turnover_cost"}
    if not isinstance(request, dict) or not required <= request.keys() <= required | {
            "lower", "upper", "sectors", "sector_bounds"}:
        raise ValueError("invalid allocation request fields")
    returns = request["returns"]
    if not isinstance(returns, list) or not 1 <= len(returns) <= 64:
        raise ValueError("expected 1–64 assets")
    n = len(returns)
    returns = vector(returns, n, -10, 10)
    matrix, covariance_adjustment = covariance_matrix(request["covariance"], n)
    current = vector(request["current"], n, 0, 1)
    if abs(math.fsum(current) - 1) > TOLERANCE:
        raise ValueError("current weights must sum to one")
    lower = vector(request.get("lower", [0] * n), n, 0, 1)
    upper = vector(request.get("upper", [1] * n), n, 0, 1)
    if any(lo > hi for lo, hi in zip(lower, upper)):
        raise ValueError("infeasible asset bounds")
    sectors = request.get("sectors", ["all"] * n)
    if (not isinstance(sectors, list) or len(sectors) != n
            or any(not isinstance(name, str) or not name or len(name) > 64 for name in sectors)):
        raise ValueError("invalid sector assignments")
    constraints = Constraints(lower, upper, sectors, request.get("sector_bounds", {}))
    aversion = number(request["risk_aversion"], 0, 10000)
    cost = number(request["turnover_cost"], 0, 10)
    free = [i for i in range(n) if lower[i] < upper[i]]
    curvature = max((math.fsum(abs(matrix[i][j]) for j in free) for i in free), default=0)
    step = 1 / max(1e-6, aversion * curvature, 1 if curvature == 0 or aversion == 0 else 0)

    def dot(a, b):
        return math.fsum(x * y for x, y in zip(a, b))

    def describe(weights):
        variance = max(0, dot(weights, [dot(row, weights) for row in matrix]))
        expected = dot(returns, weights)
        turnover = math.fsum(abs(w - old) for w, old in zip(weights, current))
        return {"weights": weights, "expected_return": expected, "variance": variance,
                "gross_turnover": turnover,
                "objective": aversion * variance / 2 - expected + cost * turnover,
                "feasible": constraints.feasible(weights)}

    weights = constraints.proximal(current, current, 0)
    for iteration in range(1, MAX_ITERATIONS + 1):
        target = [weight - step * (aversion * dot(row, weights) - mu)
                  for weight, row, mu in zip(weights, matrix, returns)]
        candidate = constraints.proximal(target, current, step * cost)
        residual = max(abs(a - b) for a, b in zip(weights, candidate)) / step
        weights = candidate
        if residual <= TOLERANCE:
            break
    else:
        raise ValueError("allocation did not converge within the solver budget")
    if not constraints.feasible(weights):
        raise ValueError("solver produced infeasible weights")
    return {"version": 1, "algorithm": "sector-proximal-gradient-v1",
            "iterations": iteration, "stationarity_residual": residual,
            "covariance_max_adjustment": covariance_adjustment,
            "optimal": describe(weights), "equal_weight": describe([1 / n] * n),
            "current": describe(current)}
