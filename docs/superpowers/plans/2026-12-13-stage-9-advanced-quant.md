# Optimization and valuation

## Allocation checkpoint

- Implement long-only mean-variance optimization with exact proximal handling of turnover, per-asset bounds and disjoint sector bounds. Reject infeasible bounds and materially indefinite covariance.
- Compare the score and feasibility of the optimum, equal allocation and the current allocation. Test numerical solutions against small closed-form cases and an independent SciPy reference.
- Add a bounded deterministic DCF with a two-dimensional sensitivity grid. Record modeling and estimation assumptions.

## Derivatives checkpoint

- Add native European Black–Scholes, CRR and terminal Monte Carlo pricing with a fixed payoff budget. Compare plain, antithetic and control-variate estimators and report confidence intervals accounting for paired samples and a separate control pilot.
- Add fixture CLIs, native and cross-method tests, and a benchmark with actual measurements. Keep checkpoint/resume and accelerators deferred.
- Verify and prepare two descriptive commits, without stage numbers or attribution trailers.
