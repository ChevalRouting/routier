-- +goose Up
CREATE TABLE IF NOT EXISTS traffic_5m (
    watch TEXT NOT NULL,
    ts INTEGER NOT NULL,
    rx_bytes INTEGER NOT NULL DEFAULT 0,
    tx_bytes INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (watch, ts)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS flow_hourly_paths (
    hour INTEGER NOT NULL,
    in_if TEXT NOT NULL,
    out_if TEXT NOT NULL,
    family INTEGER NOT NULL,
    bytes INTEGER NOT NULL,
    packets INTEGER NOT NULL,
    PRIMARY KEY (hour, in_if, out_if, family)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS flow_hourly_speakers (
    hour INTEGER NOT NULL,
    in_if TEXT NOT NULL,
    out_if TEXT NOT NULL,
    address TEXT NOT NULL,
    sent INTEGER NOT NULL,
    recv INTEGER NOT NULL,
    PRIMARY KEY (hour, in_if, out_if, address)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS flow_hourly_services (
    hour INTEGER NOT NULL,
    proto INTEGER NOT NULL,
    port INTEGER NOT NULL,
    bytes INTEGER NOT NULL,
    PRIMARY KEY (hour, proto, port)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS rollup_state (
    name TEXT PRIMARY KEY,
    done INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS reports (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    period TEXT NOT NULL,
    start_ts INTEGER NOT NULL,
    end_ts INTEGER NOT NULL,
    created_at INTEGER NOT NULL,
    data TEXT NOT NULL,
    UNIQUE (period, start_ts)
);

CREATE TABLE IF NOT EXISTS mail_outbox (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    kind TEXT NOT NULL,
    report_id INTEGER,
    recipient TEXT NOT NULL,
    subject TEXT NOT NULL,
    body TEXT NOT NULL,
    html TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    attempts INTEGER NOT NULL DEFAULT 0,
    next_at INTEGER NOT NULL,
    error TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    sent_at INTEGER
);

CREATE INDEX IF NOT EXISTS idx_mail_outbox_pending ON mail_outbox(status, next_at);

CREATE INDEX IF NOT EXISTS idx_mail_outbox_report ON mail_outbox(report_id);

CREATE TABLE IF NOT EXISTS alert_state (
    key TEXT PRIMARY KEY,
    since INTEGER NOT NULL,
    notified INTEGER NOT NULL DEFAULT 0
);

-- +goose Down
DROP TABLE IF EXISTS alert_state;
DROP TABLE IF EXISTS mail_outbox;
DROP TABLE IF EXISTS reports;
DROP TABLE IF EXISTS rollup_state;
DROP TABLE IF EXISTS flow_hourly_services;
DROP TABLE IF EXISTS flow_hourly_speakers;
DROP TABLE IF EXISTS flow_hourly_paths;
DROP TABLE IF EXISTS traffic_5m;
