CREATE TABLE IF NOT EXISTS users (
    user_id bigserial PRIMARY KEY,
    username text NOT NULL UNIQUE,
    password text NOT NULL,
    email citext NOT NULL UNIQUE
);