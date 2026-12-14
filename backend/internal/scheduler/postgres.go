package scheduler

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Postgres struct {
	argv      []string
	container string
}

func NewPostgres() *Postgres {
	psql := []string{"psql", "-X", "-v", "ON_ERROR_STOP=1", "-Atq"}
	container := os.Getenv("QF_PSQL_CONTAINER")
	if container != "" {
		psql = append([]string{"docker", "exec", "-i", container}, append(psql, "-U", "quantforge", "-d", "quantforge")...)
	}
	return &Postgres{argv: psql, container: container}
}

// sqlText embeds data bytes in a fixed SQL expression. Only hexadecimal digits
// reach the literal, regardless of the client encoding or PostgreSQL settings.
func sqlText(value string) string {
	return "convert_from(decode('" + hex.EncodeToString([]byte(value)) + "','hex'),'UTF8')"
}

const columns = "id,run_id,status,input_hash,result_hash,attempt,failure,engine_id"

func (p *Postgres) query(ctx context.Context, sql string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	statement := "SET statement_timeout='3500ms';\n" + sql + ";\n"
	var output []byte
	var err error
	if p.container != "" && len(statement) > 128<<10 {
		output, err = p.queryFile(ctx, statement)
	} else {
		command := exec.CommandContext(ctx, p.argv[0], p.argv[1:]...)
		command.Stdin = strings.NewReader(statement)
		output, err = command.Output()
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("PostgreSQL command failed: %w", err)
	}
	return bytes.TrimSpace(output), nil
}

// queryFile avoids streaming bulk SQL through Docker's interactive exec input.
func (p *Postgres) queryFile(ctx context.Context, statement string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "quantforge-sql-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "query.sql")
	if err := os.WriteFile(path, []byte(statement), 0600); err != nil {
		return nil, err
	}
	remote := "/tmp/" + filepath.Base(dir) + ".sql"
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = exec.CommandContext(cleanup, p.argv[0], "exec", p.container, "rm", "-f", remote).Run()
	}()
	if err := exec.CommandContext(ctx, p.argv[0], "cp", path, p.container+":"+remote).Run(); err != nil {
		return nil, fmt.Errorf("stage bulk query: %w", err)
	}
	args := append([]string{"exec", p.container}, p.argv[4:]...)
	args = append(args, "-f", remote)
	return exec.CommandContext(ctx, p.argv[0], args...).Output()
}

func (p *Postgres) row(ctx context.Context, sql string) (Job, error) {
	payload, err := p.query(ctx, sql)
	if err != nil {
		return Job{}, err
	}
	if len(payload) == 0 {
		return Job{}, ErrMissing
	}
	var row struct {
		Job
		Scope string `json:"scope"`
	}
	err = json.Unmarshal(payload, &row)
	row.Job.Scope = row.Scope
	return row.Job, err
}

func (p *Postgres) Ping(ctx context.Context) error {
	result, err := p.query(ctx, "SELECT version FROM quantforge.schema_migrations WHERE version=2")
	if err == nil && string(result) != "2" {
		return errors.New("job migration not applied")
	}
	return err
}

func newID() string {
	var value [16]byte
	rand.Read(value[:])
	value[6] = value[6]&0x0f | 0x40
	value[8] = value[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", value[:4], value[4:6], value[6:8], value[8:10], value[10:])
}

func (p *Postgres) Submit(ctx context.Context, scope, key, hash string) (Job, error) {
	sql := fmt.Sprintf(`WITH returned AS (
		INSERT INTO quantforge.jobs AS j (id,run_id,scope,idempotency_key,input_hash)
		VALUES (%s::uuid,%s::uuid,%s,%s,%s)
		ON CONFLICT (scope,idempotency_key) DO UPDATE SET idempotency_key=EXCLUDED.idempotency_key
		RETURNING %s
	) SELECT row_to_json(returned) FROM returned`, sqlText(newID()), sqlText(newID()), sqlText(scope),
		sqlText(key), sqlText(hash), columns)
	job, err := p.row(ctx, sql)
	if err == nil && job.InputHash != hash {
		return Job{}, ErrConflict
	}
	return job, err
}

func (p *Postgres) Job(ctx context.Context, id string) (Job, error) {
	return p.row(ctx, "SELECT row_to_json(j) FROM (SELECT "+columns+" FROM quantforge.jobs WHERE id::text="+sqlText(id)+") j")
}

func (p *Postgres) Run(ctx context.Context, id string) (Job, error) {
	return p.row(ctx, "SELECT row_to_json(j) FROM (SELECT "+columns+" FROM quantforge.jobs WHERE run_id::text="+sqlText(id)+") j")
}

func (p *Postgres) Cancel(ctx context.Context, id string) (Job, error) {
	return p.row(ctx, `WITH returned AS (
		UPDATE quantforge.jobs SET
			status=CASE WHEN status IN ('queued','running') THEN 'cancelled' ELSE status END,
			lease_until=NULL WHERE id::text=`+sqlText(id)+` RETURNING `+columns+
		") SELECT row_to_json(returned) FROM returned")
}

// Referenced returns the immutable snapshot and published result identities.
func (p *Postgres) Referenced(ctx context.Context) (map[string]bool, error) {
	payload, err := p.query(ctx, "SELECT input_hash FROM quantforge.jobs UNION SELECT result_hash FROM quantforge.jobs WHERE result_hash IS NOT NULL")
	if err != nil {
		return nil, err
	}
	version, err := p.query(ctx, "SELECT version FROM quantforge.schema_migrations WHERE version=3")
	if err != nil {
		return nil, err
	}
	if string(version) == "3" {
		market, err := p.query(ctx, "SELECT raw_hash FROM quantforge.market_imports UNION SELECT manifest_hash FROM quantforge.market_snapshots")
		if err != nil {
			return nil, err
		}
		payload = append(append(payload, '\n'), market...)
	}
	scenarioVersion, err := p.query(ctx, "SELECT version FROM quantforge.schema_migrations WHERE version=6")
	if err != nil {
		return nil, err
	}
	if string(scenarioVersion) == "6" {
		scenario, err := p.query(ctx, "SELECT plan_hash FROM quantforge.scenario_pairs UNION SELECT report_hash FROM quantforge.scenario_pairs WHERE report_hash IS NOT NULL")
		if err != nil {
			return nil, err
		}
		payload = append(append(payload, '\n'), scenario...)
	}
	hashes := make(map[string]bool)
	for _, hash := range strings.Fields(string(payload)) {
		hashes[hash] = true
	}
	return hashes, nil
}

// Query executes locally constructed SQL over the configured psql transport.
func (p *Postgres) Query(ctx context.Context, sql string) ([]byte, error) {
	return p.query(ctx, sql)
}

// SQLText safely encodes data used by fixed SQL statements.
func SQLText(value string) string { return sqlText(value) }
