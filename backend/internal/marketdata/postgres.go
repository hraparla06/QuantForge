package marketdata

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
)

const MaxBatch = 1000
const MaxSnapshot = 1500

type SQL interface {
	Query(context.Context, string) ([]byte, error)
}

type Store struct{ SQL SQL }

func digestID(value string) bool {
	b, err := hex.DecodeString(value)
	return err == nil && len(b) == 32 && hex.EncodeToString(b) == value
}

func (s Store) Import(ctx context.Context, rawHash string, revisions []Revision) (int, error) {
	if !digestID(rawHash) || len(revisions) == 0 || len(revisions) > MaxBatch {
		return 0, errors.New("invalid batch size or raw artifact identity")
	}
	normalized := make([]Revision, 0, len(revisions))
	ids := make(map[string]bool)
	instruments := make(map[string]Instrument)
	for _, revision := range revisions {
		r, err := revision.Normalize()
		if err != nil {
			return 0, err
		}
		id := r.Instrument.ID
		if prior, ok := instruments[id]; ok && prior != r.Instrument {
			return 0, errors.New("conflicting instrument metadata")
		}
		instruments[id] = r.Instrument
		if !ids[r.ID] {
			ids[r.ID] = true
			normalized = append(normalized, r)
		}
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return 0, err
	}
	query := fmt.Sprintf(`WITH src AS MATERIALIZED (
			SELECT doc FROM jsonb_array_elements(%s::jsonb) AS source(doc)
		), registered AS (
			INSERT INTO quantforge.instruments AS i (id,currency,calendar)
			SELECT DISTINCT doc->'instrument'->>'id',doc->'instrument'->>'currency',doc->'instrument'->>'calendar'
			FROM src ORDER BY 1
			ON CONFLICT (id) DO UPDATE SET currency=CASE
				WHEN i.currency=EXCLUDED.currency AND i.calendar=EXCLUDED.calendar THEN i.currency END
			RETURNING id
		), novel AS (
			INSERT INTO quantforge.market_revisions
				(id,instrument,provider,provider_revision,kind,series,effective,published,known,raw_hash,document)
			SELECT doc->>'id', r.id,doc->>'provider',doc->>'provider_revision',doc->>'kind',doc->>'series',
				(doc->>'effective')::date,(doc->>'published')::timestamptz,(doc->>'known')::timestamptz,%s,doc
			FROM src JOIN registered r ON r.id=doc->'instrument'->>'id'
			ORDER BY doc->>'id' ON CONFLICT (id) DO NOTHING RETURNING id
		), accepted AS (
			INSERT INTO quantforge.market_imports(raw_hash,outcome)
			VALUES (%s,'accepted') ON CONFLICT DO NOTHING
		), events AS (
			INSERT INTO quantforge.market_outbox(event_id) SELECT id FROM novel RETURNING event_id
		) SELECT count(*) FROM events`, scheduler.SQLText(string(data)), scheduler.SQLText(rawHash), scheduler.SQLText(rawHash))
	output, err := s.SQL.Query(ctx, query)
	if err != nil {
		return 0, err
	}
	var count int
	err = json.Unmarshal(output, &count)
	return count, err
}

func (s Store) StageImport(ctx context.Context, rawHash string) error {
	return s.recordImport(ctx, rawHash, "staged")
}

func (s Store) Quarantine(ctx context.Context, rawHash string) error {
	return s.recordImport(ctx, rawHash, "quarantined")
}

func (s Store) recordImport(ctx context.Context, rawHash, outcome string) error {
	if !digestID(rawHash) {
		return errors.New("invalid raw artifact identity")
	}
	_, err := s.SQL.Query(ctx, "INSERT INTO quantforge.market_imports(raw_hash,outcome) VALUES ("+
		scheduler.SQLText(rawHash)+","+scheduler.SQLText(outcome)+") ON CONFLICT DO NOTHING")
	return err
}

func (s Store) IDs(ctx context.Context, instrument string) ([]string, error) {
	if !identifier.MatchString(instrument) {
		return nil, errors.New("invalid instrument identifier")
	}
	data, err := s.SQL.Query(ctx, "SELECT COALESCE(json_agg(id ORDER BY id),'[]') FROM (SELECT id FROM quantforge.market_revisions WHERE instrument="+
		scheduler.SQLText(instrument)+" ORDER BY id LIMIT 1501) selected")
	if err != nil {
		return nil, err
	}
	var ids []string
	if err := json.Unmarshal(data, &ids); err != nil {
		return nil, err
	}
	if len(ids) > MaxSnapshot {
		return nil, errors.New("snapshot exceeds 1500 revisions")
	}
	return ids, nil
}

func (s Store) RegisterSnapshot(ctx context.Context, hash string, count int) error {
	if !digestID(hash) || count < 0 || count > MaxSnapshot {
		return errors.New("invalid snapshot identity")
	}
	_, err := s.SQL.Query(ctx, fmt.Sprintf("INSERT INTO quantforge.market_snapshots(manifest_hash,revised_count) VALUES (%s,%d) ON CONFLICT DO NOTHING",
		scheduler.SQLText(hash), count))
	return err
}

func (s Store) CheckSnapshot(ctx context.Context, hash, instrument string, ids []string) error {
	if !digestID(hash) || !identifier.MatchString(instrument) || len(ids) > MaxSnapshot {
		return errors.New("invalid snapshot identity")
	}
	data, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	output, err := s.SQL.Query(ctx, fmt.Sprintf(`SELECT EXISTS (
        SELECT 1 FROM quantforge.market_snapshots
        WHERE manifest_hash=%s AND revised_count=%d AND revised_count=(
            SELECT count(DISTINCT r.id) FROM quantforge.market_revisions r
            JOIN jsonb_array_elements_text(%s::jsonb) AS member(id) ON member.id=r.id
            WHERE instrument=%s
        )
    )`, scheduler.SQLText(hash), len(ids), scheduler.SQLText(string(data)), scheduler.SQLText(instrument)))
	if err != nil {
		return err
	}
	if string(output) != "t" {
		return errors.New("snapshot is not registered or has missing members")
	}
	return nil
}

// AsOf returns the latest eligible release for each provider series and
// effective date, restricted to the immutable manifest membership.
func asOfSQL(instrument string, ids []string, cutoff time.Time, mode Availability) (string, error) {
	if !identifier.MatchString(instrument) || len(ids) > MaxSnapshot || cutoff.IsZero() ||
		(mode != Public && mode != Observed) {
		return "", errors.New("invalid point-in-time query")
	}
	for _, id := range ids {
		if !digestID(id) {
			return "", errors.New("invalid manifest entry")
		}
	}
	if len(ids) == 0 {
		return "SELECT '[]'::json", nil
	}
	members, err := json.Marshal(ids)
	if err != nil {
		return "", err
	}
	at := scheduler.SQLText(cutoff.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)) + "::timestamptz"
	condition := ""
	if mode == Observed {
		condition = " AND r.known<=" + at
	}
	return fmt.Sprintf(`SELECT COALESCE(json_agg(document ORDER BY id),'[]') FROM (
		SELECT DISTINCT ON (provider,kind,series,effective) r.id,
        document || jsonb_build_object('ingested',r.ingested,'raw_hash',r.raw_hash) AS document
        FROM quantforge.market_revisions r
		JOIN jsonb_array_elements_text(%s::jsonb) AS member(id) ON member.id=r.id
		WHERE r.instrument=%s AND r.published<=%s%s
		ORDER BY provider,kind,series,effective,published DESC,r.id DESC
	) selected`, scheduler.SQLText(string(members)), scheduler.SQLText(instrument), at, condition), nil
}

func (s Store) AsOf(ctx context.Context, instrument string, ids []string, cutoff time.Time, mode Availability) ([]Revision, error) {
	query, err := asOfSQL(instrument, ids, cutoff, mode)
	if err != nil {
		return nil, err
	}
	output, err := s.SQL.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	var revisions []Revision
	err = json.Unmarshal(output, &revisions)
	return revisions, err
}
