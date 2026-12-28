-- +goose Up
CREATE SCHEMA svarog_metrics;

CREATE TABLE svarog_metrics.ingest (
    interval_end timestamptz NOT NULL,
    replica uuid NOT NULL,
    inserted bigint NOT NULL,
    batches bigint NOT NULL,
    batch_rows bigint NOT NULL,
    write_us bigint NOT NULL,
    failures bigint NOT NULL,
    latency_counts bigint[] NOT NULL,
    max_latency_us bigint NOT NULL,
    backlog bigint,
    PRIMARY KEY (interval_end, replica)
);

COMMENT ON TABLE svarog_metrics.ingest IS
    'One 10-second ingestion summary per server process, across all projects and clients.';
COMMENT ON COLUMN svarog_metrics.ingest.interval_end IS
    'End of the 10-second interval. Replicas use the same time boundaries.';
COMMENT ON COLUMN svarog_metrics.ingest.replica IS
    'Random UUID assigned at server startup. A restart creates a new UUID.';
COMMENT ON COLUMN svarog_metrics.ingest.inserted IS
    'Logs confirmed as newly inserted, excluding duplicates and rejected clients.';
COMMENT ON COLUMN svarog_metrics.ingest.batches IS
    'Successful calls to the database writer during this interval.';
COMMENT ON COLUMN svarog_metrics.ingest.batch_rows IS
    'Total input rows in successful batches, including duplicates and rejections. Divide by batches for mean batch size.';
COMMENT ON COLUMN svarog_metrics.ingest.write_us IS
    'Total microseconds spent in successful writer calls, excluding batch fill time. Divide by batches for mean write time.';
COMMENT ON COLUMN svarog_metrics.ingest.failures IS
    'Failed writer attempts. A batch can fail several times and still be stored on retry.';
COMMENT ON COLUMN svarog_metrics.ingest.latency_counts IS
    'Non-cumulative histogram of JetStream storage to confirmed insert latency. Bounds in internal/server/performance/metrics.go; last bucket is overflow. Missing or negative durations are excluded.';
COMMENT ON COLUMN svarog_metrics.ingest.max_latency_us IS
    'Largest valid latency in microseconds. Zero when there are no latency observations.';
COMMENT ON COLUMN svarog_metrics.ingest.backlog IS
    'Shared JetStream consumer messages awaiting delivery or acknowledgement at sampling time. NULL if unavailable. Take the maximum across replicas.';

-- +goose Down
DROP TABLE svarog_metrics.ingest;
DROP SCHEMA svarog_metrics;
