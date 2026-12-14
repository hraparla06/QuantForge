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
	agent := flags.String("agent", "", "provider User-Agent containing a contact email")
	pages := flags.Int("sec-pages", 0, "maximum additional submissions pages (0–4)")
	excerpts := flags.Bool("rss-excerpts", false, "retain excerpts only when licensed")
	calendar := flags.String("calendar", "XNYS", "calendar for external records")
	currency := flags.String("currency", "USD", "currency for external records")
	if err := flags.Parse(args); err != nil {
		return nil, err
	}
	args = flags.Args()
	if len(args) == 0 {
		return nil, errors.New("expected inspect-csv, import-csv, import-sec, fetch-sec, import-rss, fetch-rss, pin, asof or dispatch")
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
	case (args[0] == "import-sec" && len(args) == 6) || (args[0] == "fetch-sec" && len(args) == 5):
		request := ingestion.SECRequest{CIK: args[1], Taxonomy: args[2], Tag: args[3], Unit: args[4],
			Calendar: *calendar, Currency: *currency}
		var raw []byte
		if args[0] == "import-sec" {
			raw, err = readFile(args[5])
		} else {
			var client *ingestion.Client
			client, err = ingestion.NewClient([]string{"data.sec.gov"}, *agent)
			if err == nil {
				raw, err = ingestion.FetchSEC(ctx, client, request, *pages)
			}
		}
		if err != nil {
			return nil, err
		}
		observed := time.Now().UTC().Truncate(time.Microsecond)
		count, err := ingestion.Archive(ctx, artifacts, store, raw, func(data []byte) ([]marketdata.Revision, error) {
			return ingestion.SEC(data, request, observed)
		})
		return map[string]int{"inserted": count}, err
	case (args[0] == "import-rss" || args[0] == "fetch-rss") && len(args) == 4:
		var raw []byte
		if args[0] == "import-rss" {
			raw, err = readFile(args[3])
		} else {
			var client *ingestion.Client
			client, err = ingestion.NewClient([]string{args[2]}, *agent)
			if err == nil {
				raw, err = client.Get(ctx, args[3])
			}
		}
		if err != nil {
			return nil, err
		}
		observed := time.Now().UTC().Truncate(time.Microsecond)
		instrument := marketdata.Instrument{ID: args[1], Currency: *currency, Calendar: *calendar}
		rows, parseErr := ingestion.RSS(raw, instrument, args[2], observed, *excerpts)
		envelope, err := ingestion.RSSArchive(raw, rows)
		if err != nil {
			return nil, err
		}
		count, err := ingestion.Archive(ctx, artifacts, store, envelope, func([]byte) ([]marketdata.Revision, error) {
			return rows, parseErr
		})
		return map[string]int{"inserted": count}, err
	case args[0] == "dispatch" && len(args) == 1:
		count := 0
		for count < 25 {
			event, err := store.ClaimEvent(ctx)
			if errors.Is(err, marketdata.ErrNoEvent) {
				break
			}
			if err != nil {
				return nil, err
			}
			if err = store.Deliver(ctx, event); err != nil {
				return nil, err
			}
			count++
		}
		return map[string]int{"delivered": count}, nil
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
