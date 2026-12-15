# Simulation benchmarks

Measured on an Apple M4 with 10 cores and 16 GB unified memory, macOS arm64,
Apple Clang 15, and a CMake Release build using `-O3 -DNDEBUG`. NumPy 1.26.4
ran with BLAS thread counts set to one. Each trial launched a fresh process.
The timer covers simulation and summary calculation. Peak RSS is the largest
process high-water mark across trials and includes runtime overhead.

All modes use float64, equal weights, annual drift 7%, annual variance 0.04,
off-diagonal covariance 0.01, 252 observations per year, and seed 42. C++ uses
Philox4x32-10 and Box–Muller. NumPy uses its default PCG64 generator and normal
sampler. Model workloads are equivalent and draws are independent across the two
implementations. C++ serial and parallel share the same random streams.

The benchmark output includes individual trial times, throughput, peak RSS,
observed terminal moments and tail statistics. These are local measurements and
will vary across machines and runs.

## 10 assets, 10,000 paths, 30 steps

5 trials per mode.

| Mode | Median (s) | Sample variance (s²) | Paths/s | Peak RSS (MiB) | Speedup vs C++ serial rolling |
| --- | ---: | ---: | ---: | ---: | ---: |
| C++ serial, rolling | 0.0657 | 9.86e-06 | 152,218 | 1.59 | 1.00× |
| C++ four workers, rolling | 0.0195 | 6.46e-06 | 512,698 | 1.59 | 3.37× |
| C++ serial, per-step allocation | 0.0741 | 5.11e-05 | 135,032 | 1.64 | 0.89× |
| NumPy vectorized, one BLAS thread | 0.0326 | 1.74e-06 | 307,016 | 43.55 | 2.02× |

## 50 assets, 10,000 paths, 60 steps

3 trials per mode.

| Mode | Median (s) | Sample variance (s²) | Paths/s | Peak RSS (MiB) | Speedup vs C++ serial rolling |
| --- | ---: | ---: | ---: | ---: | ---: |
| C++ serial, rolling | 0.9517 | 0.00635 | 10,508 | 1.77 | 1.00× |
| C++ four workers, rolling | 0.2477 | 1.34e-06 | 40,372 | 1.77 | 3.84× |
| C++ serial, per-step allocation | 0.9748 | 0.0033 | 10,258 | 1.78 | 0.98× |
| NumPy vectorized, one BLAS thread | 0.3270 | 1.15e-05 | 30,584 | 84.44 | 2.91× |

## Large workload smoke

One four-worker run at 50 assets, 100,000 paths and 252 steps took
12.26 s, or 8,154 paths/s, with
3.45 MiB peak process RSS. This is a single
successful scale run. The comparison tables cover the repeated workloads.

## Reproduce

Use a Python environment with NumPy for the vectorized comparison. The C++-only
suite requires only Python's standard library.

```sh
make benchmark BENCHMARK_PYTHON=/path/to/python-with-numpy
make benchmark BENCHMARK_ARGS=--cpp-only
```

Raw results are written to `build/simulation-benchmark.json`. Override
`--assets`, `--paths`, `--steps`, `--workers` and `--repeats` through
`BENCHMARK_ARGS`. For the large smoke run, use
`build/benchmark/quantforge-simulation-benchmark 50 100000 252 4 rolling`.


## Advanced quant fixture measurements

Five runs on the Apple M4. The native option executable used Apple Clang 15
Release settings. Python allocation and DCF used the standard-library
implementation in the local virtual environment.

| Fixture | Median elapsed |
| --- | ---: |
| Four-asset allocation with sector limits | 8.66 ms |
| Five-year DCF and 3 × 3 grid | 0.013 ms |
| Native option, all methods including subprocess launch | 18.01 ms |

For the same call and 100,000 payoff evaluations per Monte Carlo mode, the
Black–Scholes reference was 10.45058 and the 1,024-step tree returned 10.44863.

| Estimator | Price | Estimated standard error | Approximate 95% interval |
| --- | ---: | ---: | --- |
| Plain | 10.38207 | 0.04619 | [10.29153, 10.47260] |
| Antithetic | 10.39805 | 0.03272 | [10.33392, 10.46218] |
| Control variate | 10.41986 | 0.01892 | [10.38278, 10.45693] |

The same-seed results describe a single synthetic contract. The control budget
includes 12,500 pilot payoffs. Independent SciPy SLSQP solutions differed from
the local optimizer by less than 1.2e-14 in objective across the four- and
eight-asset cases. These are fixture measurements rather than service targets.

## API handler latency

Run `make benchmark-api` to repeat five trials of 2,000 sequential requests
per route. The percentile timer covers `ServeHTTP` with an in-process
request and response recorder. Go's allocation and average-time figures
also include constructing those test objects.

Measured on Apple M4, macOS arm64, Go 1.27.4. Each value below is the median
of the five trial percentiles.

| Route | p50 | p95 |
| --- | ---: | ---: |
| Health | 1.125 µs | 1.625 µs |
| Completed simulation lookup | 16.750 µs | 39.792 µs |

Completed lookup uses a fixed queue response and repeatedly reads and
verifies the same 48-byte report from the local artifact store. The result
characterizes warm-cache handler work. TCP, PostgreSQL round trips, queue
wait, worker execution, and concurrent traffic are outside the measurement.
[Raw Go benchmark output](benchmarks/api-handler-m4.txt)

## Durable job latency

Run `make benchmark-jobs` to start disposable PostgreSQL, the loopback API,
and one worker. The client submits 30 serial simulations from
`testdata/simulation/one-asset.json` with distinct idempotency keys. Set
`QF_JOB_BENCHMARK_COUNT` to choose between 2 and 200 jobs.

The report at `build/job-benchmark.json` includes raw samples and
nearest-rank p50/p95 for acceptance and observed completion. Completion
includes queue and worker time, artifact verification, and polling delay.
The API is polled every 50 ms after each unfinished response. The worker's
idle polling interval is 500 ms. The fixture measures a serial local workflow.

### Mac baseline

Thirty serial jobs completed on Apple M4, macOS arm64, using Docker Compose
PostgreSQL, the scalar covariance build, 500 ms worker idle polling, and
50 ms result polling.

| Measurement | p50 | p95 |
| --- | ---: | ---: |
| Submission accepted | 53.683 ms | 67.050 ms |
| Completion observed | 851.766 ms | 966.509 ms |

The [raw samples](benchmarks/job-latency-m4.json) were collected before the
worker interval was recorded in the JSON. To compare with a shorter
interval, run the default benchmark and a separate
`make benchmark-jobs QF_WORKER_IDLE_POLL=100ms` trial. Each run writes to
the same output path. Save each successful report before starting another
trial. Shorter intervals trade reduced idle wait for more database queries.

A second 30-job run at 100 ms worker idle polling measured acceptance at
54.696 ms p50 and 65.415 ms p95. Observed completion fell to 421.208 ms p50
and 580.863 ms p95, reductions of 50.5% and 39.9%. Each setting was measured
once. Database query volume was outside this comparison, so the worker
default remains 500 ms.
[100 ms raw samples](benchmarks/job-latency-m4-100ms.json)

## Market ingestion and point-in-time reads

Run `make benchmark-market` to measure five operations per case against
disposable PostgreSQL. The benchmark imports distinct batches of 100 and
1,000 synthetic daily bars, then measures observed as-of reads against
separately seeded manifests of those sizes. Each read returns the earlier
half of the manifest and checks that no future revision was returned.

Import throughput includes normalization, the PostgreSQL client subprocess,
transactional inserts, and outbox creation. Read timings include subprocess
startup, SQL, result decoding, and cutoff assertions. Fixture construction
and manifest setup are outside the timed sections. These measurements cover
the application storage path. Provider fetching and market feed parsing are
outside the workload.

The first Mac run completed the 100-row cases at 1,410 imported rows per
second and 60.1 ms per as-of read. The 1,000-row import hit the client
deadline during both the import case and as-of setup. The Docker adapter
now stages SQL larger than 128 KiB in a temporary file before running psql.
The 1,000-row cases need a rerun to verify the change against Docker.

## Release stabilization rerun

On macOS arm64 (Apple M4, Apple Clang 15 Release, simdjson 5.4.1,
scalar covariance), the repaired incremental build completed five trials
of each advanced quant fixture.

| Fixture | Median elapsed |
| --- | ---: |
| Four-asset constrained allocation | 8.863 ms |
| Five-year DCF with sensitivity grid | 0.013 ms |
| Native option pricing, all methods and process launch | 14.186 ms |

[Raw rerun](benchmarks/stage-12-advanced-quant-m4.json). This is a separate
fixture run. The older timing results above remain the original baseline.
No updated market throughput or query timing was collected because Docker
socket access was denied before PostgreSQL startup.

A separate C++-only smoke used 10 assets, 10,000 paths, 30 steps, seed 42
and three trials per mode. Serial rolling took 68.015 ms median and
four-worker rolling took 18.163 ms (550,564 paths/s, 1.59 MiB peak RSS).
The four-worker run was **3.74× faster than serial C++ rolling** in this
rerun. The allocating serial comparator took 78.483 ms median. The earlier
**1.67×** result compares the previous four-worker C++ median (19.5 ms)
with the previous NumPy median (32.6 ms) on the 10-asset workload.
[Raw C++ smoke](benchmarks/stage-12-simulation-m4.json). NumPy was outside
this rerun.

### Mac market rerun after bulk SQL staging

All four cases passed on Apple M4, macOS arm64, with disposable Docker
PostgreSQL and five operations per case. The first run and its timeout
remain recorded above.

| Rows | Import time/op | Import throughput | Observed as-of time/op |
| ---: | ---: | ---: | ---: |
| 100 | 58.642 ms | 1,705 rows/s | 51.332 ms |
| 1,000 | 172.847 ms | 5,785 rows/s | 114.941 ms |
