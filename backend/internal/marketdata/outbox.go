package marketdata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/hraparla06/QuantForge/backend/internal/scheduler"
)

type Event struct {
	ID      string `json:"event_id"`
	Attempt int    `json:"attempt"`
}

var ErrNoEvent = errors.New("no pending market event")
var ErrStaleEvent = errors.New("outbox lease is no longer active")

func (s Store) ClaimEvent(ctx context.Context) (Event, error) {
	output, err := s.SQL.Query(ctx, `WITH exhausted AS MATERIALIZED (
		SELECT event_id FROM quantforge.market_outbox WHERE status='leased' AND attempt=5
		AND lease_until<=statement_timestamp() ORDER BY lease_until LIMIT 8 FOR UPDATE SKIP LOCKED
	), failed AS (
		UPDATE quantforge.market_outbox SET status='failed',lease_until=NULL
		WHERE event_id IN (SELECT event_id FROM exhausted)
	), next AS MATERIALIZED (
		SELECT event_id FROM quantforge.market_outbox
		WHERE attempt<5 AND (status='pending' OR
			(status='leased' AND lease_until+make_interval(secs=>attempt)<=statement_timestamp()))
		ORDER BY event_id LIMIT 1 FOR UPDATE SKIP LOCKED
	), claimed AS (
		UPDATE quantforge.market_outbox SET status='leased',attempt=attempt+1,
			lease_until=clock_timestamp()+interval '10 seconds'
		WHERE event_id IN (SELECT event_id FROM next) RETURNING event_id,attempt
	) SELECT row_to_json(claimed) FROM claimed`)
	if err != nil {
		return Event{}, err
	}
	if len(output) == 0 {
		return Event{}, ErrNoEvent
	}
	var event Event
	err = json.Unmarshal(output, &event)
	return event, err
}

// Deliver records the internal research inbox entry and acknowledges the event
// atomically. No outside network call is performed under the database lease.
func (s Store) Deliver(ctx context.Context, event Event) error {
	if !digestID(event.ID) || event.Attempt < 1 || event.Attempt > 5 {
		return ErrStaleEvent
	}
	output, err := s.SQL.Query(ctx, fmt.Sprintf(`WITH locked AS MATERIALIZED (
		SELECT event_id,lease_until FROM quantforge.market_outbox
		WHERE event_id=%s AND status='leased' AND attempt=%d FOR UPDATE
	), delivered AS (
		UPDATE quantforge.market_outbox SET status='delivered',lease_until=NULL
		WHERE event_id IN (SELECT event_id FROM locked WHERE lease_until>clock_timestamp())
		RETURNING event_id
	), inbox AS (
		INSERT INTO quantforge.market_inbox(consumer,event_id)
		SELECT 'research',event_id FROM delivered ON CONFLICT DO NOTHING
	) SELECT count(*) FROM delivered`, scheduler.SQLText(event.ID), event.Attempt))
	if err != nil {
		return err
	}
	if string(output) != "1" {
		return ErrStaleEvent
	}
	return nil
}
