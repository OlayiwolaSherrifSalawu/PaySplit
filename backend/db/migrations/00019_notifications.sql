-- +goose Up

-- FR-24: the in-app notice for each event. key is the event plus what it
-- is about (e.g. "transfer_receipt:<transfer id>"), unique, so a replayed
-- notify job can't notify twice.
CREATE TABLE notifications (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id),
    event      text NOT NULL,
    key        text NOT NULL UNIQUE,
    title      text NOT NULL,
    body       text NOT NULL,
    read_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_user_recent ON notifications (user_id, created_at DESC);

-- Per event and channel. No row means on: preferences only ever switch a
-- notice off, never anything about money.
CREATE TABLE notification_preferences (
    user_id    uuid NOT NULL REFERENCES users (id),
    event      text NOT NULL,
    channel    text NOT NULL,
    enabled    bool NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, event, channel)
);

-- A browser's web push subscription (filled from Task 13).
CREATE TABLE push_subscriptions (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id),
    endpoint   text NOT NULL UNIQUE,
    p256dh     text NOT NULL,
    auth       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE push_subscriptions;
DROP TABLE notification_preferences;
DROP TABLE notifications;
