CREATE TABLE IF NOT EXISTS audit_chain (
  sequence BIGSERIAL PRIMARY KEY,
  kind TEXT NOT NULL,
  record_id TEXT NOT NULL,
  payload JSONB NOT NULL,
  previous_hash TEXT NOT NULL,
  record_hash TEXT NOT NULL UNIQUE,
  created_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS audit_chain_record_idx ON audit_chain (record_id, sequence);
