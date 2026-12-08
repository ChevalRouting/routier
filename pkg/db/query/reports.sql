-- name: FlowsEndedBetween :many
SELECT in_if, out_if, family, proto, src, dst, src_port, dst_port, packets, bytes
FROM flows
WHERE end_ts >= @start_ts AND end_ts < @end_ts;

-- name: IfaceCountersBetween :many
SELECT ts, rx_bytes, tx_bytes
FROM iface_stats
WHERE iface = @iface AND ts >= @start_ts AND ts <= @end_ts
ORDER BY ts ASC;

-- name: UpsertTraffic5m :exec
INSERT INTO traffic_5m (watch, ts, rx_bytes, tx_bytes) VALUES (@watch, @ts, @rx_bytes, @tx_bytes)
ON CONFLICT(watch, ts) DO UPDATE SET rx_bytes = excluded.rx_bytes, tx_bytes = excluded.tx_bytes;

-- name: Traffic5mBetween :many
SELECT ts, rx_bytes, tx_bytes
FROM traffic_5m
WHERE watch = @watch AND ts >= @start_ts AND ts < @end_ts
ORDER BY ts ASC;

-- name: UpsertHourlyPath :exec
INSERT INTO flow_hourly_paths (hour, in_if, out_if, family, bytes, packets) VALUES (@hour, @in_if, @out_if, @family, @bytes, @packets)
ON CONFLICT(hour, in_if, out_if, family) DO UPDATE SET bytes = excluded.bytes, packets = excluded.packets;

-- name: UpsertHourlySpeaker :exec
INSERT INTO flow_hourly_speakers (hour, in_if, out_if, address, sent, recv) VALUES (@hour, @in_if, @out_if, @address, @sent, @recv)
ON CONFLICT(hour, in_if, out_if, address) DO UPDATE SET sent = excluded.sent, recv = excluded.recv;

-- name: UpsertHourlyService :exec
INSERT INTO flow_hourly_services (hour, proto, port, bytes) VALUES (@hour, @proto, @port, @bytes)
ON CONFLICT(hour, proto, port) DO UPDATE SET bytes = excluded.bytes;

-- name: HourlyPathsBetween :many
SELECT in_if, out_if, family, CAST(SUM(bytes) AS INTEGER) AS bytes, CAST(SUM(packets) AS INTEGER) AS packets
FROM flow_hourly_paths
WHERE hour >= @start_ts AND hour < @end_ts
GROUP BY in_if, out_if, family;

-- name: HourlySpeakersBetween :many
SELECT in_if, out_if, address, CAST(SUM(sent) AS INTEGER) AS sent, CAST(SUM(recv) AS INTEGER) AS recv
FROM flow_hourly_speakers
WHERE hour >= @start_ts AND hour < @end_ts
GROUP BY in_if, out_if, address;

-- name: HourlyServicesBetween :many
SELECT proto, port, CAST(SUM(bytes) AS INTEGER) AS bytes
FROM flow_hourly_services
WHERE hour >= @start_ts AND hour < @end_ts
GROUP BY proto, port
ORDER BY 3 DESC
LIMIT @row_limit;

-- name: RollupDone :one
SELECT done FROM rollup_state WHERE name = @name;

-- name: SetRollupDone :exec
INSERT INTO rollup_state (name, done) VALUES (@name, @done)
ON CONFLICT(name) DO UPDATE SET done = excluded.done;

-- name: OldestFlowEnd :one
SELECT CAST(COALESCE(MIN(end_ts), 0) AS INTEGER) FROM flows;

-- name: SaveReport :one
INSERT INTO reports (period, start_ts, end_ts, created_at, data) VALUES (@period, @start_ts, @end_ts, @created_at, @data)
ON CONFLICT(period, start_ts) DO UPDATE SET end_ts = excluded.end_ts, created_at = excluded.created_at, data = excluded.data
RETURNING id;

-- name: ReportExists :one
SELECT COUNT(*) FROM reports WHERE period = @period AND start_ts = @start_ts;

-- name: GetReport :one
SELECT id, period, start_ts, end_ts, created_at, data FROM reports WHERE id = @id;

-- name: ListReports :many
SELECT id, period, start_ts, end_ts, created_at, data
FROM reports
WHERE CAST(@period AS TEXT) = '' OR period = @period
ORDER BY start_ts DESC, id DESC
LIMIT @row_limit;

-- name: InsertOutbox :exec
INSERT INTO mail_outbox (kind, report_id, recipient, subject, body, html, next_at, created_at)
VALUES (@kind, @report_id, @recipient, @subject, @body, @html, @next_at, @created_at);

-- name: DueOutbox :many
SELECT id, kind, report_id, recipient, subject, body, html, attempts
FROM mail_outbox
WHERE status = 'pending' AND next_at <= @now
ORDER BY next_at ASC, id ASC
LIMIT @row_limit;

-- name: MarkOutboxSent :exec
UPDATE mail_outbox SET status = 'sent', attempts = attempts + 1, sent_at = @sent_at, error = '' WHERE id = @id;

-- name: MarkOutboxRetry :exec
UPDATE mail_outbox SET attempts = attempts + 1, next_at = @next_at, error = @error WHERE id = @id;

-- name: MarkOutboxFailed :exec
UPDATE mail_outbox SET status = 'failed', attempts = attempts + 1, error = @error WHERE id = @id;

-- name: CountOutboxSentSince :one
SELECT COUNT(*) FROM mail_outbox WHERE status = 'sent' AND sent_at >= @since;

-- name: OutboxForReport :many
SELECT id, kind, recipient, status, attempts, error, created_at, sent_at
FROM mail_outbox
WHERE report_id = @report_id
ORDER BY id DESC;

-- name: RecentOutbox :many
SELECT id, kind, report_id, recipient, subject, status, attempts, error, created_at, sent_at
FROM mail_outbox
ORDER BY id DESC
LIMIT @row_limit;

-- name: GetAlert :one
SELECT key, since, notified FROM alert_state WHERE key = @key;

-- name: UpsertAlert :exec
INSERT INTO alert_state (key, since, notified) VALUES (@key, @since, @notified)
ON CONFLICT(key) DO UPDATE SET since = excluded.since, notified = excluded.notified;

-- name: DeleteAlert :exec
DELETE FROM alert_state WHERE key = @key;

-- name: AlertsWithPrefix :many
SELECT key, since, notified FROM alert_state WHERE key LIKE CAST(@prefix AS TEXT) || '%';

-- name: PruneTraffic5m :exec
DELETE FROM traffic_5m WHERE ts < @before;

-- name: PruneHourlyPaths :exec
DELETE FROM flow_hourly_paths WHERE hour < @before;

-- name: PruneHourlySpeakers :exec
DELETE FROM flow_hourly_speakers WHERE hour < @before;

-- name: PruneHourlyServices :exec
DELETE FROM flow_hourly_services WHERE hour < @before;

-- name: PruneReports :exec
DELETE FROM reports WHERE start_ts < @before;

-- name: PruneOutbox :exec
DELETE FROM mail_outbox WHERE created_at < @before;
