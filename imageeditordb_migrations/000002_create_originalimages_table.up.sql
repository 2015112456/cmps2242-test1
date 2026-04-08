CREATE TABLE IF NOT EXISTS originalimages (
    original_image_id bigserial PRIMARY KEY,
    user_id bigint NOT NULL,
    original_image bytea NOT NULL,
    created_at timestamp(0) WITH TIME ZONE NOT NULL DEFAULT NOW(),
    notes JSONB,
    CONSTRAINT fk_user FOREIGN KEY(user_id) REFERENCES users(user_id) ON DELETE CASCADE
);