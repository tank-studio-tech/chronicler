CREATE TABLE schema_versions (
  version TEXT PRIMARY KEY,
  applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO schema_versions (version) VALUES ('v0.1.0');

CREATE TABLE tenants (
  tenant_id TEXT PRIMARY KEY,
  name TEXT,
  retention_days INT NOT NULL DEFAULT 90,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE tenant_cursors (
  tenant_id TEXT PRIMARY KEY REFERENCES tenants(tenant_id),
  last_seq BIGINT NOT NULL DEFAULT 0,
  last_chain_hash TEXT NULL
);

CREATE TABLE tenant_keys (
  tenant_id TEXT PRIMARY KEY REFERENCES tenants(tenant_id),
  dek_wrapped BYTEA NOT NULL,
  created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE ledger_events (
  tenant_id TEXT NOT NULL,
  seq BIGINT NOT NULL,
  event_id TEXT NOT NULL,
  received_at TIMESTAMPTZ NOT NULL,
  occurred_at TIMESTAMPTZ NULL,
  source_system TEXT NULL,
  payload_hash TEXT NOT NULL,
  prev_chain_hash TEXT NULL,
  chain_hash TEXT NOT NULL,
  payload_ptr TEXT NOT NULL,
  payload_size_bytes INT NOT NULL,
  PRIMARY KEY (tenant_id, seq),
  UNIQUE (tenant_id, event_id)
);

CREATE INDEX ledger_events_received_at_idx ON ledger_events (tenant_id, received_at);
CREATE INDEX ledger_events_payload_hash_idx ON ledger_events (tenant_id, payload_hash);
CREATE INDEX ledger_events_event_id_idx ON ledger_events (tenant_id, event_id);

CREATE OR REPLACE FUNCTION prevent_ledger_events_mutation() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'ledger_events is append-only';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER ledger_events_immutable
BEFORE UPDATE OR DELETE ON ledger_events
FOR EACH ROW EXECUTE FUNCTION prevent_ledger_events_mutation();

CREATE TABLE export_jobs (
  export_id TEXT PRIMARY KEY,
  tenant_id TEXT NOT NULL,
  status TEXT NOT NULL,
  requested_at TIMESTAMPTZ NOT NULL,
  started_at TIMESTAMPTZ NULL,
  finished_at TIMESTAMPTZ NULL,
  range_start TIMESTAMPTZ NOT NULL,
  range_end TIMESTAMPTZ NOT NULL,
  format TEXT NOT NULL,
  artifact_ptr TEXT NULL,
  root_chain_hash TEXT NULL,
  signature TEXT NULL,
  signing_key_id TEXT NULL,
  error TEXT NULL
);

CREATE TABLE idempotency_keys (
  tenant_id TEXT NOT NULL,
  key TEXT NOT NULL,
  response_json JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (tenant_id, key)
);
