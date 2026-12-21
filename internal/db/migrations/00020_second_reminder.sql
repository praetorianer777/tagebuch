-- A second time of day for the reminder, and a text for the morning.

-- +goose Up
-- Empty while the device has only one time.
ALTER TABLE push_subscriptions ADD COLUMN second_at TEXT NOT NULL DEFAULT '';
-- Empty for subscriptions saved before this column existed; they use body.
ALTER TABLE push_subscriptions ADD COLUMN morning_body TEXT NOT NULL DEFAULT '';
-- last_day now also holds the time that was handled, 'YYYY-MM-DD HH:MM'.
UPDATE push_subscriptions SET last_day = last_day || ' ' || remind_at WHERE last_day != '';

-- +goose Down
UPDATE push_subscriptions SET last_day = substr(last_day, 1, 10);
ALTER TABLE push_subscriptions DROP COLUMN morning_body;
ALTER TABLE push_subscriptions DROP COLUMN second_at;
