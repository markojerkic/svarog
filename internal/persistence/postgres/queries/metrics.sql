-- name: InsertIngestMetrics :exec
INSERT INTO svarog_metrics.ingest (
    interval_end, replica, inserted, batches, batch_rows, write_us,
    failures, latency_counts, max_latency_us, backlog
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (interval_end, replica) DO NOTHING;

-- name: ListIngestMetrics :many
SELECT interval_end, inserted, batches, batch_rows, write_us,
       failures, latency_counts, max_latency_us, backlog
FROM svarog_metrics.ingest
WHERE interval_end > sqlc.arg(after_at) AND interval_end <= sqlc.arg(through_at)
ORDER BY interval_end;

-- name: PruneIngestMetrics :exec
-- Concurrent replicas can prune independent batches without waiting for row locks.
WITH expired AS (
    SELECT interval_end, replica FROM svarog_metrics.ingest
    WHERE interval_end < now() - sqlc.arg(retention_days)::int * interval '24 hours'
    ORDER BY interval_end, replica
    LIMIT 1000 FOR UPDATE SKIP LOCKED
)
DELETE FROM svarog_metrics.ingest AS old USING expired AS e
WHERE (old.interval_end, old.replica) = (e.interval_end, e.replica);
