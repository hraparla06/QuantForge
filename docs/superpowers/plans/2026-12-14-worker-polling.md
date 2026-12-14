# Worker polling comparison

- Preserve the measured 30-job report in the benchmark documentation.
- Give the worker a bounded idle poll interval while retaining the current
  default and the fixed delay after errors. Expose the option to the job
  benchmark harness and record it in every new report.
- Check invalid interval handling before storage initialization. Verify the
  benchmark client records the interval and run the Go and Python suites.
- Compare the default and shorter intervals using fresh disposable databases.
  Report measured results only for completed runs.
