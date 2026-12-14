# Historical replay

The replay engine consumes explicit dated exchange sessions and an immutable
dataset of opening quotes, close publications, factor observations, and known
corporate actions. It orders events by availability, with stable IDs resolving
ties within a priority. At the same instant, it receives publications, applies
splits then dividends, executes eligible opening orders, and takes close
decisions. A close signal can first trade at a later session open.

The engine passes cloned price and factor views to deterministic strategies.
A revised fact can change a later view only after its availability time.
The factor view keeps the latest effective period available for each
instrument and factor. A later revision to an older period cannot displace
a newer period. The initial deposit and every fill, split, or dividend pass
through a run-local fixed-point ledger and reconcile at the end.

The prototype trades whole shares at the opening quote plus adverse slippage,
sells before buying, and caps buys at available cash after fees. A configurable
participation limit uses the most recent available previous-session volume.
Absent quotes or unknown prior volume defer the order to a later open. A
partially sized order expires after its eligible attempt. A later signal
supersedes unresolved orders. Idle assets with absent closing marks retain
the most recent known price and are labeled stale.

Splits affect holdings and adjust the already-known historical price and
volume view into current units. Use raw source prices. Dividends are explicit
cash amounts per share held before fills on the configured payment session.
The model has no separate entitlement or settlement tracking. Unsupported
fractional split results fail through the ledger. An action whose availability
is later than its configured open is rejected.
