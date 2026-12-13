# Parallel simulation implementation plan

**Scope** Implement the master plan's serial and parallel Monte Carlo stage. Keep the Stage 1 risk CLI unchanged. Use a typed C++ simulation API and a local benchmark executable. No Go worker, public service, or additional required package.

**Commit convention** Prepare two descriptive commits per stage going forward. Each checkpoint must build and pass its tests. Keep stage names and numbers and attribution trailers out of commit messages. Push only when authorized.

## Checkpoint one

1. Write `engine/tests/simulation_test.cpp` before defining the API. Check a deterministic zero-volatility path, a one-step analytical GBM mean and variance, singular covariance, invalid covariance, and Philox's zero counter/key known answer.
2. Implement `engine/include/quantforge/simulation.hpp`, `engine/src/random/philox.{hpp,cpp}`, and `engine/src/simulation/{covariance.hpp,covariance.cpp,gbm.cpp}`. Use actual GBM drift with a 252-observation year by default. Prices start at normalized 1, and supplied holdings are fractions of initial wealth in a buy-and-hold model. Exact holding values come from initial wealth × allocation × price relative.
3. Factor the annual covariance with complete-pivoted residual factorization. Take square roots only of positive pivots. Validate the full residual before dropping a numerically negligible block, and report rank and maximum residual. Reject material asymmetry or indefiniteness. Do not inject volatility into zero-variance assets. Use Philox4x32-10 and a versioned open-interval Box–Muller mapping. A counter encodes path, step, and draw block.
4. Register the native test via CMake and verify with CTest. Add model assumptions to the financial documentation.

## Checkpoint two

1. Add failing tests for identical per-path outputs and summaries at 1/2/4 workers, bounded sampling, pre-cancel and in-flight cancellation, bootstrap block boundaries, and paired common-random-number results.
2. Add the bounded fixed-chunk scheduler in `engine/src/concurrency/`. Reuse worker scratch buffers, save terminal losses and running drawdown only, and aggregate in path order. Allow an atomic cooperative cancellation flag. Use std::jthread where the library exposes it and joined std::thread on the current Mac toolchain. Collect worker exceptions and join before unwinding.
3. Add moving-block historical bootstrap with no wrap within a block and a paired portfolio option on each shared simulated path. Compare both portfolios at identical path and step indices.
4. Add `engine/benchmarks/simulation_benchmark.cpp`, `engine/benchmarks/benchmark.py` and `make benchmark`. Measure Release serial, parallel, and allocation-heavy C++ plus vectorized NumPy on the same GBM workload and precision. NumPy is benchmark-only and uses a distinct generator. Record hardware, seed, compiler/build, repeat median/variance, throughput and peak RSS. Try the specified larger workload only after the baseline is measured.
5. Run existing tests, sanitizer variants supported locally, and the benchmark. Document actual results and limitations. Stop before the Go job runtime.
