package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"os"
	"strings"
	"time"

	researcher "github.com/hraparla06/QuantForge/backend/internal/research"
	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

func read(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, researcher.MaxRequest+1))
	if err == nil && len(data) > researcher.MaxRequest {
		return nil, errors.New("research input exceeds 2 MiB")
	}
	return data, err
}

func run(ctx context.Context, args []string) (any, error) {
	flags := flag.NewFlagSet("research", flag.ContinueOnError)
	python := flags.String("python", ".venv/bin/python", "Python interpreter")
	moduleRoot := flags.String("modules", "research", "Python package root")
	root := flags.String("artifacts", "build/research-artifacts", "research record directory")
	previous := flags.String("previous", "", "prior stored report SHA-256")
	limit := flags.Int("limit", 8, "PostgreSQL search result cap")
	if err := flags.Parse(args); err != nil {
		return nil, err
	}
	args = flags.Args()
	if len(args) < 2 {
		return nil, errors.New("expected run REQUEST, show SHA256, index REQUEST, or search SNAPSHOT INSTRUMENT AT QUERY")
	}
	artifacts, err := storage.Open(*root)
	if err != nil {
		return nil, err
	}
	worker := researcher.Worker{Python: *python, ModuleRoot: *moduleRoot, Artifacts: artifacts}
	search := researcher.Search{SQL: scheduler.NewPostgres()}
	switch {
	case args[0] == "run" && len(args) == 2:
		input, err := read(args[1])
		if err != nil {
			return nil, err
		}
		return worker.Run(ctx, input, *previous)
	case args[0] == "show" && len(args) == 2:
		output, err := artifacts.Get(strings.TrimPrefix(args[1], "@"))
		if err != nil {
			return nil, err
		}
		if !json.Valid(output) {
			return nil, errors.New("stored research record is invalid JSON")
		}
		return json.RawMessage(output), nil
	case args[0] == "index" && len(args) == 2:
		input, err := read(args[1])
		if err != nil {
			return nil, err
		}
		batch, err := worker.Index(ctx, input)
		if err != nil {
			return nil, err
		}
		snapshot, err := search.Index(ctx, batch)
		return map[string]string{"snapshot_sha256": snapshot}, err
	case args[0] == "search" && len(args) == 5:
		at, err := time.Parse(time.RFC3339Nano, args[3])
		if err != nil {
			return nil, err
		}
		return search.Find(ctx, args[1], args[2], at, args[4], *limit)
	default:
		return nil, errors.New("invalid research command")
	}
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	result, err := run(ctx, os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	if err = json.NewEncoder(os.Stdout).Encode(result); err != nil {
		log.Fatal(err)
	}
}
