package scheduler

import (
	"context"
	"errors"
	"fmt"
)

type Leases interface {
	Claim(context.Context) (Job, error)
	Renew(context.Context, Job) error
	Complete(context.Context, Job, string, string) error
	Fail(context.Context, Job, string, bool) error
}

// Claim uses the database clock for both expiry and fencing. The exhaustion
// sweep and claim operate on disjoint attempt ranges.
func (p *Postgres) Claim(ctx context.Context) (Job, error) {
	return p.row(ctx, `WITH expired AS MATERIALIZED (
        SELECT id FROM quantforge.jobs
        WHERE attempt=3 AND status='running' AND lease_until<=statement_timestamp()
        ORDER BY lease_until,id LIMIT 8 FOR UPDATE SKIP LOCKED
    ), exhausted AS (
        UPDATE quantforge.jobs SET status='failed', lease_until=NULL, failure='lease_exhausted'
        WHERE id IN (SELECT id FROM expired)
    ), candidate AS (
		SELECT id FROM quantforge.jobs
		WHERE attempt<3 AND (
			(status='queued' AND available_at<=statement_timestamp())
			OR (status='running' AND lease_until + make_interval(secs => attempt) <= statement_timestamp())
		)
		ORDER BY available_at,created_at,id LIMIT 1 FOR UPDATE SKIP LOCKED
	), claimed AS (
		UPDATE quantforge.jobs SET status='running', attempt=attempt+1,
			lease_until=clock_timestamp()+interval '10 seconds', failure=NULL
		WHERE id IN (SELECT id FROM candidate)
		RETURNING `+columns+`,scope
	) SELECT row_to_json(claimed) FROM claimed`)
}

func fence(job Job) string {
	return fmt.Sprintf(" WHERE id=(SELECT id FROM locked WHERE lease_until>clock_timestamp()) AND status='running' AND attempt=%d",
		job.Attempt)
}

func (p *Postgres) change(ctx context.Context, sql string, job Job) error {
	_, err := p.row(ctx, "WITH locked AS MATERIALIZED (SELECT id,lease_until FROM quantforge.jobs WHERE id::text="+
		sqlText(job.ID)+" FOR UPDATE), returned AS ("+sql+fence(job)+" RETURNING "+columns+
		") SELECT row_to_json(returned) FROM returned")
	if errors.Is(err, ErrMissing) {
		return ErrStale
	}
	return err
}

func (p *Postgres) Renew(ctx context.Context, job Job) error {
	return p.change(ctx, "UPDATE quantforge.jobs SET lease_until=clock_timestamp()+interval '10 seconds'", job)
}

func (p *Postgres) Complete(ctx context.Context, job Job, hash, engine string) error {
	return p.change(ctx, "UPDATE quantforge.jobs SET status='succeeded',lease_until=NULL,result_hash="+
		sqlText(hash)+",engine_id="+sqlText(engine), job)
}

func (p *Postgres) Fail(ctx context.Context, job Job, failure string, retry bool) error {
	status := "'failed'"
	if retry && job.Attempt < 3 {
		status = "'queued'"
	}
	return p.change(ctx, "UPDATE quantforge.jobs SET status="+status+
		",lease_until=NULL,available_at=clock_timestamp()+make_interval(secs => attempt),failure="+sqlText(failure), job)
}
