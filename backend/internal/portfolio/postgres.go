package portfolio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/hraparla06/QuantForge/backend/internal/ledger"
	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
)

const MaxEntries = 10000

var (
	ErrConflict   = errors.New("external event ID already used for a different ledger event")
	ErrMissing    = errors.New("portfolio book does not exist")
	ErrConcurrent = errors.New("portfolio changed repeatedly; retry the same external event")
)

type SQL interface {
	Query(context.Context, string) ([]byte, error)
}

type Store struct{ SQL SQL }

type Book struct {
	Scope string
	ID    string
}

func (b Book) valid() bool {
	return (b.Scope == "portfolio" || b.Scope == "run") && ledger.ValidID(b.ID)
}

func (b Book) condition() string {
	return "scope=" + scheduler.SQLText(b.Scope) + " AND book=" + scheduler.SQLText(b.ID)
}

type Projection struct {
	Version int64        `json:"version"`
	State   ledger.State `json:"state"`
}

type current struct {
	Projection
	Last      *ledger.Entry  `json:"last"`
	Duplicate *ledger.Record `json:"duplicate"`
}

func (s Store) current(ctx context.Context, b Book, id string) (current, error) {
	sql := fmt.Sprintf(`SELECT json_build_object(
		'version',version,'state',state,
		'last',(SELECT entry FROM quantforge.ledger_journal WHERE %s AND sequence=b.version),
		'duplicate',(SELECT row_to_json(j) FROM
			(SELECT sequence,external_id,entry FROM quantforge.ledger_journal WHERE %s AND external_id=%s) j)
	) FROM quantforge.ledger_books b WHERE %s`, b.condition(), b.condition(), scheduler.SQLText(id), b.condition())
	out, err := s.SQL.Query(ctx, sql)
	if err != nil {
		return current{}, err
	}
	var result current
	if len(out) == 0 {
		return result, ErrMissing
	}
	err = json.Unmarshal(out, &result)
	return result, err
}

func (s Store) append(ctx context.Context, b Book, version int64, state ledger.State, entry ledger.Entry, create bool) (bool, error) {
	stateData, err := json.Marshal(state)
	if err != nil {
		return false, err
	}
	entryData, err := json.Marshal(entry)
	if err != nil {
		return false, err
	}
	stateSQL := scheduler.SQLText(string(stateData)) + "::jsonb"
	advance := fmt.Sprintf(`UPDATE quantforge.ledger_books SET version=version+1,state=%s
        WHERE %s AND version=%d RETURNING scope,book,version`, stateSQL, b.condition(), version)
	if create {
		advance = fmt.Sprintf(`INSERT INTO quantforge.ledger_books(scope,book,version,state)
            VALUES (%s,%s,1,%s) ON CONFLICT DO NOTHING RETURNING scope,book,version`,
			scheduler.SQLText(b.Scope), scheduler.SQLText(b.ID), stateSQL)
	}
	sql := fmt.Sprintf(`WITH advanced AS (%s), appended AS (
        INSERT INTO quantforge.ledger_journal(scope,book,sequence,external_id,entry)
        SELECT scope,book,version,%s,%s::jsonb FROM advanced RETURNING sequence
    ) SELECT count(*) FROM appended`, advance, scheduler.SQLText(entry.Event.ID), scheduler.SQLText(string(entryData)))
	out, err := s.SQL.Query(ctx, sql)
	if err != nil {
		return false, err
	}
	if string(out) != "0" && string(out) != "1" {
		return false, errors.New("invalid append result")
	}
	return string(out) == "1", nil
}

func (s Store) Post(ctx context.Context, b Book, event ledger.Event) (ledger.Record, error) {
	if !b.valid() || !ledger.ValidID(event.ID) {
		return ledger.Record{}, ledger.ErrInvalid
	}
	for range 12 {
		view, err := s.current(ctx, b, event.ID)
		missing := errors.Is(err, ErrMissing)
		if err != nil && !missing {
			return ledger.Record{}, err
		}
		if view.Duplicate != nil {
			if view.Duplicate.Entry.Event != event {
				return ledger.Record{}, ErrConflict
			}
			return *view.Duplicate, nil
		}
		if view.Version >= MaxEntries {
			return ledger.Record{}, ledger.ErrLimit
		}
		if view.Version > 0 && view.Last == nil {
			return ledger.Record{}, errors.New("projection head is missing")
		}
		next, entry, err := ledger.Apply(view.State, event, view.Last)
		if err != nil {
			return ledger.Record{}, err
		}
		written, err := s.append(ctx, b, view.Version, next, entry, missing)
		if err != nil {
			return ledger.Record{}, err
		}
		if written {
			return ledger.Record{Sequence: view.Version + 1, ExternalID: event.ID, Entry: entry}, nil
		}
	}
	return ledger.Record{}, ErrConcurrent
}

func (s Store) Verify(ctx context.Context, b Book) (Projection, error) {
	if !b.valid() {
		return Projection{}, ledger.ErrInvalid
	}
	sql := fmt.Sprintf(`SELECT json_build_object(
		'version',version,'state',state,'journal',(SELECT COALESCE(json_agg(j ORDER BY sequence),'[]') FROM
			(SELECT sequence,external_id,entry FROM quantforge.ledger_journal WHERE %s) j))
		FROM quantforge.ledger_books WHERE %s`, b.condition(), b.condition())
	out, err := s.SQL.Query(ctx, sql)
	if err != nil {
		return Projection{}, err
	}
	if len(out) == 0 {
		return Projection{}, ErrMissing
	}
	var snapshot struct {
		Projection
		Journal []ledger.Record `json:"journal"`
	}
	if err = json.Unmarshal(out, &snapshot); err != nil {
		return Projection{}, err
	}
	if snapshot.Version != int64(len(snapshot.Journal)) {
		return Projection{}, errors.New("journal length differs from projected version")
	}
	if err = ledger.Reconcile(snapshot.Journal, snapshot.State); err != nil {
		return Projection{}, err
	}
	return snapshot.Projection, nil
}
