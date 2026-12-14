package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/ledger"
	"github.com/hraparla06/QuantForge/backend/internal/portfolio"
	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
)

func read(path string, destination any) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return err
	}
	if len(data) > limit {
		return errors.New("ledger input exceeds 1 MiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(destination); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("unexpected data after ledger input")
	}
	return nil
}

type replayed struct {
	Projection portfolio.Projection `json:"projection"`
	Journal    []ledger.Record      `json:"journal"`
}

func replay(path string) (replayed, error) {
	var events []ledger.Event
	if err := read(path, &events); err != nil {
		return replayed{}, err
	}
	if len(events) == 0 || len(events) > portfolio.MaxEntries {
		return replayed{}, ledger.ErrLimit
	}
	var state ledger.State
	var previous *ledger.Entry
	journal := make([]ledger.Record, 0, len(events))
	for i, event := range events {
		next, entry, err := ledger.Apply(state, event, previous)
		if err != nil {
			return replayed{}, fmt.Errorf("event %d: %w", i+1, err)
		}
		state, previous = next, &entry
		journal = append(journal, ledger.Record{Sequence: int64(i) + 1, ExternalID: event.ID, Entry: entry})
	}
	if err := ledger.Reconcile(journal, state); err != nil {
		return replayed{}, err
	}
	return replayed{Projection: portfolio.Projection{Version: int64(len(journal)), State: state}, Journal: journal}, nil
}

func run(ctx context.Context, args []string) (any, error) {
	store := portfolio.Store{SQL: scheduler.NewPostgres()}
	switch {
	case len(args) == 2 && args[0] == "replay":
		return replay(args[1])
	case len(args) == 4 && args[0] == "post":
		var event ledger.Event
		if err := read(args[3], &event); err != nil {
			return nil, err
		}
		return store.Post(ctx, portfolio.Book{Scope: args[1], ID: args[2]}, event)
	case len(args) == 3 && args[0] == "verify":
		return store.Verify(ctx, portfolio.Book{Scope: args[1], ID: args[2]})
	default:
		return nil, errors.New("expected replay FIXTURE, post SCOPE BOOK EVENT or verify SCOPE BOOK")
	}
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := run(ctx, os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	if err = json.NewEncoder(os.Stdout).Encode(result); err != nil {
		log.Fatal(err)
	}
}
