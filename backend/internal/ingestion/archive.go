package ingestion

import (
	"context"
	"errors"

	"github.com/hraparla06/QuantForge/backend/internal/marketdata"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

// Archive keeps permitted input bytes and atomically submits valid normalized
// rows. Invalid batches leave a reference in the quarantine catalog.
func Archive(ctx context.Context, artifacts *storage.Artifacts, store marketdata.Store,
	raw []byte, parse func([]byte) ([]marketdata.Revision, error)) (int, error) {
	hash, err := artifacts.Put(raw)
	if err != nil {
		return 0, err
	}
	if err = store.StageImport(ctx, hash); err != nil {
		return 0, err
	}
	rows, err := parse(raw)
	if err != nil {
		return 0, errors.Join(err, store.Quarantine(ctx, hash))
	}
	return store.Import(ctx, hash, rows)
}
