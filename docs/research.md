# Local evidence research

`make demo-research` runs the Go coordinator against a synthetic request and
writes a receipt to `build/research-receipt.json`. The receipt identifies the
immutable request and report, normalized document snapshot and thesis
revision. `make eval-research` runs the labeled offline evaluation.

```sh
make demo-research
build/quantforge-research show REPORT_SHA256
build/quantforge-research -previous REPORT_SHA256 run testdata/intelligence/request.json
make eval-research
```

The [worker request contract](../contracts/research-v1.json) accepts supplied
permissioned text and HTML, with document IDs, instrument, accession, source URL,
publication instant and first-known instant. The worker reads no external
documents. It normalizes visible HTML and inline XBRL text, omitting script and
hidden tags, then partitions the resulting text into readable lines. Citation
offsets count Unicode characters in that normalized text. The raw source and
normalized text have separate SHA-256 identities. Supply authorization and
provenance independently of the CLI.

Issuer, snapshot membership and observed cutoff constrain retrieval before ranking.
The offline provider ranks token overlap with deterministic tie-breaks.
The PostgreSQL route provides a separate searchable index for the same normalized
snapshot and requires migration 0005:

```sh
build/quantforge-research index testdata/intelligence/request.json
build/quantforge-research search SNAPSHOT_SHA256 SYN 2024-03-10T00:00:00Z 'revenue OR margin'
```

Search applies snapshot, issuer and time predicates before sorting results.
PostgreSQL search is exposed as its own command. The fixture worker uses its
embedded lexical retrieval even when a database is available. Local embeddings
and reranking are deferred until there is a broader evaluation corpus.

## Verification and thesis

The deterministic verifier supports explicit normalized statements such as
`Guidance revenue FY2024 changed from 100 to 120 USD million.` It checks the
full cited line, offset, event kind, period, old/new numbers and unit. Conflicting
eligible statements cause abstention. Fiscal labels in deterministic factor
facts assume calendar-year periods. The verifier omits factor facts dated
after their publication and retains accession and both time fields on citations.
It does not infer an unlabeled value, unit, amendment, or date. It can abstain
on normal filing prose and tables that do not match its supported forms.
The checks establish source support. They cannot establish whether the issuer
statement itself is true.

Ratios are computed with decimal arithmetic outside the language model.
Available factors include book-to-price, net income/assets, annual revenue
growth, price change and debt/assets. Missing or incompatible evidence leaves
a factor null. Bull and bear observations are labeled interpretations with
verified source references. A later thesis can link a stored prior thesis and
report changes in deterministic factor values. The module does not send trades,
schedule scenarios, or supply signals to the verified historical backtester.

## Optional Ollama

Ollama is optional. The bounded local path accepts the `qwen2.5:1.5b` tag and
requires the full installed digest. Confirm the model license and the digest
for the local artifact before opting in. The 1.5B Ollama package is listed at
986 MB, which is a download size and does not predict total runtime memory.
The worker uses a 4,096-token context and a fixed temperature, with no tool
interfaces. It calls only the loopback Ollama endpoint, bypasses proxies and
rejects redirects. It checks the digest before and after generation.

Set `provider` to `ollama` in the request and include `model` and
`model_digest`. A missing or changed model or invalid response falls back to
lexical extraction and records the reason. Structured model output is a
proposal. Only verified events enter the thesis. The original bounded model
response is labeled unverified in the recorded report. Read that report back
by hash when replaying an earlier result. Model regeneration can vary.

- [Ollama generate endpoint](https://docs.ollama.com/api/generate)
- [Ollama installed model digests](https://docs.ollama.com/api/tags)
- [Qwen2.5 1.5B package](https://ollama.com/library/qwen2.5:1.5b)

## Fixture baseline

The five labeled synthetic cases cover positive extraction, misleading dates,
injection, missing numbers and conflicting sources. The measured run had two
expected numeric claims, zero false positives, and complete recall, citation
support and abstention accuracy on this corpus. Median local fixture execution
was approximately 0.06 ms on the Mac. This measurement is for rule-based fixture
execution. No genuine Ollama inference or production-corpus accuracy is implied.

### Live smoke test

With Ollama running locally and the pinned model installed, run:

```sh
QF_OLLAMA_MODEL_DIGEST='full-lowercase-digest' make test-ollama
```

Replace the placeholder with the digest of the installed
`qwen2.5:1.5b` model. The target uses the synthetic fixture and requires a
response through the live provider. It fails if the worker falls back to
lexical extraction. The output summarizes elapsed time, verified event
count, and abstentions. A model may abstain and still pass the connectivity
test. Use `make eval-research` for labeled extraction and citation checks.
