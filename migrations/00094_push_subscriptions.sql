-- Web Push (ADR-0151): devices that asked for push notifications, and the
-- instance's VAPID key pair.
--
-- push_subscriptions: one row per browser (or installed web app) and push
-- endpoint. last_notification_id is the newest notification already sent to
-- or skipped for the device; seen_at is refreshed whenever the app opens and
-- drives the removal of forgotten devices.
--
-- push_keys: a single row, created on first use. The private key is sealed
-- with NEBULA_ENCRYPTION_KEY like webhook secrets and follows its rotation.
--
-- Locking: both tables are new objects; nothing existing is rewritten.

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE push_subscriptions (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id              uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    endpoint             text NOT NULL UNIQUE CHECK (length(endpoint) <= 1024),
    p256dh               bytea NOT NULL CHECK (length(p256dh) = 65),
    auth                 bytea NOT NULL CHECK (length(auth) = 16),
    locale               text NOT NULL CHECK (locale IN ('az', 'en', 'tr', 'ru')),
    last_notification_id bigint NOT NULL DEFAULT 0,
    created_at           timestamptz NOT NULL DEFAULT now(),
    seen_at              timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX push_subscriptions_user_idx ON push_subscriptions (user_id, seen_at DESC);
CREATE INDEX push_subscriptions_seen_idx ON push_subscriptions (seen_at);

CREATE TABLE push_keys (
    id                smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    public_key        bytea NOT NULL CHECK (length(public_key) = 65),
    private_encrypted bytea NOT NULL,
    created_at        timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TABLE IF EXISTS push_keys;
DROP TABLE IF EXISTS push_subscriptions;
