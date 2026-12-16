-- A device with the daily reminder on is also told when someone in the
-- family asks its account a question.

-- +goose Up
-- Notification title in the device's interface language; empty for devices
-- subscribed before, which then show the app's name.
ALTER TABLE push_subscriptions ADD COLUMN question_title TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE push_subscriptions DROP COLUMN question_title;
