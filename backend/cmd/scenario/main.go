package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"os"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/compute"
	"github.com/hraparla06/QuantForge/backend/internal/research"
	"github.com/hraparla06/QuantForge/backend/internal/scenarios"
	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

func read(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, storage.MaxArtifact+1))
	if err == nil && len(data) > storage.MaxArtifact {
		return nil, errors.New("scenario input exceeds size limit")
	}
	return data, err
}

func baseline(path string) (scenarios.Baseline, error) {
	var result scenarios.Baseline
	raw, err := read(path)
	if err != nil {
		return result, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&result); err != nil {
		return result, err
	}
	if dec.Decode(new(any)) != io.EOF {
		return result, errors.New("unexpected data after baseline")
	}
	return result, nil
}

func run(ctx context.Context, args []string) (any, error) {
	flags := flag.NewFlagSet("scenario", flag.ContinueOnError)
	author := flags.String("author", "", "local hypothesis author")
	shock := flags.Int64("shock-bps", 0, "annual drift change in signed basis points")
	event := flags.Int("event", 0, "verified event index within the research report")
	confirm := flags.Bool("confirm", false, "explicitly confirm the hypothetical stress")
	previous := flags.String("previous", "", "previous research report hash")
	runtimeRoot := flags.String("runtime-artifacts", "build/artifacts", "shared PostgreSQL worker artifact directory")
	localRoot := flags.String("artifacts", "build/scenario-artifacts", "offline scenario artifact directory")
	researchRoot := flags.String("research-artifacts", "build/research-artifacts", "verified research artifact directory")
	python := flags.String("python", ".venv/bin/python", "Python interpreter")
	modules := flags.String("modules", "research", "Python module root")
	enginePath := flags.String("engine", "build/engine/quantforge-engine", "local native engine binary")
	if err := flags.Parse(args); err != nil {
		return nil, err
	}
	args = flags.Args()
	if len(args) == 0 {
		return nil, errors.New("expected demo, execute, enqueue, collect, show, analyze, watch, unwatch, or events")
	}
	researchFiles, err := storage.Open(*researchRoot)
	if err != nil {
		return nil, err
	}
	worker := research.Worker{Python: *python, ModuleRoot: *modules, Artifacts: researchFiles}
	local, err := storage.Open(*localRoot)
	if err != nil {
		return nil, err
	}
	db := scheduler.NewPostgres()
	service := scenarios.Store{SQL: db, Queue: db}
	switch {
	case args[0] == "demo" && len(args) == 3:
		raw, err := read(args[1])
		if err != nil {
			return nil, err
		}
		base, err := baseline(args[2])
		if err != nil {
			return nil, err
		}
		engine, err := compute.OpenEngine(*enginePath, 2)
		if err != nil {
			return nil, err
		}
		return scenarios.Fixture(ctx, raw, base, worker, engine, local)
	case args[0] == "show" && len(args) == 2:
		raw, err := local.Get(args[1])
		if err != nil {
			return nil, err
		}
		return json.RawMessage(raw), nil
	case args[0] == "analyze" && len(args) == 3:
		at, err := time.Parse(time.RFC3339Nano, args[2])
		if err != nil {
			return nil, err
		}
		return service.AnalyzeDelivered(ctx, worker, args[1], at, *previous)
	case (args[0] == "watch" || args[0] == "unwatch") && len(args) == 2:
		enabled := args[0] == "watch"
		err := service.Watch(ctx, args[1], enabled)
		return map[string]any{"instrument": args[1], "enabled": enabled}, err
	case args[0] == "events" && len(args) <= 2:
		instrument := ""
		if len(args) == 2 {
			instrument = args[1]
		}
		return service.WatchEvents(ctx, instrument)
	case (args[0] == "execute" || args[0] == "enqueue") && len(args) == 3:
		proof, err := research.LoadReport(researchFiles, args[1])
		if err != nil {
			return nil, err
		}
		base, err := baseline(args[2])
		if err != nil {
			return nil, err
		}
		plan, alternate, err := scenarios.Prepare(proof, base, scenarios.Assumption{
			Author: *author, Event: *event, DriftShockBPS: *shock, Confirmed: *confirm})
		if err != nil {
			return nil, err
		}
		if args[0] == "execute" {
			engine, err := compute.OpenEngine(*enginePath, 2)
			if err != nil {
				return nil, err
			}
			hash, _, err := scenarios.ExecuteLocal(ctx, plan, alternate, engine, local)
			return map[string]string{"report_sha256": hash, "scenario_id": plan.ID}, err
		}
		shared, err := storage.Open(*runtimeRoot)
		if err != nil {
			return nil, err
		}
		lock, err := shared.LockRuntime(false)
		if err != nil {
			return nil, err
		}
		defer lock.Close()
		engine, err := compute.OpenEngine(*enginePath, 2)
		if err != nil {
			return nil, err
		}
		plan, err = scenarios.BindEngine(plan, engine.ID())
		if err != nil {
			return nil, err
		}
		service.Artifacts = shared
		return service.Enqueue(ctx, plan, alternate)
	case args[0] == "collect" && len(args) == 2:
		shared, err := storage.Open(*runtimeRoot)
		if err != nil {
			return nil, err
		}
		lock, err := shared.LockRuntime(false)
		if err != nil {
			return nil, err
		}
		defer lock.Close()
		service.Artifacts = shared
		hash, report, err := service.Collect(ctx, args[1])
		return struct {
			Hash   string           `json:"report_sha256"`
			Report scenarios.Report `json:"report"`
		}{hash, report}, err
	default:
		return nil, errors.New("invalid scenario command")
	}
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 110*time.Second)
	defer cancel()
	value, err := run(ctx, os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	if err = json.NewEncoder(os.Stdout).Encode(value); err != nil {
		log.Fatal(err)
	}
}
