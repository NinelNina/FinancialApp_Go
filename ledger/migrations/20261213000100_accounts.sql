-- +goose Up
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL
);
ALTER TABLE budgets DROP CONSTRAINT budgets_category_key,
    ADD COLUMN user_id UUID REFERENCES users(id),
    ADD CONSTRAINT budgets_owner_category UNIQUE (user_id, category);
ALTER TABLE expenses ADD COLUMN user_id UUID REFERENCES users(id);
CREATE INDEX expenses_owner_category_date ON expenses(user_id, category, date);

-- +goose Down
ALTER TABLE budgets DROP CONSTRAINT budgets_owner_category,
    ADD CONSTRAINT budgets_category_key UNIQUE (category),
    DROP COLUMN user_id;
ALTER TABLE expenses DROP COLUMN user_id;
DROP TABLE users;
