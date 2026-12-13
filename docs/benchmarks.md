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
