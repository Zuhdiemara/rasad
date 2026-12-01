package platform

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/001_init.sql
var initialMigration string

//go:embed migrations/002_audit_chain.sql
var auditMigration string

//go:embed migrations/003_audit_canonical.sql
var auditCanonicalMigration string

type PostgresBackend struct{ pool *pgxpool.Pool }

func NewPostgresBackend(ctx context.Context, databaseURL string) (*PostgresBackend, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if _, err = pool.Exec(ctx, initialMigration); err != nil {
		pool.Close()
		return nil, err
	}
	if _, err = pool.Exec(ctx, auditMigration); err != nil {
		pool.Close()
		return nil, err
	}
	if _, err = pool.Exec(ctx, auditCanonicalMigration); err != nil {
		pool.Close()
		return nil, err
	}
	return &PostgresBackend{pool: pool}, nil
}

func (p *PostgresBackend) AppendTrace(ctx context.Context, item RouteDecision) error {
	payload, _ := json.Marshal(item)
	return p.transaction(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO route_decisions (trace_id,agent_id,provider_id,allowed,reason,payload,created_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`, item.TraceID, item.AgentID, item.ProviderID, item.Allowed, item.Reason, payload, item.CreatedAt)
		if err != nil {
			return err
		}
		return appendAuditTx(ctx, tx, "route.decision", item.TraceID, payload, item.CreatedAt)
	})
}

func (p *PostgresBackend) Traces(ctx context.Context, limit int) ([]RouteDecision, error) {
	rows, err := p.pool.Query(ctx, `SELECT payload FROM route_decisions ORDER BY created_at DESC LIMIT $1`, bounded(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]RouteDecision, 0)
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var item RouteDecision
		if err := json.Unmarshal(payload, &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (p *PostgresBackend) AppendDeployment(ctx context.Context, item Deployment) error {
	payload, _ := json.Marshal(item)
	return p.transaction(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO deployments (id,agent_id,version,environment,status,gate,change_ticket,payload,created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, item.ID, item.AgentID, item.Version, item.Environment, item.Status, item.Gate, item.ChangeTicket, payload, item.CreatedAt)
		if err != nil {
			return err
		}
		return appendAuditTx(ctx, tx, "deployment.requested", item.ID, payload, item.CreatedAt)
	})
}

func (p *PostgresBackend) UpdateDeployment(ctx context.Context, item Deployment) error {
	payload, _ := json.Marshal(item)
	return p.transaction(ctx, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `UPDATE deployments SET status=$2,gate=$3,payload=$4 WHERE id=$1`, item.ID, item.Status, item.Gate, payload)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return errors.New("deployment not found")
		}
		createdAt := time.Now().UTC()
		if item.ApprovedAt != nil {
			createdAt = *item.ApprovedAt
		}
		return appendAuditTx(ctx, tx, "deployment.approved", item.ID, payload, createdAt)
	})
}

func (p *PostgresBackend) Deployments(ctx context.Context, limit int) ([]Deployment, error) {
	rows, err := p.pool.Query(ctx, `SELECT payload FROM deployments ORDER BY created_at DESC LIMIT $1`, bounded(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Deployment, 0)
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var item Deployment
		if err := json.Unmarshal(payload, &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (p *PostgresBackend) AppendEvaluation(ctx context.Context, item Evaluation) error {
	payload, _ := json.Marshal(item)
	return p.transaction(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO evaluations (id,agent_id,suite,source,passed,total,score,payload,created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, item.ID, item.AgentID, item.Suite, item.Source, item.Passed, item.Total, item.Score, payload, item.CreatedAt)
		if err != nil {
			return err
		}
		return appendAuditTx(ctx, tx, "evaluation.completed", item.ID, payload, item.CreatedAt)
	})
}

func (p *PostgresBackend) Evaluations(ctx context.Context, limit int) ([]Evaluation, error) {
	rows, err := p.pool.Query(ctx, `SELECT payload FROM evaluations ORDER BY created_at DESC LIMIT $1`, bounded(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Evaluation, 0)
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var item Evaluation
		if err := json.Unmarshal(payload, &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (p *PostgresBackend) VerifyAudit(ctx context.Context) (AuditVerification, error) {
	rows, err := p.pool.Query(ctx, `SELECT sequence,kind,record_id,hash_payload,previous_hash,record_hash,created_at FROM audit_chain ORDER BY sequence`)
	if err != nil {
		return AuditVerification{}, err
	}
	defer rows.Close()
	items := make([]AuditRecord, 0)
	for rows.Next() {
		var item AuditRecord
		if err := rows.Scan(&item.Sequence, &item.Kind, &item.RecordID, &item.Payload, &item.Previous, &item.Hash, &item.CreatedAt); err != nil {
			return AuditVerification{}, err
		}
		items = append(items, item)
	}
	if rows.Err() != nil {
		return AuditVerification{}, rows.Err()
	}
	return verifyAuditRecords(items), nil
}

func (p *PostgresBackend) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }
func (p *PostgresBackend) Close()                         { p.pool.Close() }

func (p *PostgresBackend) transaction(ctx context.Context, work func(pgx.Tx) error) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func appendAuditTx(ctx context.Context, tx pgx.Tx, kind, recordID string, payload []byte, createdAt time.Time) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(823701)`); err != nil {
		return err
	}
	previous := ""
	if err := tx.QueryRow(ctx, `SELECT record_hash FROM audit_chain ORDER BY sequence DESC LIMIT 1`).Scan(&previous); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	hash := auditHash(previous, kind, recordID, payload, createdAt)
	_, err := tx.Exec(ctx, `INSERT INTO audit_chain (kind,record_id,payload,hash_payload,previous_hash,record_hash,created_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`, kind, recordID, payload, payload, previous, hash, createdAt)
	return err
}

func bounded(limit int) int {
	if limit <= 0 || limit > 100 {
		return 100
	}
	return limit
}
