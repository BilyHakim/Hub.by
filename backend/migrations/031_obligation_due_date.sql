-- +goose Up
ALTER TABLE obligations ADD COLUMN first_due_date DATE;

-- +goose Down
ALTER TABLE obligations DROP COLUMN first_due_date;
