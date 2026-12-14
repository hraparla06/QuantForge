package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/ingestion"
	"github.com/hraparla06/QuantForge/backend/internal/marketdata"
	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
	"github.com/hraparla06/QuantForge/backend/internal/snapshots"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

func readFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, storage.MaxArtifact+1))
	if err == nil && len(data) > storage.MaxArtifact {
		err = errors.New("input exceeds artifact limit")
	}
	return data, err
}

func run(ctx context.Context, args []string) (any, error) {
	flags := flag.NewFlagSet("market", flag.ContinueOnError)
	root := flags.String("artifacts", "build/artifacts", "local artifact root")
	if err := flags.Parse(args); err != nil {
		return nil, err
	}
	args = flags.Args()
	if len(args) == 0 {
		return nil, errors.New("expected inspect-csv, import-csv, pin or asof")
	}
	if args[0] == "inspect-csv" && len(args) == 2 {
		raw, err := readFile(args[1])
		if err != nil {
			return nil, err
		}
		return ingestion.CSV(bytes.NewReader(raw))
	}
	artifacts, err := storage.Open(*root)
	if err != nil {
		return nil, err
	}
	lock, err := artifacts.LockRuntime(false)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	store := marketdata.Store{SQL: scheduler.NewPostgres()}
	catalog := snapshots.Catalog{Store: store, Artifacts: artifacts}
	switch {
	case args[0] == "import-csv" && len(args) == 2:
		raw, err := readFile(args[1])
		if err != nil {
			return nil, err
		}
		count, err := ingestion.Archive(ctx, artifacts, store, raw, func(data []byte) ([]marketdata.Revision, error) {
			return ingestion.CSV(bytes.NewReader(data))
		})
		return map[string]int{"inserted": count}, err
	case args[0] == "pin" && len(args) == 2:
		hash, err := catalog.Pin(ctx, args[1])
		return map[string]string{"snapshot": hash}, err
	case args[0] == "asof" && len(args) == 4:
		cutoff, err := time.Parse(time.RFC3339Nano, args[2])
		if err != nil {
			return nil, err
		}
		return catalog.AsOf(ctx, args[1], cutoff, marketdata.Availability(args[3]))
	default:
		return nil, fmt.Errorf("invalid market command %q", args[0])
	}
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	value, err := run(ctx, os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	if err = json.NewEncoder(os.Stdout).Encode(value); err != nil {
		log.Fatal(err)
	}
}
