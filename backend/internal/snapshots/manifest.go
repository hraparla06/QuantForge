package snapshots

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/marketdata"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

type Manifest struct {
	Version     int      `json:"version"`
	Instrument  string   `json:"instrument"`
	RevisionIDs []string `json:"revision_ids"`
}

type Catalog struct {
	Store     marketdata.Store
	Artifacts *storage.Artifacts
}

func (c Catalog) Pin(ctx context.Context, instrument string) (string, error) {
	ids, err := c.Store.IDs(ctx, instrument)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(Manifest{Version: 1, Instrument: instrument, RevisionIDs: ids})
	if err != nil {
		return "", err
	}
	hash, err := c.Artifacts.Put(data)
	if err != nil {
		return "", err
	}
	if err = c.Store.RegisterSnapshot(ctx, hash, len(ids)); err != nil {
		return "", err
	}
	return hash, nil
}

func (c Catalog) AsOf(ctx context.Context, hash string, cutoff time.Time, mode marketdata.Availability) ([]marketdata.Revision, error) {
	data, err := c.Artifacts.Get(hash)
	if err != nil {
		return nil, err
	}
	var manifest Manifest
	if err = json.Unmarshal(data, &manifest); err != nil || manifest.Version != 1 || manifest.RevisionIDs == nil {
		return nil, errors.New("invalid snapshot manifest")
	}
	if err = c.Store.CheckSnapshot(ctx, hash, manifest.Instrument, manifest.RevisionIDs); err != nil {
		return nil, err
	}
	return c.Store.AsOf(ctx, manifest.Instrument, manifest.RevisionIDs, cutoff, mode)
}
