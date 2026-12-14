# Market database benchmarks

- Build synthetic batches of 100 and 1,000 daily revisions. Benchmark fresh
  imports through the actual market store and report rows per second.
- Pin each catalog and benchmark an observed as-of query with a midpoint
  cutoff. Assert that every returned row predates the cutoff and that the
  expected number of rows is returned.
- Route the benchmark through disposable PostgreSQL after the market
  migration. Add a local fixture test and a short CI run. Record the command
  and what the measurements include.
