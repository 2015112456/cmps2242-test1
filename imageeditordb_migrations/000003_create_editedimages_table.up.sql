CREATE TABLE IF NOT EXISTS editedimages (
    edit_image_id bigserial PRIMARY KEY,
    original_image_id bigint NOT NULL,
    edited_image bytea NOT NULL,
    created_at timestamp(0) WITH TIME ZONE NOT NULL DEFAULT NOW(),
    CONSTRAINT fk_original_image FOREIGN KEY(original_image_id) REFERENCES originalimages(original_image_id) ON DELETE CASCADE
);