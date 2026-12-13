"""Independent scalar reference for the Stage 1 risk contract."""

import datetime
import math
import statistics

REQUIRED = {
    "schema_version", "instrument_ids", "dates", "prices", "weights", "currency",
    "frequency", "missing_data_policy", "confidence", "horizon_periods",
}


class RiskError(ValueError):
    def __init__(self, code, message):
        super().__init__(message)
        self.code = code


def _require(condition, message):
    if not condition:
        raise RiskError("invalid_input", message)


def _number(value):
    if type(value) not in (int, float):
        return False
    try:
        return math.isfinite(value)
    except OverflowError:
        return False


def _date(value):
    if not isinstance(value, str) or len(value) != 10:
        return False
    try:
        return datetime.date.fromisoformat(value).isoformat() == value
    except ValueError:
        return False


def _validate(request):
    _require(isinstance(request, dict) and REQUIRED <= request.keys() <=
             REQUIRED | {"annual_risk_free_rate"}, "Unexpected or missing field")
    _require(type(request["schema_version"]) is int and request["schema_version"] == 1
             and type(request["horizon_periods"]) is int and request["horizon_periods"] == 1
             and request["currency"] == "USD" and request["frequency"] == "daily"
             and request["missing_data_policy"] == "reject", "Unsupported contract option")
    ids, dates, prices, weights = (request[key] for key in
                                   ("instrument_ids", "dates", "prices", "weights"))
    _require(isinstance(ids, list) and 1 <= len(ids) <= 128
             and all(isinstance(id_, str) and id_ for id_ in ids)
             and len(set(ids)) == len(ids), "Invalid instrument IDs")
    _require(isinstance(dates, list) and len(dates) >= 3 and all(map(_date, dates))
             and all(a < b for a, b in zip(dates, dates[1:])), "Invalid observation dates")
    _require(isinstance(prices, list) and len(prices) == len(dates)
             and all(isinstance(row, list) and len(row) == len(ids)
                     and all(_number(p) and p > 0 for p in row) for row in prices),
             "Expected aligned positive prices")
    _require(isinstance(weights, list) and len(weights) == len(ids)
             and all(_number(w) and 0 <= w <= 1 + 1e-10 for w in weights)
             and abs(math.fsum(weights) - 1) <= 1e-10, "Invalid portfolio weights")
    confidence, rate = request["confidence"], request.get("annual_risk_free_rate", 0)
    _require(_number(confidence) and 0 < confidence < 1 and _number(rate) and rate > -1,
             "Invalid confidence or risk-free rate")


def _finite(value):
    if not math.isfinite(value):
        raise RiskError("calculation_error", "Nonfinite risk calculation")
    return value


def _covariance(left, right):
    a, b = statistics.mean(left), statistics.mean(right)
    return _finite(math.fsum((x - a) * (y - b) for x, y in zip(left, right))
                   / (len(left) - 1))


def _calculate(request):
    prices = [[float(price) for price in row] for row in request["prices"]]
    weights = request["weights"]
    simple = [[_finite((b - a) / a) for a, b in zip(previous, current)]
              for previous, current in zip(prices, prices[1:])]
    logs = [[math.log(b) - math.log(a) for a, b in zip(previous, current)]
            for previous, current in zip(prices, prices[1:])]
    portfolio = [_finite(math.fsum(r * w for r, w in zip(row, weights))) for row in simple]
    portfolio_logs = [math.log1p(r) for r in portfolio]
    series = list(zip(*simple))
    covariance = [[_covariance(a, b) for b in series] for a in series]
    deviations = [math.sqrt(covariance[i][i]) for i in range(len(series))]
    correlation = [[max(-1.0, min(1.0, _finite((value / deviations[i]) / deviations[j])))
                    if deviations[i] and deviations[j] else None
                    for j, value in enumerate(row)] for i, row in enumerate(covariance)]
    sigma = math.sqrt(_covariance(portfolio, portfolio))
    scale = math.sqrt(252)
    daily_rate = math.expm1(math.log1p(request.get("annual_risk_free_rate", 0)) / 252)
    contributions = [_finite(scale * w * (_covariance(asset, portfolio) / sigma))
                     if sigma else 0.0 for w, asset in zip(weights, series)]

    peak, wealth, drawdown = 0.0, 0.0, 0.0
    for period in portfolio_logs:
        wealth = _finite(wealth + period)
        peak = max(peak, wealth)
        drawdown = max(drawdown, -math.expm1(wealth - peak))

    losses = sorted(-value for value in portfolio)
    confidence = request["confidence"]
    rank = max(1, math.ceil(confidence * len(losses)))
    tail = (1 - confidence) * len(losses)
    full = int(tail)
    worst = losses[::-1]
    # Divide each weight before summing to avoid overflowing the tail sum.
    es = math.fsum(loss / tail for loss in worst[:full])
    if full < len(worst):
        es += worst[full] * ((tail - full) / tail)

    return {
        "schema_version": 1, "instrument_ids": request["instrument_ids"],
        "dates": request["dates"][1:], "horizon_periods": 1, "confidence": confidence,
        "asset_simple_returns": simple, "asset_log_returns": logs,
        "portfolio_simple_returns": portfolio, "portfolio_log_returns": portfolio_logs,
        "covariance": covariance, "correlation": correlation,
        "annualized_volatility": _finite(sigma * scale), "max_drawdown": drawdown,
        "historical_var": losses[rank - 1], "historical_es": _finite(es),
        "annualized_sharpe": _finite((statistics.mean(portfolio) - daily_rate) / sigma
                                     * scale) if sigma else None,
        "annualized_risk_contributions": contributions,
    }


def calculate_risk(request):
    _validate(request)
    try:
        return _calculate(request)
    except RiskError:
        raise
    except (OverflowError, ValueError) as error:
        raise RiskError("calculation_error", "Unrepresentable risk calculation") from error
