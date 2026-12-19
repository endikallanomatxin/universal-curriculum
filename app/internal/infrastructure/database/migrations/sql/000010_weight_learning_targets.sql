-- +goose Up
ALTER TABLE learning_path_units ADD COLUMN weight double precision NOT NULL DEFAULT 1
    CHECK (weight > 0 AND weight <= 1);

-- +goose Down
ALTER TABLE learning_path_units DROP COLUMN weight;
