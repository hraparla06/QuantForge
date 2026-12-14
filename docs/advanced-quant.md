# Advanced quantitative modules

All inputs are explicit assumptions for research. Synthetic results are model
outputs and carry no issuer provenance.

## Constrained allocation

The optimizer minimizes one-half risk aversion times portfolio variance, minus
expected portfolio return, plus a coefficient times gross turnover. Gross
turnover is the sum of absolute changes from the supplied current weights.
There is no shorting or leverage. Asset and disjoint sector bounds apply
simultaneously with the fully invested constraint.

The proximal step soft-thresholds changes from current weights and applies asset
and sector restrictions with scalar multiplier searches. A covariance factor
check rejects materially indefinite or asymmetric inputs. The routine reports
the proximal stationarity residual and fails when its iteration budget is
exhausted. Current and equal allocations are scored even when they violate
the specified constraints, with their feasibility labeled explicitly.

Covariance, expected returns, turnover cost, and risk aversion are assumptions.
Small changes in estimated returns or the covariance can materially change an
allocation. The optional SciPy verifier solves an independent problem with
auxiliary turnover variables. SciPy is only used for verification.

## Discounted cash flow

DCF projects revenue using annual growth assumptions and multiplies revenue by
a supplied free-cash-flow margin. The margin represents cash flow to the firm
after investment and taxes. Terminal value assumes perpetual growth below the
discount rate. Enterprise value equals the discounted explicit cash flows and
terminal value. Subtract net debt and divide by shares for equity per share.
The sensitivity grid marks combinations where terminal growth meets or exceeds
discount rate as invalid.

```sh
PYTHONPATH=research .venv/bin/python -m quant.tool allocate testdata/quant/allocation.json
PYTHONPATH=research .venv/bin/python -m quant.tool dcf testdata/quant/dcf.json
PYTHONPATH=research python-with-scipy -m quant.scipy_check testdata/quant/allocation.json
```
