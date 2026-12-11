-- Daily reminders as Web Push notifications, one row per device.

-- +goose Up

-- The VAPID key pair the server signs pushes with. It lives next to the
-- subscriptions because every subscription is bound to its public key:
-- restoring the database restores both together.
CREATE TABLE vapid_keys (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    public_key  TEXT NOT NULL,
    private_key TEXT NOT NULL
) STRICT;

-- The endpoint identifies the device's browser; whoever turns the reminder
-- on last on a device owns it.
CREATE TABLE push_subscriptions (
    endpoint   TEXT PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    p256dh     TEXT NOT NULL,
    auth       TEXT NOT NULL,
    -- Local time of day, HH:MM, in the device's IANA time zone.
    remind_at  TEXT NOT NULL,
    time_zone  TEXT NOT NULL,
    -- Origin of the app, sent to the push service as the VAPID contact.
    origin     TEXT NOT NULL,
    -- Notification text in the device's interface language.
    title      TEXT NOT NULL,
    body       TEXT NOT NULL,
    -- Local date (YYYY-MM-DD) the reminder was last handled, sent or skipped.
    last_day   TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
) STRICT;
CREATE INDEX push_subscriptions_user ON push_subscriptions (user_id);

-- +goose Down
DROP TABLE push_subscriptions;
DROP TABLE vapid_keys;
