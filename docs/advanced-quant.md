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
check rejects materially indefinite or asymmetric inputs. The solve uses the reconstructed positive-semidefinite factor and reports the maximum numerical change to the supplied covariance. The routine reports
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
discount rate. Use consistent monetary units for revenue and net debt and scale the share count accordingly. Enterprise value equals the discounted explicit cash flows and
terminal value. Subtract net debt and divide by shares for equity per share.
The sensitivity grid marks combinations where terminal growth meets or exceeds
discount rate as invalid.

```sh
PYTHONPATH=research .venv/bin/python -m quant.tool allocate testdata/quant/allocation.json
PYTHONPATH=research .venv/bin/python -m quant.tool dcf testdata/quant/dcf.json
PYTHONPATH=research python-with-scipy -m quant.scipy_check testdata/quant/allocation.json
```


## European options

The native engine prices European calls and puts with continuous rates and
dividend yields. Black–Scholes provides the analytical reference.
The Cox–Ross–Rubinstein tree rejects step counts that imply an invalid
risk-neutral probability. Expiry and zero volatility use the deterministic
discounted payoff. No option chain or external price feed is required.

Monte Carlo uses terminal risk-neutral GBM and versioned Philox streams.
Plain draws, antithetic pairs and a discounted-underlying control use equal
payoff budgets. The control estimates its coefficient from an independent
one-eighth pilot. The remaining samples form its price estimate and standard
error. The antithetic standard error is computed across independent pair
averages. Reported 95% intervals are normal approximations and can be
unreliable for sparse payoffs. When a stochastic sample has zero estimated
variance, the interval is unavailable. Deterministic cases return exact
intervals with no simulated draws.

```sh
make demo-quant
make benchmark-quant
```

The demo writes allocation, DCF and option JSON reports under `build/`.
The benchmark records five timings and the results for the bundled fixtures.
The optional checkpoint/resume and acceleration experiments remain deferred.
