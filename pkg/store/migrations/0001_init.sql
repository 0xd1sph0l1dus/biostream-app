CREATE TABLE IF NOT EXISTS samples (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    status       TEXT NOT NULL,
    input_key    TEXT NOT NULL,
    ref_key      TEXT NOT NULL,
    manifest_key TEXT NOT NULL DEFAULT '',
    result_key   TEXT NOT NULL DEFAULT '',
    read_count   BIGINT NOT NULL DEFAULT 0,
    shard_count  INT NOT NULL DEFAULT 0,
    mapped_reads BIGINT NOT NULL DEFAULT 0,
    error        TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS shards (
    id           TEXT PRIMARY KEY,
    sample_id    TEXT NOT NULL REFERENCES samples(id) ON DELETE CASCADE,
    idx          INT NOT NULL,
    status       TEXT NOT NULL,
    byte_start   BIGINT NOT NULL,
    byte_end     BIGINT NOT NULL,
    read_start   BIGINT NOT NULL,
    read_end     BIGINT NOT NULL,
    total_reads  BIGINT NOT NULL DEFAULT 0,
    done_reads   BIGINT NOT NULL DEFAULT 0,
    mapped_reads BIGINT NOT NULL DEFAULT 0,
    result_key   TEXT NOT NULL DEFAULT '',
    attempt      INT NOT NULL DEFAULT 0,
    error        TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (sample_id, idx)
);

CREATE INDEX IF NOT EXISTS idx_shards_sample ON shards (sample_id);
CREATE INDEX IF NOT EXISTS idx_samples_status ON samples (status);
