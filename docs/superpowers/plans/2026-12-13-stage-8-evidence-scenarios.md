# Evidence-linked risk scenarios

## Scenario checkpoint

- Read only hash-verified research reports with verified cited events. Require an explicit author and signed shock confirmation. Record event/citation identity, research and thesis IDs, immutable baseline and the hypothesis.
- Allow bounded drift stresses for guidance, earnings and margin only. Keep weights, covariance, path count, horizon, seed, and the native model fixed. A stressed drift is a user assumption, without a causal claim about the release.
- Execute both requests with the same native binary and seed. Report Delta VaR/ES, initial and expected scenario exposure, model volatility contributions and finite-sample limitations. Persist exact result hashes.

## Integration checkpoint

- Atomically enqueue the pair into the existing PostgreSQL job queue. Use stable scenario hash idempotency and the existing worker and lease recovery. Add an opt-in local watchlist for market events and an explicit inbox-to-research command.
- Build a synthetic fixture demo through normalized issuer evidence, archived research, confirmed stress and real native calculations. Exercise duplicate input, evidence rejection, revisions, and retry. Add gated PostgreSQL integration for the actual inbox and queue.
- Run checks and prepare two descriptive commits.
