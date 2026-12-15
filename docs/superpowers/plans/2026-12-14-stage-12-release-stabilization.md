# Stage 12 implementation plan — stabilize the existing release

**Status** — Ready for review. Application and build changes start after this
plan is accepted. Follow test-first regression development and review each
checkpoint against the evidence below.

**Goal** — Establish a reproducible release baseline before expanding native
computation. Preserve the Go replay reference, Python research, JavaScript
dashboard, APIs, CLI, accounting semantics and existing benchmark evidence.

**Baseline** — Local `main` is at `c938073` (49 commits), 12 ahead of local
tracking ref `7865e7d`. The remote is `hraparla06/QuantForge`. The assessment
is an existing untracked document and was preserved. No later commits were
present. Prior evidence includes a passing fresh offline dashboard build,
scalar ASan/UBSan, Mac PostgreSQL integration and recovery drills, and durable
job measurements. The cached Release binary crashed on the option fixture
while a fresh Release build passed. The 100-row market cases passed, both
1,000-row cases timed out before the staged transport change, and the new
transport has a simulated CLI test. Fresh real Docker results, Eigen, TSan,
and successful live model generation remain unverified in this workspace.

**Scope and sources** — [Master plan](../../plans/master-plan.md),
[assessment](../../current-state-assessment.md),
[release checks](../../release-checks.md), [progress](../../progress.md),
[benchmark evidence](../../benchmarks.md) and [architecture decisions](../../adr/).
Reuse CMake/CTest, the existing Make targets, Go integration harness and Python
smoke tooling. Keep all checks local or on already configured CI. Keep existing
raw samples byte-for-byte and use new paths for evidence from this stage.

## 1. Diagnose the Release option crash

**Files to inspect** — `Makefile` (`benchmark-quant`, `dashboard-data`),
`engine/CMakeLists.txt`, `engine/src/{main,options_cli,options}.cpp`,
`research/quant/benchmark.py`, `testdata/quant/option.json`, existing
`build/benchmark/CMakeCache.txt` and generated compile/link metadata.
**Conditional edits** — `Makefile` or `engine/CMakeLists.txt` for a proven
build problem. Native option source only if a source fault is established.
Add the minimal reproducer to `engine/tests/` or
`research/tests/test_advanced.py` according to the failing boundary.

1. Before invoking a target that rebuilds the suspect binary, capture its
   digest, architecture, compiler/cache values, dependency resolution
   (`otool -L` on macOS or `ldd` on Linux), loaded dependency versions and
   direct option exit status. Preserve a copy and obtain a local debugger
   backtrace if the crash reproduces and debugger access is available.
2. Compare the suspect binary, an independently configured Release build,
   a Debug build, and an optimized ASan/UBSan build. Compare actual compile
   and link commands and library paths. Change one variable at a time.
   Compare direct CLI invocation with the Python benchmark launch and keep
   fixture hashes constant.
3. If a fault reproduces, first capture a failing regression. For a build
   regression, reproduce the configuration or invalid reuse in an isolated
   directory. For a numerical or memory error, use the smallest failing
   fixture under the relevant optimization level. Confirm red, fix the
   diagnosed boundary, and verify green. If the failure cannot be isolated,
   record the controls and remaining uncertainty instead of attributing it
   to stale artifacts solely from a successful clean build.

```sh
build/benchmark/quantforge-engine option testdata/quant/option.json
release_dir=$(mktemp -d "${TMPDIR:-/tmp}/qf-release.XXXXXX")
cmake -S engine -B "$release_dir" -DCMAKE_BUILD_TYPE=Release
cmake --build "$release_dir"
ctest --test-dir "$release_dir" --output-on-failure
"$release_dir/quantforge-engine" option testdata/quant/option.json
```

**Alternatives** — A clean rebuild is a reproducibility control. Recreate
incremental state when the evidence points to artifact reuse. Change link or
package configuration only if dependency comparison isolates the failure.
Sanitizers and a backtrace help distinguish an optimized source defect from
a build mismatch.

**Acceptance** — Record the controlled comparison, reproduction/fix or
unresolved outcome, and valid option JSON and dashboard reports from a clean
Release build. Verify the specific failing configuration after any fix.

## 2. Verify 1,000-row market operations

**Files** — `backend/internal/scheduler/postgres.go`,
`postgres_transport_test.go` in the same directory,
`backend/internal/marketdata/postgres_benchmark_test.go`,
`scripts/test-db.sh`, and `docs/benchmarks.md`.

- Run `make benchmark-market` with a disposable database. Save full output
  to a new dated evidence path. Record OS, hardware, database and client
  versions, dataset sizes, Docker/native transport, and raw results.
- If a timeout recurs, distinguish file staging, client invocation, server
  execution and result decode. Use the same fixture with a disposable native
  PostgreSQL database as a diagnostic comparator. Collect an execution plan
  separately from timed runs if the server is the slow boundary. Do not
  change timeout limits or batch size to conceal the original failure.
- For any transport fix, extend the existing fake CLI test first to reproduce
  the specific error or cleanup failure. Then verify against real PostgreSQL.

```sh
make benchmark-market
make test-integration
```

**Acceptance** — Five operations per case at 100 and 1,000 rows, with full
insert counts and midpoint observed reads of 50 and 500 eligible rows.
Validate existing integration assertions and cleanup. The previous 100-row
results and recorded timeout remain intact.

## 3. Verify numerical backends and sanitizers

**Files** — `engine/CMakeLists.txt`, `engine/tests/`, `Makefile`,
`.github/workflows/ci.yml`, `docs/release-checks.md`. Prefer command-line
configuration over adding permanent targets until a working toolchain is
identified.

```sh
make test CMAKE_ARGS=-DQF_REQUIRE_EIGEN=ON
make test-sanitizers CMAKE_ARGS=-DQF_REQUIRE_EIGEN=ON
tsan_dir=$(mktemp -d "${TMPDIR:-/tmp}/qf-tsan.XXXXXX")
cmake -S engine -B "$tsan_dir" -DCMAKE_BUILD_TYPE=Debug -DQF_SANITIZERS=OFF \
  '-DCMAKE_CXX_FLAGS=-fsanitize=thread -fno-omit-frame-pointer' \
  '-DCMAKE_EXE_LINKER_FLAGS=-fsanitize=thread'
cmake --build "$tsan_dir"
ctest --test-dir "$tsan_dir" --output-on-failure -R 'engine_(simulation|parallel)'
```

Run scalar verification in a separate fresh build with
`-DCMAKE_DISABLE_FIND_PACKAGE_Eigen3=ON`. Confirm the configure output
selects the intended backend. For ASan/UBSan, use the documented Homebrew
LLVM compiler override where the Apple runtime fails initialization.
For TSan, probe a minimal instrumented program first if the runtime fails
to start. Use an available compatible Clang or Linux CI as an alternative.
Keep TSan separate from ASan/UBSan.

**Acceptance** — Eigen actually executes with required configuration, scalar
remains usable, and fixture comparisons obey existing tolerances. Record
each sanitizer, compiler, architecture and test result independently. An
unsupported TSan runtime is a documented blocker, not a clean race result.

## 4. Check live local research and dependency rights

**Files** — `scripts/smoke-ollama.py`, `research/intelligence/providers.py`,
`research/tests/test_intelligence.py`, `docs/research.md`,
`docs/data-sources.md`. Create `docs/dependency-inventory.md` with component,
pinned or resolved version, artifact/source, license evidence, and distribution
conditions or open questions.

- Review `engine/CMakeLists.txt`, `compose.yaml`, `backend/go.mod`,
  `research/requirements.lock`, CI actions, model artifacts and fixture
  provenance. Distinguish shipped dependencies, local tools and optional
  NumPy/SciPy references. Verify upstream license texts before recording a
  conclusion. Record the missing project license as a decision for the owner.
- Exercise the existing synthetic fixture against installed local Ollama with
  the full digest of the permitted model. Keep the offline fixture evaluation
  separate and verify that unavailable or mismatched model input cannot count
  as live success. Record elapsed time, verified event and abstention counts,
  and resource usage only if measured. Avoid retaining private prompts or raw
  model output. No hosted inference or model download is required for the demo.

```sh
make eval-research
QF_OLLAMA_MODEL_DIGEST='replace-with-installed-full-digest' make test-ollama
```

**Acceptance** — Smoke output confirms the live provider path rather than
fallback, and unsupported claims remain gated by evidence verification.
Identify unavailable model/service access separately. Inventory every required
dependency and identify any unresolved license or redistribution decision.

## 5. Strengthen the release check and close the stage

**Files** — `docs/release-checks.md`, `docs/progress.md`,
`docs/benchmarks.md`, and new raw evidence under `docs/benchmarks/`.
Update `.github/workflows/ci.yml` or existing smoke tests only if a verified
coverage gap requires it. Update README quick-start or benchmark links only
if corrected by actual results. Preserve the visible architecture diagrams.

```sh
bash scripts/bootstrap.sh --no-db
make check QF_NATIVE_DB=1
make test
make test-dashboard
make eval-research
make test-integration
make test-recovery
make test-database-outage
make demo
```

Run the offline subset in a fresh checkout after dependency installation.
Exercise the real generated-report dashboard, then check normal browser
rendering and report navigation on loopback where available. Run durable
targets using disposable PostgreSQL. For any new automated check, first
show that a missing or invalid expected input fails. Reuse existing smoke
targets instead of introducing a second release harness.

**Acceptance** — Record fresh pass, fail, or blocked results per target and
environment. Review changed behavior for compatibility, numerical stability,
subprocess cleanup, fixture rights and preservation of existing evidence.
Potential checkpoints, once explicitly authorized for commit, are
(1) proven fixes and targeted regression coverage and
(2) release evidence, documentation and any CI check adjustments.
Keep both independently buildable and use descriptive commit messages without
stage numbers or attribution trailers. No commit or push is authorized here.
Present the plan and stop before execution.
