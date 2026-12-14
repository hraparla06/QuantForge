# Evidence-linked risk scenarios

`make demo-scenario` normalizes two synthetic issuer releases, records the
original and revised research thesis, confirms the fixture's explicit
hypothesis, runs both simulations, and writes a receipt to
`build/scenario-receipt.json`. Read its paired report with:

```sh
build/quantforge-scenario show REPORT_SHA256
```

The report identifies the exact research result, source evidence, thesis,
cutoff, baseline, hypothesis author, C++ artifacts, and native engine. Its
risk fields are horizon loss VaR and expected shortfall differences at 95%
confidence. Exposure fields include starting weights and ratios of expected
horizon asset values, conditional on the input model. Asset contributions are
initial annualized volatility components from the input covariance. They
remain unchanged by a drift-only stress.

| Verified evidence | Allowed stress assumption |
| --- | --- |
| Guidance | A locally authored signed change to the cited instrument's annual drift |
| Earnings | Same bounded drift hypothesis |
| Margin | Same bounded drift hypothesis |
| Other events | No scheduled stress mapping |

The limit is 500 basis points in either direction. The analyst selects and
confirms the sign and size. Quotations, reported percentages and model
opinions do not determine the stress magnitude or direction. Evidence
recorded after the research cutoff, failed model fallbacks and unverified
claims cannot authorize a scenario.

Both runs share weights, covariance, the same executable digest and Philox
seed, horizon and sample size. The paired report includes a conservative
estimated upper bound on the standard error of the difference in terminal
means, computed as the sum of the two marginal estimated standard errors.
This is distinct from a confidence interval for the empirical VaR or ES
difference. All outcomes are conditional on the hypothetical GBM inputs.

## Local and durable commands

```sh
build/quantforge-scenario -author local -shock-bps -250 -confirm execute RESEARCH_REPORT_SHA256 testdata/scenario/baseline.json
build/quantforge-scenario -author local -shock-bps -250 -confirm enqueue RESEARCH_REPORT_SHA256 testdata/scenario/baseline.json
build/quantforge-scenario collect SCENARIO_ID
```

`execute` runs the pair locally and archives both raw outputs.
`enqueue` requires PostgreSQL migration 0006 and writes both jobs in one
transaction. The queue key includes the confirmed manifest and pinned
engine build. Workers launched with that binary can retry expired leases.
A worker using different bytes reports an engine mismatch rather than
publishing a mixed-engine comparison. `collect` verifies artifact hashes and
the native result contracts and publishes a single immutable report when
both jobs have succeeded. Use the same runtime artifact directory as the
Go worker and the same research artifact directory as the research CLI.

## Opt-in market watchlist

```sh
build/quantforge-scenario watch synthetic:abc
build/quantforge-scenario events synthetic:abc
build/quantforge-scenario analyze MARKET_EVENT_ID 2024-03-05T16:00:00Z
build/quantforge-scenario unwatch synthetic:abc
```

The database watchlist exposes issuer news and financial facts delivered
to the existing internal research inbox since enrollment. Analysis consumes
delivered issuer text or supported accession-linked SEC facts available by the
observed cutoff. It records a deduplicated receipt per event, cutoff and
prior report. Concurrent local analyzers sharing the artifact root receive
a lock error and can retry. If a process stops before publishing its
receipt, the next attempt can repeat that computation. Local analysis and
watchlist events have no external notification channel or automatic trading
effect. A separate confirmed command schedules any eligible stress.

The offline fixture and Go tests verify research revision linkage, failed
worker retry, rejected evidence and same-seed native results. The disposable
PostgreSQL integration harness covers ingestion, outbox delivery, watchlist,
deduplicated analysis, duplicate enqueue, stale-worker fencing and real
native publication. It requires Docker or native PostgreSQL and the usual
bootstrap and engine build.
