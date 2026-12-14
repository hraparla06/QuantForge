package scenarios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/marketdata"
	"github.com/hraparla06/QuantForge/backend/internal/research"
	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
)

func (s Store) Delivered(ctx context.Context, event string) (marketdata.Revision, error) {
	if !hashID.MatchString(event) {
		return marketdata.Revision{}, errors.New("invalid market event")
	}
	raw, err := s.SQL.Query(ctx, `SELECT r.document FROM quantforge.market_inbox i
		JOIN quantforge.market_revisions r ON r.id=i.event_id
		WHERE i.consumer='research' AND i.event_id=`+scheduler.SQLText(event))
	if err != nil {
		return marketdata.Revision{}, err
	}
	if len(raw) == 0 {
		return marketdata.Revision{}, scheduler.ErrMissing
	}
	var entry marketdata.Revision
	err = json.Unmarshal(raw, &entry)
	return entry, err
}

func Analyze(ctx context.Context, worker research.Worker, event marketdata.Revision, cutoff time.Time, previous string) (research.Receipt, error) {
	normalized, err := event.Normalize()
	if err != nil || normalized.ID != event.ID || !normalized.AvailableAt(cutoff, marketdata.Observed) {
		return research.Receipt{}, errors.New("delivered issuer evidence must be valid and available by the cutoff")
	}
	var text string
	var accession any
	switch normalized.Kind {
	case "news":
		text = normalized.Value["title"]
		if excerpt := normalized.Value["excerpt"]; excerpt != "" {
			text += "\n" + excerpt
		}
	case "fact":
		parts := strings.Split(normalized.Series, ":")
		if normalized.Provider != "sec" || len(parts) < 3 || parts[0] != "us-gaap" || parts[2] != "USD" {
			return research.Receipt{}, errors.New("the delivered fact has no supported research mapping")
		}
		metric := map[string]string{"Assets": "assets", "NetIncomeLoss": "net_income",
			"Revenues": "revenue", "RevenueFromContractWithCustomerExcludingAssessedTax": "revenue"}[parts[1]]
		if metric == "" {
			return research.Receipt{}, errors.New("the delivered concept has no supported research mapping")
		}
		text = fmt.Sprintf("Fact %s %s was %s USD.", metric, normalized.Effective, normalized.Value["value"])
		accession = normalized.ProviderRevision
	default:
		return research.Receipt{}, errors.New("unsupported delivered evidence kind")
	}
	doc := map[string]any{"id": normalized.ID, "instrument": normalized.Instrument.ID,
		"url": normalized.SourceURL, "accession": accession, "format": "text", "content": text,
		"known_at": normalized.Known.Format(time.RFC3339Nano), "published_at": normalized.Published.Format(time.RFC3339Nano)}
	query := "guidance earnings revenue margin debt dividend buyback regulation fact net_income assets"
	request := map[string]any{"version": 1, "instrument": normalized.Instrument.ID, "as_of": cutoff.UTC().Format(time.RFC3339Nano),
		"snapshot_ids": []string{normalized.ID}, "documents": []any{doc}, "query": query, "provider": "lexical", "top_k": 8}
	input, err := json.Marshal(request)
	if err != nil {
		return research.Receipt{}, err
	}
	return worker.Run(ctx, input, previous)
}

// AnalyzeDelivered serializes inbox analysis across local coordinators sharing
// the research artifact root. Retried requests read the stored receipt first.
func (s Store) AnalyzeDelivered(ctx context.Context, worker research.Worker, event string, cutoff time.Time, previous string) (research.Receipt, error) {
	if !hashID.MatchString(event) || (previous != "" && !hashID.MatchString(previous)) || cutoff.IsZero() {
		return research.Receipt{}, errors.New("invalid market analysis identity")
	}
	key := scheduler.SQLText(checksum([]byte("inbox-analysis-v1\x00" + event + "\x00" +
		cutoff.UTC().Format(time.RFC3339Nano) + "\x00" + previous)))
	lock, err := worker.Artifacts.LockRuntime(true)
	if err != nil {
		return research.Receipt{}, err
	}
	defer lock.Close()
	cached, err := s.SQL.Query(ctx, "SELECT receipt FROM quantforge.market_research_analyses WHERE id="+key)
	if err != nil {
		return research.Receipt{}, err
	}
	if len(cached) != 0 {
		var receipt research.Receipt
		if err = json.Unmarshal(cached, &receipt); err != nil {
			return research.Receipt{}, err
		}
		if _, err = research.LoadReport(worker.Artifacts, receipt.Report); err != nil {
			return research.Receipt{}, err
		}
		return receipt, nil
	}
	revision, err := s.Delivered(ctx, event)
	if err != nil {
		return research.Receipt{}, err
	}
	receipt, err := Analyze(ctx, worker, revision, cutoff, previous)
	if err != nil {
		return research.Receipt{}, err
	}
	data, err := json.Marshal(receipt)
	if err != nil {
		return research.Receipt{}, err
	}
	_, err = s.SQL.Query(ctx, "INSERT INTO quantforge.market_research_analyses(id,event_id,receipt) VALUES ("+
		key+","+scheduler.SQLText(event)+","+scheduler.SQLText(string(data))+"::jsonb)")
	return receipt, err
}

func (s Store) Watch(ctx context.Context, instrument string, enabled bool) error {
	if !id.MatchString(instrument) {
		return errors.New("invalid watchlist instrument")
	}
	_, err := s.SQL.Query(ctx, fmt.Sprintf(`INSERT INTO quantforge.local_watchlist(instrument,enabled)
		VALUES (%s,%t) ON CONFLICT (instrument) DO UPDATE SET
			enabled=EXCLUDED.enabled,
			enabled_at=CASE WHEN NOT local_watchlist.enabled AND EXCLUDED.enabled
				THEN clock_timestamp() ELSE local_watchlist.enabled_at END`, scheduler.SQLText(instrument), enabled))
	return err
}

func (s Store) WatchEvents(ctx context.Context, instrument string) (json.RawMessage, error) {
	filter := ""
	if instrument != "" {
		if !id.MatchString(instrument) {
			return nil, errors.New("invalid watchlist instrument")
		}
		filter = " AND w.instrument=" + scheduler.SQLText(instrument)
	}
	data, err := s.SQL.Query(ctx, `SELECT COALESCE(json_agg(row_to_json(event) ORDER BY received_at,event_id),'[]') FROM (
		SELECT i.event_id,i.received_at,r.instrument,r.kind,r.published,r.known,r.document->>'source_url' AS source_url
		FROM quantforge.local_watchlist w JOIN quantforge.market_revisions r ON w.instrument=r.instrument
		JOIN quantforge.market_inbox i ON i.event_id=r.id AND i.consumer='research'
		WHERE w.enabled AND i.received_at>=w.enabled_at AND r.kind IN ('news','fact')`+filter+
		` ORDER BY i.received_at DESC,i.event_id LIMIT 100
	) event`)
	if err != nil {
		return nil, err
	}
	if !json.Valid(data) || strings.HasPrefix(string(data), "null") {
		return nil, errors.New("invalid watchlist result")
	}
	return json.RawMessage(data), nil
}
