package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
)

type SQL interface {
	Query(context.Context, string) ([]byte, error)
}

type Search struct{ SQL SQL }

func (s Search) Index(ctx context.Context, input []byte) (string, error) {
	var envelope struct {
		Version   int               `json:"version"`
		Snapshot  string            `json:"snapshot_sha256"`
		Documents []json.RawMessage `json:"documents"`
	}
	if err := json.Unmarshal(input, &envelope); err != nil || envelope.Version != 1 ||
		!digest.MatchString(envelope.Snapshot) || envelope.Documents == nil || len(envelope.Documents) > 24 {
		return "", errors.New("invalid bounded index envelope")
	}
	rows, err := json.Marshal(envelope.Documents)
	if err != nil {
		return "", err
	}
	_, err = s.SQL.Query(ctx, fmt.Sprintf(`INSERT INTO quantforge.research_documents
		(snapshot,id,instrument,known_at,published_at,document)
		SELECT %s,doc->>'id',doc->>'instrument',(doc->>'known_at')::timestamptz,
			(doc->>'published_at')::timestamptz,doc FROM jsonb_array_elements(%s::jsonb) source(doc)
		ORDER BY doc->>'id' ON CONFLICT (snapshot,id) DO NOTHING`,
		scheduler.SQLText(envelope.Snapshot), scheduler.SQLText(string(rows))))
	return envelope.Snapshot, err
}

func (s Search) Find(ctx context.Context, snapshot, instrument string, asOf time.Time, query string, limit int) (json.RawMessage, error) {
	if !digest.MatchString(snapshot) || instrument == "" || len(instrument) > 128 ||
		asOf.IsZero() || len(query) == 0 || len(query) > 256 || limit < 1 || limit > 12 {
		return nil, errors.New("invalid research search filters")
	}
	at := scheduler.SQLText(asOf.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)) + "::timestamptz"
	payload, err := s.SQL.Query(ctx, fmt.Sprintf(`WITH terms AS (SELECT websearch_to_tsquery('simple',%s) AS q)
		SELECT COALESCE(json_agg(document ORDER BY score DESC,id),'[]') FROM (
			SELECT document,id,ts_rank_cd(search,q) AS score
			FROM quantforge.research_documents CROSS JOIN terms
			WHERE snapshot=%s AND instrument=%s AND known_at<=%s AND published_at<=%s AND search@@q
			ORDER BY score DESC,id LIMIT %d
		) selected`, scheduler.SQLText(query), scheduler.SQLText(snapshot), scheduler.SQLText(instrument), at, at, limit))
	if err != nil {
		return nil, err
	}
	if !json.Valid(payload) {
		return nil, errors.New("invalid search response")
	}
	return json.RawMessage(payload), nil
}
