.PHONY: doctor bootstrap check test engine api test-integration demo demo-risk benchmark worker market ledger demo-ledger

export GOTOOLCHAIN := local
export GOPROXY := off
export GOSUMDB := off
export GOCACHE := $(CURDIR)/build/go-cache

doctor:
	@missing=0; for tool in go gofmt cmake ctest clang++ python3 curl; do \
		command -v "$$tool" || { echo "Missing $$tool" >&2; missing=1; }; \
	done; exit $$missing
	@if [ "$${QF_NATIVE_DB:-0}" = 1 ]; then command -v psql; else docker compose version && docker info --format '{{.ServerVersion}}'; fi

bootstrap:
	bash scripts/bootstrap.sh

check:
	@test -z "$$(gofmt -l backend)" || { gofmt -l backend; exit 1; }
	cd backend && go vet ./...
	@for script in scripts/*.sh; do bash -n "$$script" || exit 1; done
	@if [ "$${QF_NATIVE_DB:-0}" != 1 ]; then docker compose config -q; fi

engine:
	cmake -S engine -B build/engine $(CMAKE_ARGS)
	cmake --build build/engine

api:
	mkdir -p build
	cd backend && go build -o ../build/quantforge-api ./cmd/api

test: engine
	ctest --test-dir build/engine --output-on-failure
	cd backend && QF_TEST_ENGINE="$(CURDIR)/build/engine/quantforge-engine" go test ./... && QF_TEST_ENGINE="$(CURDIR)/build/engine/quantforge-engine" go test -race ./...
	QF_TEST_ENGINE="$(CURDIR)/build/engine/quantforge-engine" PYTHONPATH=research .venv/bin/python -m unittest discover -s research/tests -v

test-integration:
	bash scripts/test-db.sh

worker:
	mkdir -p build
	cd backend && go build -o ../build/quantforge-worker ./cmd/worker

demo: engine api worker
	bash scripts/smoke.sh
	bash scripts/test-db.sh --demo

demo-risk: engine
	build/engine/quantforge-engine risk --input testdata/risk/one-asset.json --output build/risk-report.json
	@echo "Risk report written to build/risk-report.json"

BENCHMARK_PYTHON ?= python3
BENCHMARK_ARGS ?=

benchmark:
	cmake -S engine -B build/benchmark -DCMAKE_BUILD_TYPE=Release $(CMAKE_ARGS)
	cmake --build build/benchmark --target quantforge-simulation-benchmark
	"$(BENCHMARK_PYTHON)" engine/benchmarks/benchmark.py --engine build/benchmark/quantforge-simulation-benchmark --output build/simulation-benchmark.json $(BENCHMARK_ARGS)
	@echo "Benchmark data written to build/simulation-benchmark.json"

market:
	mkdir -p build
	cd backend && go build -o ../build/quantforge-market ./cmd/market


ledger:
	mkdir -p build
	cd backend && go build -o ../build/quantforge-ledger ./cmd/ledger

demo-ledger: ledger
	build/quantforge-ledger replay testdata/ledger/portfolio.json

.PHONY: backtest demo-backtest
backtest:
	mkdir -p build
	cd backend && go build -o ../build/quantforge-backtest ./cmd/backtest

demo-backtest: backtest
	build/quantforge-backtest run testdata/golden/replay.json momentum > build/backtest-report.json
	build/quantforge-backtest walk testdata/golden/replay.json > build/walk-forward-report.json
	@echo "Backtest reports written to build/backtest-report.json and build/walk-forward-report.json"

.PHONY: research demo-research eval-research
research:
	mkdir -p build
	cd backend && go build -o ../build/quantforge-research ./cmd/research

demo-research: research
	build/quantforge-research run testdata/intelligence/request.json > build/research-receipt.json
	@echo "Research receipt written to build/research-receipt.json"

eval-research:
	PYTHONPATH=research .venv/bin/python -m intelligence.evaluation testdata/intelligence/evaluation.json

.PHONY: scenario demo-scenario
scenario:
	mkdir -p build
	cd backend && go build -o ../build/quantforge-scenario ./cmd/scenario

demo-scenario: engine scenario
	build/quantforge-scenario demo testdata/scenario/issuer.xml testdata/scenario/baseline.json > build/scenario-receipt.json
	@echo "Scenario receipt written to build/scenario-receipt.json"

.PHONY: demo-quant benchmark-quant
demo-quant: engine
	PYTHONPATH=research .venv/bin/python -m quant.tool allocate testdata/quant/allocation.json > build/allocation-report.json
	PYTHONPATH=research .venv/bin/python -m quant.tool dcf testdata/quant/dcf.json > build/dcf-report.json
	build/engine/quantforge-engine option testdata/quant/option.json > build/option-report.json
	@echo "Quant reports written to build/"

benchmark-quant:
	cmake -S engine -B build/benchmark -DCMAKE_BUILD_TYPE=Release $(CMAKE_ARGS)
	cmake --build build/benchmark --target quantforge-engine
	PYTHONPATH=research .venv/bin/python -m quant.benchmark build/benchmark/quantforge-engine > build/advanced-quant-benchmark.json
	@echo "Quant benchmark written to build/advanced-quant-benchmark.json"

.PHONY: qfctl dashboard-data dashboard
qfctl: market backtest research
	cd backend && go build -o ../build/qfctl ./cmd/qfctl

dashboard-data: demo-backtest demo-research demo-scenario benchmark-quant ledger
	build/quantforge-ledger replay testdata/ledger/portfolio.json > build/dashboard-portfolio.json
	.venv/bin/python scripts/dashboard-data.py

dashboard: dashboard-data api
	build/quantforge-api -dashboard frontend -reports build

.PHONY: test-dashboard
test-dashboard: dashboard-data
	cd backend && QF_TEST_DASHBOARD_ROOT="$(CURDIR)" go test ./internal/api -run '^TestGeneratedDashboard$$' -count=1

.PHONY: test-recovery
test-recovery: engine api worker
	bash scripts/test-db.sh --worker-crash

.PHONY: test-sanitizers
test-sanitizers:
	cmake -S engine -B build/sanitizers $(CMAKE_ARGS) -DCMAKE_BUILD_TYPE=Debug -DQF_SANITIZERS=ON
	cmake --build build/sanitizers
	ctest --test-dir build/sanitizers --output-on-failure

.PHONY: benchmark-api
benchmark-api:
	cd backend && go test ./internal/api -run '^$$' -bench '^BenchmarkAPIHandler$$' -benchtime=2000x -count=5

.PHONY: benchmark-jobs
benchmark-jobs: engine api worker
	bash scripts/test-db.sh --benchmark

.PHONY: test-database-outage
test-database-outage: engine api worker
	bash scripts/test-db.sh --database-outage

.PHONY: test-ollama
test-ollama:
	PYTHONPATH=research .venv/bin/python scripts/smoke-ollama.py

.PHONY: benchmark-market
benchmark-market:
	bash scripts/test-db.sh --benchmark-market
