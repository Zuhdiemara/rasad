CREATE TABLE IF NOT EXISTS route_decisions (
  trace_id TEXT PRIMARY KEY,
  agent_id TEXT NOT NULL,
  provider_id TEXT NOT NULL DEFAULT '',
  allowed BOOLEAN NOT NULL,
  reason TEXT NOT NULL,
  payload JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS route_decisions_agent_created_idx ON route_decisions (agent_id, created_at DESC);

CREATE TABLE IF NOT EXISTS evaluations (
  id TEXT PRIMARY KEY,
  agent_id TEXT NOT NULL,
  suite TEXT NOT NULL,
  source TEXT NOT NULL,
  passed INTEGER NOT NULL CHECK (passed >= 0),
  total INTEGER NOT NULL CHECK (total > 0 AND passed <= total),
  score DOUBLE PRECISION NOT NULL CHECK (score >= 0 AND score <= 1),
  payload JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS evaluations_agent_created_idx ON evaluations (agent_id, created_at DESC);

CREATE TABLE IF NOT EXISTS deployments (
  id TEXT PRIMARY KEY,
  agent_id TEXT NOT NULL,
  version TEXT NOT NULL,
  environment TEXT NOT NULL,
  status TEXT NOT NULL,
  gate TEXT NOT NULL,
  change_ticket TEXT NOT NULL DEFAULT '',
  payload JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS deployments_agent_created_idx ON deployments (agent_id, created_at DESC);
