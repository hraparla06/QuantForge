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

The prototype sizes whole-share orders against observable opening marks and executes at the opening quote plus adverse slippage. A zero target can also liquidate exact fractional holdings created by a split. It
sells before buying, and caps buys at available cash after fees. A configurable
participation limit uses the most recent available previous-session volume.
Absent quotes or unknown prior volume defer the order to a later open. A
partially sized order expires after its eligible attempt. A later signal
supersedes unresolved orders. Idle assets with absent closing marks retain
the most recent known price and are labeled stale.

Splits affect holdings and adjust historical prices, historical volume and per-share book values into current share units. A per-share fact is assumed to use the share units in effect for its recorded fiscal date. A delayed pre-split bar is adjusted only when it becomes observable. Use raw source prices. Dividends are explicit
cash amounts per share held before fills on the configured payment session.
The model has no separate entitlement or settlement tracking. Unsupported
fractional split results fail through the ledger. An action whose availability
is later than its configured open is rejected.


## Strategies and evaluation

The four local rules are buy-and-hold, equal-weight rebalancing, trailing
price momentum, and value/quality ranking. Value combines observed book value
per share with the latest closing price. Quality uses net income divided by
assets from the same effective period. The combined factor ranks candidates
only when all required evidence is available. These deterministic rules
consume no model-generated signals.

The benchmark makes a single equal-weight buy-and-hold allocation attempt,
with the same execution costs, cash bounds, and liquidity rules as the tested
strategy. Partial fills may leave it underinvested. Reports include target
decisions, fills, journal postings, curve, ending cash and positions, net
total return, benchmark return, drawdown and traded notional relative to initial
capital.

Walk-forward folds report every candidate's train and validation return. A fold
selects on validation return, breaking ties by training return and then input
order. It freezes the selected strategy before starting the holdout. Each
partition starts with fresh cash and receives causal history for warm-up.
Holdout windows do not overlap. Prior history can inform a later fold once it
is in that fold's past.

## Offline demo

```sh
make demo-backtest
build/quantforge-backtest pin testdata/golden/replay.json
build/quantforge-backtest run @SNAPSHOT_HASH momentum
```

The demo writes `build/backtest-report.json` and `build/walk-forward-report.json`.
Pinned replay datasets store a canonical JSON artifact including explicit
opening quotes, closing observations, publication instants, and sessions.
The PostgreSQL market-data snapshot catalog uses a separate format. Its
daily bars do not establish when their opens were observable. The replay
does not infer opening availability from closing-bar ingestion. When
assembling a replay dataset, supply separately timestamped opening prices
and use public or observed availability consistently for publications.

The fixture uses synthetic inputs. Coverage is limited to the supplied
fixed universe. Delisting proceeds and historical universe membership are
not modeled. This exposes the backtest to survivorship bias if the input list
contains only surviving securities. Corporate-action entitlements, tax,
settlement, order-book dynamics and realistic auction capacity remain outside
this model.
