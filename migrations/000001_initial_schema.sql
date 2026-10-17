-- 000001_initial_schema.sql
-- Payment Investigation Engine - Initial Schema

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- transfers table
CREATE TABLE transfers (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    external_ref    VARCHAR(255) NOT NULL,
    amount_minor    BIGINT NOT NULL,
    currency        CHAR(3) NOT NULL,
    internal_status VARCHAR(50) NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    
    CONSTRAINT chk_amount_positive CHECK (amount_minor >= 0),
    CONSTRAINT chk_currency_iso CHECK (currency ~ '^[A-Z]{3}$')
);

CREATE INDEX idx_transfers_external_ref ON transfers(external_ref);
CREATE INDEX idx_transfers_created_at ON transfers(created_at);

-- transfer_external_references table
CREATE TABLE transfer_external_references (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transfer_id     UUID NOT NULL REFERENCES transfers(id) ON DELETE CASCADE,
    source_name     VARCHAR(100) NOT NULL,
    source_ref      VARCHAR(255) NOT NULL,
    external_id     VARCHAR(255),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    
    UNIQUE (transfer_id, source_name, source_ref)
);

CREATE INDEX idx_ter_transfer_id ON transfer_external_references(transfer_id);
CREATE INDEX idx_ter_source_ref ON transfer_external_references(source_name, source_ref);

-- investigations table
CREATE TABLE investigations (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transfer_id         UUID NOT NULL REFERENCES transfers(id) ON DELETE RESTRICT,
    execution_status    VARCHAR(30) NOT NULL,
    diagnosis_code      VARCHAR(30),
    diagnosis_summary   TEXT,
    rules_version       VARCHAR(50) NOT NULL,
    started_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at        TIMESTAMPTZ,
    correlation_id      VARCHAR(64) NOT NULL,
    
    CONSTRAINT chk_execution_status CHECK (execution_status IN ('EN_PROGRESS','COMPLETED','FAILED','CANCELLED')),
    CONSTRAINT chk_diagnosis_code CHECK (diagnosis_code IN ('CONFIRMED','PENDING','NOT_FOUND','INCONSISTENT','INCONCLUSIVE','PARTIAL'))
);

CREATE INDEX idx_investigations_transfer_id ON investigations(transfer_id);
CREATE INDEX idx_investigations_started_at ON investigations(started_at);
CREATE INDEX idx_investigations_correlation_id ON investigations(correlation_id);

-- source_results table
CREATE TABLE source_results (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    investigation_id    UUID NOT NULL REFERENCES investigations(id) ON DELETE CASCADE,
    source_name         VARCHAR(100) NOT NULL,
    query_status        VARCHAR(30) NOT NULL,
    normalized_status   VARCHAR(30),
    source_reference    VARCHAR(255),
    external_id         VARCHAR(255),
    amount_minor        BIGINT,
    currency            CHAR(3),
    event_at            TIMESTAMPTZ,
    queried_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    error_code          VARCHAR(50),
    error_message_safe  TEXT,
    raw_response_hash   CHAR(64),
    
    CONSTRAINT chk_query_status CHECK (query_status IN ('SUCCESS','NOT_FOUND','TIMEOUT','COMM_ERROR','INVALID_RESPONSE','FIN_PENDING','FIN_REJECTED','INDETERMINATE')),
    CONSTRAINT chk_normalized_status CHECK (normalized_status IS NULL OR normalized_status IN ('CONFIRMED','PENDING','REJECTED','RETURNED','CANCELLED','UNKNOWN')),
    CONSTRAINT chk_amount_positive CHECK (amount_minor IS NULL OR amount_minor >= 0),
    CONSTRAINT chk_currency_iso CHECK (currency IS NULL OR currency ~ '^[A-Z]{3}$')
);

CREATE INDEX idx_sr_investigation_id ON source_results(investigation_id);
CREATE INDEX idx_sr_source_name ON source_results(source_name);

-- investigation_events table
CREATE TABLE investigation_events (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    investigation_id    UUID NOT NULL REFERENCES investigations(id) ON DELETE CASCADE,
    event_type          VARCHAR(50) NOT NULL,
    occurred_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    details             JSONB NOT NULL DEFAULT '{}',
    correlation_id      VARCHAR(64) NOT NULL,
    
    CONSTRAINT chk_event_type CHECK (event_type IN ('STARTED','SOURCE_QUERIED','SOURCE_RESPONDED','CORRELATED','DIAGNOSED','PERSISTED','FAILED','CANCELLED'))
);

CREATE INDEX idx_ie_investigation_id ON investigation_events(investigation_id);
CREATE INDEX idx_ie_occurred_at ON investigation_events(occurred_at);
CREATE INDEX idx_ie_correlation_id ON investigation_events(correlation_id);

-- source_configs table
CREATE TABLE source_configs (
    source_name     VARCHAR(100) PRIMARY KEY,
    timeout_ms      INTEGER NOT NULL DEFAULT 5000,
    max_retries     INTEGER NOT NULL DEFAULT 0,
    enabled         BOOLEAN NOT NULL DEFAULT true,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Insert default source configs
INSERT INTO source_configs (source_name, timeout_ms, max_retries, enabled) VALUES
('internal', 2000, 0, true),
('provider_a', 5000, 0, true),
('provider_b', 5000, 0, true)
ON CONFLICT (source_name) DO NOTHING;