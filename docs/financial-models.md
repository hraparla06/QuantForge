# Stage 1 risk calculations

The [request contract](../contracts/risk-v1.json) accepts an ordered set of instruments and aligned USD prices on strictly ascending observation dates. The caller supplies consistent price adjustments. Provide at least three price rows. A gap between dates is treated as one observation interval, with daily annualization assumed by the caller. The engine does not fill gaps or infer an exchange calendar. Portfolio weights describe targets rebalanced every observation without fees. The only risk horizon in v1 is one observation.

| Statistic | Implementation |
| --- | --- |
| Returns | Simple price change divided by previous price. Asset log returns are differences of logarithms. Portfolio simple returns are the weighted asset returns. Portfolio log returns use log1p. |
| Covariance and correlation | Sample covariance divides by observations minus one. Correlation divides by both sample deviations and is null if either deviation is zero. |
| Annualized volatility and Sharpe | Standard deviation of the portfolio returns times √252. Sharpe uses the daily arithmetic mean less the geometrically converted annual risk-free rate, divides by daily sample deviation, and multiplies by √252. Sharpe is null for zero deviation. |
| Max drawdown | Largest peak-to-trough fall in compounded portfolio wealth beginning at 1. Log wealth is used internally. |
| Historical VaR and ES | Loss is negative portfolio return. VaR uses ascending nearest rank ceil(confidence × sample size). ES averages the worst (1 − confidence) × sample size losses, using fractional weight for the boundary observation. Signed results may be negative. |
| Risk contributions | Each weight × covariance of its asset returns with portfolio returns ÷ daily portfolio deviation × √252. They add to annualized portfolio volatility within floating-point tolerance. A zero-deviation portfolio has zero contributions. |

The report keeps the input asset order and has one observation row per return date, beginning on the second input date. It returns both asset return matrices, portfolio return series, covariance, correlation and summary metrics. Undefined correlation and Sharpe use JSON null. Unrepresentable numerical outputs fail with an error. Float64 analytics are separate from the future exact accounting ledger.

The CLI accepts up to 8 MiB. On risk-command failure, stderr contains a JSON error with a stable code. Exit statuses are 2 for usage, 3 for invalid input, 4 for calculation errors and 5 for publication errors. A successful command publishes the complete report with an atomic rename in the output directory.

## Build and run

Use simdjson 3.6 or newer and install Eigen 3.4 or newer to enable the Eigen covariance dot product. The other calculations are shared with the standard C++ scalar build. CMake reports which path it selected. Pass `-DQF_REQUIRE_EIGEN=ON` to make missing Eigen a configuration error.

```sh
# macOS with Homebrew
brew install simdjson eigen
# Ubuntu 24.04
sudo apt-get install libsimdjson-dev libeigen3-dev
```

With the build dependencies and Python venv in place, run `make test` and `make demo-risk` locally without dependency downloads. The demo commits no portfolio state and uses authored synthetic prices.

Eigen is distributed primarily under MPL-2.0 and simdjson under Apache-2.0. Managed package installations supply their own license notices.

## Correlated geometric Brownian motion

Annual drift represents expected instantaneous growth of the asset price. For
an observation interval of dt = 1 / periods per year, the log-price increment
is (drift − variance / 2) × dt plus a normal shock with covariance scaled by dt.
The portfolio buys fractional holdings at normalized prices of one and holds
them through the horizon. Initial wealth scales all positions. Results are
conditional on model inputs and are useful as scenarios.

The covariance factor takes square roots only of positive pivots. A rank-deficient
matrix is accepted only when the complete remaining residual fits within
1e-12 times the largest absolute input entry. The rank and residual magnitude
are returned. Materially asymmetric or indefinite matrices fail validation.
Rank-zero covariance preserves zero volatility exactly.

Philox4x32-10 uses seed words for the key and path, time step, and draw block for
the counter. Two Box–Muller pairs per draw block map four open-interval uniforms
to standard normals. The mapping is versioned as
`philox4x32-10-box-muller-v1`. The integer known-answer vector is tested.
Floating-point results can differ across compiler and math-library versions.

### Parallel execution, bootstrap and paired comparisons

The simulation library claims fixed chunks of 64 paths. Worker counts are capped
by the requested count, available hardware threads, and total chunks.
Philox coordinates and path-order aggregation make the results independent of
which worker handled each chunk on the same build. Workers reuse price and normal
scratch buffers. The standard path retains terminal outcomes and per-path
maximum drawdown, plus at most 16 explicitly requested wealth trajectories.
Tail statistics use all terminal losses. Cooperative cancellation is checked
before work and between steps, and an observed request is latched until all
threads join. Apple Clang without std::jthread uses explicitly joined std::thread.

The historical alternative samples uniformly from overlapping, contiguous
blocks of aligned simple returns. Each block stays within the data window and a
final partial block uses only the observations required. Block draws use a
separate counter domain and unbiased bounded sampling. Historical returns must
be finite and greater than −100%. Supply historical returns and a block size, or
annual drift and covariance. A comparison portfolio, when supplied, shares the
same simulated asset prices, making its paired terminal wealth difference
reproducible from the same seed.
