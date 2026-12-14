# Large market import transport

The Mac run passed 100 rows and hit the client deadline at 1,000 rows.
Use a staged SQL file for large queries in Docker mode to bypass interactive
exec stdin for bulk requests. Retain the existing query and statement
deadlines, use a private temporary file, and clean up the disposable remote
file even on failure. Keep native and small-query behavior.
Verify command selection and cleanup using a fake Docker CLI. The real
1,000-row benchmark is the acceptance check for the observed timeout.
